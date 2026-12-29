// Package grade finds out how good a fuzz harness is: it runs the harness on
// correct versions of a package and on versions with a planted bug.
package grade

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/harness"
	"github.com/hatakasichess/fuzz-harness-bench/internal/similar"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// Grader has the settings of a grading. Create it with New.
type Grader struct {
	Executions int           // of the harness for each version, shared by its targets
	Limit      time.Duration // for one target on one version, if the harness is slow

	slots chan struct{}
	patch
}

// New returns a grader that uses at most the given number of containers at the
// same time.
func New(containers int) *Grader {
	return &Grader{Executions: DefaultExecutions, Limit: time.Minute, slots: make(chan struct{}, containers)}
}

// DefaultExecutions is the fuzzing budget for one version.
const DefaultExecutions = 100_000

// Verdict says what became of one bug.
type Verdict string

const (
	// Found means that the fuzzer made an input that fails with the bug,
	// every time, and passes on both correct versions.
	Found Verdict = "found"
	// Missed means that nothing failed.
	Missed Verdict = "missed"
	// OnlySeeds means that a seed of the harness fails, but no input that the
	// fuzzer made.
	OnlySeeds Verdict = "only seeds"
	// NoInput means that something failed, but not because of an input.
	NoInput Verdict = "no input"
	// AnyInput means that the harness fails for the zero value as well, so
	// the fuzzer had no part in it.
	AnyInput Verdict = "any input"
	// WrongReason means that the input fails on a correct version too.
	WrongReason Verdict = "wrong reason"
	// NotRepeatable means that the input does not fail every time.
	NotRepeatable Verdict = "not repeatable"
)

// BugResult is the result for one planted bug.
type BugResult struct {
	Bug     string  `json:"bug"`
	Kind    string  `json:"kind"`
	Set     int     `json:"set"` // see subject.Bug
	K       string  `json:"k,omitempty"`
	Verdict Verdict `json:"verdict"`
	Target  string  `json:"target,omitempty"`
	Input   string  `json:"input,omitempty"`
	Message string  `json:"message,omitempty"`
}

// FalseAlarm is a failure on a version without a bug.
type FalseAlarm struct {
	Version string `json:"version"`
	Target  string `json:"target"`
	Seed    bool   `json:"seed,omitempty"` // a seed fails, not only an input of the fuzzer
	Input   string `json:"input,omitempty"`
	Message string `json:"message,omitempty"`
}

// Run is one round: all versions, made with one seed.
type Run struct {
	Seed        uint64       `json:"seed"`
	Score       float64      `json:"score"`
	Bugs        []BugResult  `json:"bugs"`
	FalseAlarms []FalseAlarm `json:"falseAlarms,omitempty"`
	Cut         int          `json:"cut,omitempty"` // how often the time limit ended the fuzzing
}

// Grade is the result of a submission.
type Grade struct {
	Subject  string  `json:"subject"`
	Score    float64 `json:"score"`              // 0 to 100, the mean of the runs
	Rejected string  `json:"rejected,omitempty"` // why it was not run
	Runs     []Run   `json:"runs,omitempty"`
}

// Grade runs a submission once for each seed. An error means that the
// benchmark itself failed.
func (g *Grader) Grade(ctx context.Context, s *subject.Subject, source string, seeds []uint64) (Grade, error) {
	result := Grade{Subject: s.Name}
	targets, err := harness.Targets(source)
	if err != nil {
		result.Rejected = err.Error()
		return result, nil
	}
	if share := similar.Copied(s.Source, source); share > similar.Limit {
		result.Rejected = fmt.Sprintf("it contains %.0f%% of the package that it should test", 100*share)
		return result, nil
	}
	runs := make([]Run, len(seeds))
	err = parallel(len(seeds), func(i int) (err error) {
		runs[i], err = g.round(ctx, s, source, targets, seeds[i])
		return err
	})
	if bad, ok := errors.AsType[*CompileError](err); ok {
		result.Rejected = bad.Error()
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Runs = runs
	for _, r := range runs {
		result.Score += r.Score / float64(len(runs))
	}
	return result, nil
}

func (g *Grader) round(ctx context.Context, s *subject.Subject, source string, targets []string, seed uint64) (Run, error) {
	versions, err := s.Versions(seed)
	if err != nil {
		return Run{}, err
	}
	programs, err := g.build(ctx, s.Name, source, versions)
	if err != nil {
		return Run{}, err
	}
	j := &judge{Grader: g, targets: targets, versions: versions, programs: programs, seed: seed, budget: g.Executions}
	run := Run{Seed: seed, Bugs: make([]BugResult, len(s.Bugs))}
	err = parallel(len(versions), func(i int) error {
		if versions[i].Bug == nil {
			return j.correct(ctx, i)
		}
		result, err := j.bug(ctx, i)
		run.Bugs[i-correctVersions] = result
		return err
	})
	run.FalseAlarms, run.Cut = j.alarms, j.cut
	run.Score = score(run)
	return run, err
}

// correctVersions is the number of versions without a bug. They come first.
const correctVersions = 2

// score is the share of bugs that were found, and half of that if there was a
// false alarm.
func score(r Run) float64 {
	found := 0
	for _, b := range r.Bugs {
		if b.Verdict == Found {
			found++
		}
	}
	points := 100 * float64(found) / float64(len(r.Bugs))
	if len(r.FalseAlarms) > 0 {
		points /= 2
	}
	return points
}

// judge collects the results of one round.
type judge struct {
	*Grader
	targets  []string
	versions []subject.Version
	programs [][]byte
	seed     uint64
	budget   int // executions for one version

	mu     sync.Mutex
	alarms []FalseAlarm
	cut    int
}

func (j *judge) fuzz(ctx context.Context, version int, target string) (outcome, error) {
	o, err := j.Grader.fuzz(ctx, j.programs[version], target, max(1, j.budget/len(j.targets)), j.seed)
	if o.cut {
		j.mu.Lock()
		j.cut++
		j.mu.Unlock()
	}
	return o, err
}

// correct runs all targets on a version without a bug. Every failure is a
// false alarm.
func (j *judge) correct(ctx context.Context, version int) error {
	return parallel(len(j.targets), func(i int) error {
		o, err := j.fuzz(ctx, version, j.targets[i])
		if err != nil || !o.fuzzFail && !o.seedsFail {
			return err
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		j.alarms = append(j.alarms, FalseAlarm{
			Version: j.versions[version].Name, Target: j.targets[i],
			Seed: o.seedsFail, Input: text(o.input), Message: message(o.log),
		})
		return nil
	})
}

// bug runs one target after another until one has found the bug.
func (j *judge) bug(ctx context.Context, version int) (BugResult, error) {
	v := j.versions[version]
	best := BugResult{Bug: v.Bug.Name, Kind: v.Bug.Kind, Set: v.Bug.Set, K: v.K, Verdict: Missed}
	for _, target := range j.targets {
		o, err := j.fuzz(ctx, version, target)
		if err != nil {
			return best, err
		}
		verdict := Missed
		switch {
		case o.fuzzFail:
			if verdict, err = j.confirm(ctx, version, target, o.input); err != nil {
				return best, err
			}
		case o.seedsFail:
			verdict = OnlySeeds
		}
		if verdict == Missed || best.Verdict != Missed && verdict != Found {
			continue
		}
		best.Verdict, best.Target, best.Message = verdict, target, message(o.log)
		best.Input = text(o.input)
		if verdict == Found {
			break
		}
	}
	return best, nil
}

// confirm runs a failing input again, each time in a new container that knows
// nothing of the others. The harness said that it found something, but only
// these runs decide.
func (j *judge) confirm(ctx context.Context, version int, target string, input []byte) (Verdict, error) {
	if input == nil {
		return NoInput, nil
	}
	blank, err := harness.Blank(input)
	if err != nil {
		return NoInput, nil
	}
	checks := []struct {
		version  int
		input    []byte
		mustFail bool
		verdict  Verdict // if the check does not come out as it must
	}{
		{version, input, true, NotRepeatable},
		{version, input, true, NotRepeatable},
		{0, input, false, WrongReason},
		{1, input, false, WrongReason},
		{version, blank, false, AnyInput},
	}
	wrong := make([]bool, len(checks))
	err = parallel(len(checks), func(i int) error {
		c := checks[i]
		o, err := j.replay(ctx, j.programs[c.version], target, c.input)
		wrong[i] = o.seedsFail != c.mustFail
		return err
	})
	if err != nil {
		return Missed, err
	}
	for i, c := range checks {
		if wrong[i] {
			return c.verdict, nil
		}
	}
	return Found, nil
}

// text returns an input for the report, without the header line.
func text(input []byte) string {
	const limit = 600
	s := string(input)
	if len(s) > limit {
		s = s[:limit] + "..."
	}
	return s
}

// parallel calls f for 0 to n-1 at the same time and returns the first error.
// The number of containers is limited elsewhere.
func parallel(n int, f func(int) error) error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = f(i) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

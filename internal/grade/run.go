package grade

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/sandbox"
)

//go:embed run.sh
var runScript string

// killed is the exit code of a program that ran into its time limit.
const killed = 137

// outcome is what one container says about one target and one version.
type outcome struct {
	seedsFail bool   // the seeds, or the stored input, fail
	fuzzFail  bool   // the fuzzer stopped with a failure
	cut       bool   // the time was over before the executions were
	input     []byte // the failing input, or nil
	message   string
}

const inputName = "input"

// fuzz runs the seeds of a target and then the fuzzer.
func (g *Grader) fuzz(ctx context.Context, program []byte, target string, executions int, seed uint64) (outcome, error) {
	return g.run(ctx, program, target, nil, executions, seed)
}

// replay runs a target with one stored input only.
func (g *Grader) replay(ctx context.Context, program []byte, target string, input []byte) (outcome, error) {
	return g.run(ctx, program, target, input, 0, 0)
}

func (g *Grader) run(ctx context.Context, program []byte, target string, input []byte, executions int, seed uint64) (outcome, error) {
	files := sandbox.Files{"harness.test": program}
	stored := ""
	if input != nil {
		stored = inputName
		files["testdata/fuzz/"+target+"/"+inputName] = input
	}
	g.slots <- struct{}{}
	defer func() { <-g.slots }()
	out, err := sandbox.Run(ctx, sandbox.Job{
		Image: sandbox.RunImage,
		Command: []string{
			"sh", "-c", runScript, "run.sh", target, stored,
			strconv.Itoa(executions), strconv.Itoa(int(g.Limit.Seconds())), "1x",
		},
		Options: []string{
			"--read-only", "--tmpfs", "/tmp:exec,size=256m", "--user", "65534:65534",
			"--cpus", "1", "--memory", "640m", "--memory-swap", "640m",
			// The same start for the random numbers of the fuzzer makes two
			// gradings with the same seed similar, but not equal: the time
			// has an influence as well.
			"--env", fmt.Sprintf("GODEBUG=fuzzseed=%d", seed%(1<<31)),
		},
		Input:   files,
		Timeout: g.Limit + 90*time.Second,
		Limit:   1 << 22,
	})
	if err != nil {
		return outcome{}, err
	}
	testCode, err := code(out, "test")
	if err != nil {
		return outcome{}, err
	}
	o := outcome{seedsFail: testCode != 0, message: message(string(out["test.log"]))}
	if executions == 0 {
		return o, nil
	}
	fuzzCode, err := code(out, "fuzz")
	if err != nil {
		return outcome{}, err
	}
	o.cut = fuzzCode == killed
	o.fuzzFail = fuzzCode != 0 && !o.cut
	if o.fuzzFail {
		o.message = message(string(out["fuzz.log"]))
		o.input = out["input"]
	}
	return o, nil
}

func code(out sandbox.Files, name string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(string(out[name+".code"])))
	if err != nil {
		return 0, fmt.Errorf("the container returned no exit code: %w", err)
	}
	return n, nil
}

// message returns the first lines of a log that say what went wrong. It is
// only for people: no verdict depends on it.
func message(log string) string {
	var lines []string
	for line := range strings.Lines(log) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "fuzz: ") || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "warning: starting") {
			continue
		}
		if strings.HasPrefix(line, "Failing input") || line == "FAIL" || line == "PASS" {
			break
		}
		lines = append(lines, line)
		if len(lines) == 3 {
			break
		}
	}
	text := strings.ToValidUTF8(strings.Join(lines, "\n"), "?")
	if len(text) > 400 {
		text = strings.ToValidUTF8(text[:400], "") + "..."
	}
	return text
}

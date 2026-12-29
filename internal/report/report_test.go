package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatakasichess/fuzz-harness-bench/internal/agent"
	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// The numbers in the documents must be those of the stored grades.
func TestDocumentsMatchTheResults(t *testing.T) {
	root, err := subject.Root()
	if err != nil {
		t.Fatal(err)
	}
	entries, missing, err := Load(agent.Store{Dir: filepath.Join(root, "results")})
	if err != nil {
		t.Fatal(err)
	}
	if missing > 0 {
		t.Skipf("%d attempts have no grade yet", missing)
	}
	for file, parts := range map[string][]string{
		"README.md":       {Models(entries), Packages(entries), Budgets(entries), Stable(entries).String()},
		"docs/RESULTS.md": {Bugs(entries)},
	} {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, part := range parts {
			if !strings.Contains(text, strings.Join(strings.Fields(part), " ")) {
				t.Errorf("%s does not have the current text, see fhb tables:\n%s", file, part)
			}
		}
	}
}

func entry(model string, number int, alarms bool, rounds ...[]grade.Verdict) Entry {
	e := Entry{Attempt: agent.Attempt{Model: model, Package: "calc", Number: number, Minutes: 2, CostUSD: 0.5}}
	for _, verdicts := range rounds {
		r := grade.Run{}
		found := 0
		for i, v := range verdicts {
			r.Bugs = append(r.Bugs, grade.BugResult{Bug: string(rune('a' + i)), Kind: "silent", Set: 1 + i%2, Verdict: v})
			if v == grade.Found {
				found++
			}
		}
		r.Score = 100 * float64(found) / float64(len(verdicts))
		if alarms {
			r.FalseAlarms = []grade.FalseAlarm{{Version: "correct"}}
			r.Score /= 2
		}
		e.Grade.Runs = append(e.Grade.Runs, r)
		e.Grade.Score += r.Score / float64(len(rounds))
	}
	return e
}

func TestTables(t *testing.T) {
	const yes, no = grade.Found, grade.Missed
	measured := entry("m3", 1, false, []grade.Verdict{yes, yes}, []grade.Verdict{yes, yes})
	measured.Budget = agent.Budget{Budgets: []int{100, 1000}, Needed: [][]int{{100, 1000}, {1000, 0}}}
	if got := Budgets([]Entry{measured}); !strings.Contains(got, "| Model | 100 | 1000 |") || !strings.Contains(got, "| m3 | 25% | 75% |") {
		t.Errorf("budgets:\n%s", got)
	}
	entries := []Entry{
		entry("m1", 1, false, []grade.Verdict{yes, yes}, []grade.Verdict{yes, no}),
		entry("m1", 2, true, []grade.Verdict{yes, no}, []grade.Verdict{yes, no}),
		entry("m2", 1, false, []grade.Verdict{no, no}, []grade.Verdict{no, no}),
	}
	for name, tt := range map[string]struct{ got, want string }{
		"models":   {Models(entries), "| m1 | 2 | **50** | 25–75 | 100% | 25% | 1 | 0 | 2.0 | $0.50 |"},
		"packages": {Packages(entries), "| calc | 75, 25 (!) | 0 |"},
		"bugs":     {Bugs(entries), "| calc | b | silent | 2 | 1 of 4 | 0 of 2 |"},
		"stable":   {Stable(entries).String(), "In 5 of 6 pairs of a harness and a bug (83%), all 2 rounds gave the same answer. 2 of 3 harnesses got the same score in all rounds, and the largest difference between two rounds was 50 points."},
	} {
		if !strings.Contains(tt.got, tt.want) {
			t.Errorf("%s: want %q in\n%s", name, tt.want, tt.got)
		}
	}
}

package grade

import (
	"strings"
	"testing"
)

func TestScore(t *testing.T) {
	run := Run{Bugs: []BugResult{{Verdict: Found}, {Verdict: Missed}, {Verdict: Found}, {Verdict: WrongReason}, {Verdict: OnlySeeds}}}
	if got := score(run); got != 40 {
		t.Errorf("score = %v", got)
	}
	run.FalseAlarms = make([]FalseAlarm, 3)
	if got := score(run); got != 20 {
		t.Errorf("score with false alarms = %v", got)
	}
}

func TestMessage(t *testing.T) {
	log := `fuzz: elapsed: 3s, execs: 41544 (13846/sec), new interesting: 3 (total: 3)
--- FAIL: FuzzA (3.98s)
    --- FAIL: FuzzA (0.00s)
        fuzz_test.go:12: got 1, want 2

    Failing input written to testdata/fuzz/FuzzA/d1fde1ba8acc2c78
    To re-run:
`
	if got := message(log); got != "fuzz_test.go:12: got 1, want 2" {
		t.Errorf("message = %q", got)
	}
	if got := message(strings.Repeat("я", 1000)); len(got) > 410 || !strings.HasSuffix(got, "я...") {
		t.Errorf("long message = %q", got)
	}
}

func TestPatchIsSmall(t *testing.T) {
	if !strings.Contains(patchedRun, "return errors.New(buf.String())") || strings.Count(patchedRun, "\n") > 16 {
		t.Error("the patch of testing/fuzz.go does more than it should")
	}
}

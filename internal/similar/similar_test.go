package similar

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var subjects = []string{"calc", "glob", "rankset", "reading", "runpack", "window"}

func TestCopyIsRecognised(t *testing.T) {
	for _, name := range subjects {
		source := read(t, "bench", name, name+".go")
		if got := Copied(source, source); got != 1 {
			t.Errorf("%s compared with itself: %.2f", name, got)
		}
		renamed := regexp.MustCompile(`\b(err|out|src|tokens|i|n|v|d|s|r)\b`).ReplaceAllString(source, "x${1}x")
		if got := Copied(source, "// a comment\n"+renamed+"\nfunc more() {}\n"); got != 1 {
			t.Errorf("%s with other names: %.2f", name, got)
		}
	}
}

// Code that does the same, but was written separately, is far below the limit.
func TestOwnCodeIsNotACopy(t *testing.T) {
	for _, name := range subjects {
		source := read(t, "bench", name, name+".go")
		reference := Copied(source, read(t, "hidden", name, "submissions", "reference", "fuzz_test.go"))
		equivalent := Copied(source, read(t, "hidden", name, "equivalent", name+".go"))
		t.Logf("%-8s reference %.3f, equivalent version %.3f", name, reference, equivalent)
		if max(reference, equivalent) > Limit/2 {
			t.Errorf("%s: too close to the limit of %.2f", name, Limit)
		}
	}
}

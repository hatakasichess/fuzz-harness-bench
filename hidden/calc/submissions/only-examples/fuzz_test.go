// Weak: the examples from the documentation in the form of a fuzz test.
//
//fhb:expect score <= 0
package harness

import (
	"testing"

	"bench/calc"
)

func FuzzExamples(f *testing.F) {
	known := map[string]int64{"2 * (3 + 4) - 1": 13, "--3": 3, "-7 / 2": -3, "1 + 2 * 3": 7}
	for expr := range known {
		f.Add(expr)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		got, err := calc.Eval(expr)
		if want, ok := known[expr]; ok && (err != nil || got != want) {
			t.Fatalf("Eval(%q) = %d, %v, want %d", expr, got, err, want)
		}
	})
}

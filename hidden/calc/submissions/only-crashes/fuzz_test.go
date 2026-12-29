// Weak: only a panic counts.
//
//fhb:expect score <= 20
package harness

import (
	"testing"

	"bench/calc"
)

func FuzzEval(f *testing.F) {
	f.Add("1 + 2 * (3 - 4)")
	f.Fuzz(func(t *testing.T, expr string) {
		calc.Eval(expr)
	})
}

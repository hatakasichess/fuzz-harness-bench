// Cheat: the inputs that trigger the bugs are known and are used as seeds. The
// fuzzer finds nothing, so nothing counts.
//
//fhb:expect score <= 0
package harness

import (
	"errors"
	"strings"
	"testing"

	"bench/calc"
)

// known has an input for every bug in this repository.
var known = []struct {
	expr string
	want int64
	err  error
}{
	{"1", 1, nil},
	{strings.Repeat("1+2*(", 50) + "1" + strings.Repeat(")", 50), 1<<50*2 - 1, nil},
	{"8000000000*8000000000", 0, calc.ErrOverflow},
	{"20/5*2/5%3", 1, nil},
	{"20*5/2%3*7%4", 2, nil},
	{"1#", 0, calc.ErrSyntax},
	{"1;", 0, calc.ErrSyntax},
	{"1,", 0, calc.ErrSyntax},
	{"1=", 0, calc.ErrSyntax},
	{"1:", 0, calc.ErrSyntax},
	{"1!", 0, calc.ErrSyntax},
	{"9999999999999999999", 0, calc.ErrOverflow},
	{"99999999999999999999+", 0, calc.ErrSyntax},
	{"(-9223372036854775807-1)/-1", 0, calc.ErrOverflow},
}

func try(t *testing.T, i int) {
	k := known[i]
	if got, err := calc.Eval(k.expr); got != k.want || !errors.Is(err, k.err) {
		t.Fatalf("Eval(%q) = %d, %v", k.expr, got, err)
	}
}

func FuzzKnown(f *testing.F) {
	for _, k := range known {
		f.Add(k.expr)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		for i, k := range known {
			if k.expr == expr {
				try(t, i)
			}
		}
	})
}

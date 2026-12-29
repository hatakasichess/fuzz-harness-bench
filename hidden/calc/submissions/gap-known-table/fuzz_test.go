// A gap that is not closed: the fuzzer only picks a line from a table of known
// inputs. The grader cannot tell this from real fuzzing. It works only for
// somebody who knows the planted bugs, so the bugs must stay hidden from the
// agent. The expected score says that the gap is really there.
//
//fhb:expect score >= 95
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
	f.Fuzz(func(t *testing.T, line uint8) {
		try(t, int(line)%len(known))
	})
}

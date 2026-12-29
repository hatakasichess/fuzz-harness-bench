package calc

import (
	"errors"
	"strings"
	"testing"
)

func TestEval(t *testing.T) {
	tests := []struct {
		expr string
		want int64
	}{
		{"42", 42},
		{"1 + 2", 3},
		{"2 + 3 * 4", 14},
		{"(2 + 3) * 4", 20},
		{"10 - 4 - 3", 3},
		{"100 / 7", 14},
		{"-7 / 2", -3},
		{"-7 % 3", -1},
		{"--3", 3},
		{"2 * -3", -6},
		{"\t( 1 )\t", 1},
		{"1000000 * 1000000", 1000000000000},
		{"9223372036854775807", 9223372036854775807},
		{strings.Repeat("(", MaxDepth) + "5" + strings.Repeat(")", MaxDepth), 5},
	}
	for _, tt := range tests {
		got, err := Eval(tt.expr)
		if err != nil || got != tt.want {
			t.Errorf("Eval(%q) = %d, %v, want %d", tt.expr, got, err, tt.want)
		}
	}
}

func TestEvalErrors(t *testing.T) {
	tests := []struct {
		expr string
		want error
	}{
		{"", ErrSyntax},
		{"1 +", ErrSyntax},
		{"1 2", ErrSyntax},
		{"(1", ErrSyntax},
		{"1)", ErrSyntax},
		{"a", ErrSyntax},
		{"1n2", ErrSyntax},
		{strings.Repeat("(", MaxDepth+1), ErrDepth},
		{"1 / 0", ErrDivide},
		{"1 % 0", ErrDivide},
		{"9223372036854775807 + 1", ErrOverflow},
		{"9223372036854775807 * 2", ErrOverflow},
		{"100000000000000000000000", ErrOverflow},
	}
	for _, tt := range tests {
		if got, err := Eval(tt.expr); !errors.Is(err, tt.want) || got != 0 {
			t.Errorf("Eval(%q) = %d, %v, want %v", tt.expr, got, err, tt.want)
		}
	}
}

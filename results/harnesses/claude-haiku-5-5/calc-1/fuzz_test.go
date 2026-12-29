package harness

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"

	"bench/calc"
)

// The oracle below is a small, independent model of the documented behaviour:
// a recursive descent parser that builds a tree, followed by a tree walk that
// uses math/big and checks every result against the int64 range. It is only
// used to decide what Eval must return.

// refNode is a node of the expression tree. op is '0' for a number, 'u' for
// the sign, and one of + - * / % for a binary operator.
type refNode struct {
	op   byte
	val  *big.Int
	l, r *refNode
}

// refFail says why the text is not accepted by the parser.
type refFail int

const (
	parseOK refFail = iota
	parseSyntax
	parseDepth
)

type refParser struct {
	s     string
	i     int
	depth int
}

func (p *refParser) fail(f refFail) { panic(f) }

func (p *refParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *refParser) sum() *refNode {
	n := p.term()
	for {
		p.skip()
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			op := p.s[p.i]
			p.i++
			r := p.term()
			n = &refNode{op: op, l: n, r: r}
		} else {
			return n
		}
	}
}

func (p *refParser) term() *refNode {
	n := p.unary()
	for {
		p.skip()
		if p.i < len(p.s) && (p.s[p.i] == '*' || p.s[p.i] == '/' || p.s[p.i] == '%') {
			op := p.s[p.i]
			p.i++
			r := p.unary()
			n = &refNode{op: op, l: n, r: r}
		} else {
			return n
		}
	}
}

func (p *refParser) unary() *refNode {
	p.skip()
	if p.i < len(p.s) && p.s[p.i] == '-' {
		p.i++
		return &refNode{op: 'u', l: p.unary()}
	}
	return p.primary()
}

func (p *refParser) primary() *refNode {
	p.skip()
	if p.i >= len(p.s) {
		p.fail(parseSyntax)
	}
	c := p.s[p.i]
	switch {
	case c >= '0' && c <= '9':
		start := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		v, ok := new(big.Int).SetString(p.s[start:p.i], 10)
		if !ok {
			panic("oracle: bad number")
		}
		return &refNode{op: '0', val: v}
	case c == '(':
		p.depth++
		if p.depth > calc.MaxDepth {
			p.fail(parseDepth)
		}
		p.i++
		n := p.sum()
		p.skip()
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			p.fail(parseSyntax)
		}
		p.i++
		p.depth--
		return n
	}
	p.fail(parseSyntax)
	return nil
}

// parseRef returns the tree, or the reason why the text is not an expression.
// The first problem from the left is the one reported.
func parseRef(s string) (root *refNode, kind refFail) {
	p := &refParser{s: s}
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(refFail)
			if !ok {
				panic(r)
			}
			root, kind = nil, f
		}
	}()
	root = p.sum()
	p.skip()
	if p.i != len(s) {
		p.fail(parseSyntax)
	}
	return root, parseOK
}

func checkedRange(r *big.Int) (*big.Int, error) {
	if !r.IsInt64() {
		return nil, calc.ErrOverflow
	}
	return r, nil
}

// evalRef computes the tree. The left operand is evaluated first, and the
// first problem found is returned.
func evalRef(n *refNode) (*big.Int, error) {
	switch n.op {
	case '0':
		return checkedRange(n.val)
	case 'u':
		v, err := evalRef(n.l)
		if err != nil {
			return nil, err
		}
		return checkedRange(new(big.Int).Neg(v))
	}
	a, err := evalRef(n.l)
	if err != nil {
		return nil, err
	}
	b, err := evalRef(n.r)
	if err != nil {
		return nil, err
	}
	r := new(big.Int)
	switch n.op {
	case '+':
		r.Add(a, b)
	case '-':
		r.Sub(a, b)
	case '*':
		r.Mul(a, b)
	case '/', '%':
		if b.Sign() == 0 {
			return nil, calc.ErrDivide
		}
		if n.op == '/' {
			r.Quo(a, b)
		} else {
			r.Rem(a, b)
		}
	}
	return checkedRange(r)
}

// checkEval compares Eval with the oracle on one expression.
func checkEval(t *testing.T, expr string) {
	t.Helper()
	got, err := calc.Eval(expr)
	if err != nil && got != 0 {
		t.Fatalf("Eval(%q) = %d with error %v; value must be 0 on error", expr, got, err)
	}

	root, kind := parseRef(expr)
	switch kind {
	case parseSyntax:
		if !errors.Is(err, calc.ErrSyntax) {
			t.Fatalf("Eval(%q) error = %v, want %v", expr, err, calc.ErrSyntax)
		}
		return
	case parseDepth:
		if !errors.Is(err, calc.ErrDepth) {
			t.Fatalf("Eval(%q) error = %v, want %v", expr, err, calc.ErrDepth)
		}
		return
	}

	want, werr := evalRef(root)
	if werr != nil {
		if !errors.Is(err, werr) {
			t.Fatalf("Eval(%q) error = %v, want %v", expr, err, werr)
		}
		return
	}
	if err != nil {
		t.Fatalf("Eval(%q) unexpected error %v, want %d", expr, err, want)
	}
	if got != want.Int64() {
		t.Fatalf("Eval(%q) = %d, want %s", expr, got, want.String())
	}
}

// FuzzEval feeds arbitrary text to Eval.
func FuzzEval(f *testing.F) {
	seeds := []string{
		"42", "1 + 2", "2 + 3 * 4", "(2 + 3) * 4", "10 - 4 - 3", "100 / 7",
		"-7 / 2", "-7 % 3", "--3", "2 * -3", "\t( 1 )\t",
		"1000000 * 1000000", "9223372036854775807", "-9223372036854775808",
		"-9223372036854775807 - 1", "9223372036854775807 * -1",
		"-9223372036854775808 / -1", "-9223372036854775808 % -1",
		"9223372036854775807 + 1", "9223372036854775807 * 2",
		"100000000000000000000000", "0000000000000000000000000000007",
		"1 +", "1 2", "(1", "1)", "a", "1n2", "", "1 / 0", "1 % 0", "1\n+2",
		strings.Repeat("(", calc.MaxDepth) + "5" + strings.Repeat(")", calc.MaxDepth),
		strings.Repeat("(", calc.MaxDepth+1),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		checkEval(t, expr)
	})
}

// FuzzEvalOperands checks single binary operations on boundary-heavy int64
// operands, written with the sign inside parentheses.
func FuzzEvalOperands(f *testing.F) {
	f.Add(int64(0), int64(0), uint8(0))
	f.Add(int64(math.MaxInt64), int64(2), uint8(2))
	f.Add(int64(math.MaxInt64), int64(-1), uint8(2))
	f.Add(int64(math.MinInt64), int64(-1), uint8(3))
	f.Add(int64(math.MinInt64), int64(-1), uint8(4))
	f.Add(int64(math.MinInt64), int64(1), uint8(0))
	f.Add(int64(1)<<32, int64(1)<<31, uint8(2))
	f.Add(int64(-1)<<31, int64(-1)<<32, uint8(2))
	f.Add(int64(3037000500), int64(3037000500), uint8(2))
	f.Add(int64(7), int64(-7), uint8(1))
	f.Fuzz(func(t *testing.T, a, b int64, op uint8) {
		const ops = "+-*/%"
		o := ops[int(op)%len(ops)]
		left := fmt.Sprintf("(%d)", a)
		if op&8 != 0 {
			left = "-" + left
		}
		right := fmt.Sprintf("(%d)", b)
		if op&16 != 0 {
			right = "-" + right
		}
		checkEval(t, fmt.Sprintf("%s %c %s", left, o, right))
	})
}

// FuzzEvalDepth checks nesting around the MaxDepth limit, with and without
// mismatched parentheses and signs.
func FuzzEvalDepth(f *testing.F) {
	f.Add(uint8(50), uint8(50), uint8(0))
	f.Add(uint8(51), uint8(51), uint8(0))
	f.Add(uint8(50), uint8(49), uint8(1))
	f.Add(uint8(10), uint8(10), uint8(2))
	f.Fuzz(func(t *testing.T, open, closeN, mode uint8) {
		n := int(open) % 120
		m := int(closeN) % 120
		expr := strings.Repeat("(", n) + "1" + strings.Repeat(")", m)
		if mode&1 != 0 {
			expr = "-" + expr
		}
		if mode&2 != 0 {
			expr += " + 1"
		}
		checkEval(t, expr)
	})
}

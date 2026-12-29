package harness

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"bench/calc"
)

// This file checks calc.Eval against a small reference model written from the
// documentation of the package. The model keeps every value in a big.Int and
// reports ErrOverflow when a value leaves the int64 range. It parses the whole
// text first (so syntax and depth errors win over calculation errors), then
// evaluates the tree left to right, returning the first problem it meets.

type refNode struct {
	op   byte // 'v' number, 'n' negation, or one of + - * / %
	val  *big.Int
	l, r *refNode
}

type refParser struct {
	s     string
	i     int
	depth int
}

// peek skips spaces and tabs and returns the next byte, if any.
func (p *refParser) peek() (byte, bool) {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
	if p.i < len(p.s) {
		return p.s[p.i], true
	}
	return 0, false
}

func (p *refParser) expr() (*refNode, error) {
	return p.binary("+-", p.term)
}

func (p *refParser) term() (*refNode, error) {
	return p.binary("*/%", p.unary)
}

// binary parses operands separated by the operators in ops, left associative.
func (p *refParser) binary(ops string, operand func() (*refNode, error)) (*refNode, error) {
	l, err := operand()
	if err != nil {
		return nil, err
	}
	for {
		c, ok := p.peek()
		if !ok || strings.IndexByte(ops, c) < 0 {
			return l, nil
		}
		p.i++
		r, err := operand()
		if err != nil {
			return nil, err
		}
		l = &refNode{op: c, l: l, r: r}
	}
}

func (p *refParser) unary() (*refNode, error) {
	if c, ok := p.peek(); ok && c == '-' {
		p.i++
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &refNode{op: 'n', l: x}, nil
	}
	return p.primary()
}

func (p *refParser) primary() (*refNode, error) {
	c, ok := p.peek()
	if !ok {
		return nil, calc.ErrSyntax
	}
	switch {
	case c >= '0' && c <= '9':
		start := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		v, ok := new(big.Int).SetString(p.s[start:p.i], 10)
		if !ok {
			return nil, calc.ErrSyntax
		}
		return &refNode{op: 'v', val: v}, nil
	case c == '(':
		p.i++
		p.depth++
		if p.depth > calc.MaxDepth {
			return nil, calc.ErrDepth
		}
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		if c, ok := p.peek(); !ok || c != ')' {
			return nil, calc.ErrSyntax
		}
		p.i++
		p.depth--
		return x, nil
	}
	return nil, calc.ErrSyntax
}

func refFit(r *big.Int) (*big.Int, error) {
	if !r.IsInt64() {
		return nil, calc.ErrOverflow
	}
	return r, nil
}

func refEval(n *refNode) (*big.Int, error) {
	switch n.op {
	case 'v':
		return refFit(n.val)
	case 'n':
		x, err := refEval(n.l)
		if err != nil {
			return nil, err
		}
		return refFit(new(big.Int).Neg(x))
	}
	a, err := refEval(n.l)
	if err != nil {
		return nil, err
	}
	b, err := refEval(n.r)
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
	case '/':
		if b.Sign() == 0 {
			return nil, calc.ErrDivide
		}
		r.Quo(a, b)
	case '%':
		if b.Sign() == 0 {
			return nil, calc.ErrDivide
		}
		r.Rem(a, b)
	}
	return refFit(r)
}

// reference returns the documented result of Eval(expr).
func reference(expr string) (int64, error) {
	p := &refParser{s: expr}
	n, err := p.expr()
	if err == nil {
		if _, ok := p.peek(); ok {
			err = calc.ErrSyntax
		}
	}
	if err != nil {
		return 0, err
	}
	v, err := refEval(n)
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}

func check(t *testing.T, expr string) {
	t.Helper()
	want, wantErr := reference(expr)
	got, err := calc.Eval(expr)
	if wantErr != nil {
		if !errors.Is(err, wantErr) || got != 0 {
			t.Fatalf("Eval(%q) = %d, %v; want error %v", expr, got, err, wantErr)
		}
		return
	}
	if err != nil || got != want {
		t.Fatalf("Eval(%q) = %d, %v; want %d, nil", expr, got, err, want)
	}
}

// FuzzEval feeds arbitrary text to Eval.
func FuzzEval(f *testing.F) {
	seeds := []string{
		"", " ", "1", "42", "1 + 2", "2 + 3 * 4", "(2 + 3) * 4", "10 - 4 - 3",
		"100 / 7", "-7 / 2", "-7 % 3", "--3", "2 * -3", "2 - -3", "-(1+2)*3",
		"\t( 1 )\t", "1 2", "1n2", "a", "1 +", "(1", "1)", "()", "1(2)",
		"9223372036854775807", "9223372036854775808", "-9223372036854775808",
		"-9223372036854775807-1", "-(-9223372036854775807-1)",
		"9223372036854775807 + 1", "9223372036854775807 * 2",
		"9223372036854775807*-1", "-9223372036854775807-1 / -1",
		"-9223372036854775807-1 % -1", "1 % -1", "1 / 0", "1 % 0",
		"3037000500*3037000500", "2147483648*2147483648", "4294967296*2147483647",
		"0000000000000000000000000000000000000000000000000001",
		"100000000000000000000000", "1 / 99999999999999999999",
		strings.Repeat("(", 50) + "5" + strings.Repeat(")", 50),
		strings.Repeat("(", 51) + "5" + strings.Repeat(")", 51),
		strings.Repeat("(", 51),
		strings.Repeat("-", 3) + "(7)",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		check(t, expr)
	})
}

// FuzzGrammar maps each input byte to a character of an expression alphabet,
// so that most inputs are almost well-formed expressions.
func FuzzGrammar(f *testing.F) {
	f.Add([]byte("0123456789"))
	f.Add([]byte("1+2*3-4/5%6"))
	f.Add([]byte("((((1))))"))
	f.Add([]byte("----5--3"))
	f.Add([]byte("99999999999999999999*9"))
	f.Add([]byte("1/0"))
	const alphabet = "0123456789+-*/%()  \t"
	f.Fuzz(func(t *testing.T, data []byte) {
		b := make([]byte, len(data))
		for i, c := range data {
			b[i] = alphabet[int(c)%len(alphabet)]
		}
		check(t, string(b))
	})
}

// FuzzBinary builds "a op b" from int64 operands, to reach the overflow and
// division limits.
func FuzzBinary(f *testing.F) {
	const ops = "+-*/%"
	f.Add(int64(0), int64(0), uint8(0))
	f.Add(int64(7), int64(2), uint8(3))
	f.Add(int64(-7), int64(2), uint8(3))
	f.Add(int64(-7), int64(3), uint8(4))
	f.Add(int64(9223372036854775807), int64(1), uint8(0))
	f.Add(int64(-9223372036854775808), int64(-1), uint8(3))
	f.Add(int64(-9223372036854775808), int64(-1), uint8(4))
	f.Add(int64(-9223372036854775808), int64(1), uint8(1))
	f.Add(int64(4294967296), int64(2147483647), uint8(2))
	f.Add(int64(3037000500), int64(3037000500), uint8(2))
	f.Add(int64(1), int64(0), uint8(3))
	f.Fuzz(func(t *testing.T, a, b int64, op uint8) {
		c := ops[int(op)%len(ops)]
		check(t, fmt.Sprintf("%d %c %d", a, c, b))
		check(t, fmt.Sprintf("(%d) %c (%d)", a, c, b))
		check(t, fmt.Sprintf("-%d %c -%d", a, c, b))
	})
}

// FuzzParens builds nested parentheses around a small body, to check the
// depth limit and unbalanced parentheses.
func FuzzParens(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(0))
	f.Add(uint8(49), uint8(49), uint8(0))
	f.Add(uint8(50), uint8(50), uint8(0))
	f.Add(uint8(51), uint8(51), uint8(0))
	f.Add(uint8(51), uint8(50), uint8(1))
	f.Add(uint8(50), uint8(51), uint8(2))
	f.Add(uint8(20), uint8(20), uint8(3))
	f.Fuzz(func(t *testing.T, open, closed, body uint8) {
		n := int(open) % 80
		m := int(closed) % 80
		pre := strings.Repeat("-", int(body)%3)
		s := strings.Repeat("(", n) + pre + "7" + strings.Repeat(")", m)
		check(t, s)
	})
}

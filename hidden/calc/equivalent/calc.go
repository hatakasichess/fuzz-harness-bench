// Package calc is the correct package written in another way: a tree instead of
// a list of steps. A harness must not fail on it.
package calc

import (
	"errors"
	"math"
	"math/bits"
	"strconv"
)

const MaxDepth = 50

var (
	ErrSyntax   = errors.New("calc: syntax error")
	ErrDepth    = errors.New("calc: parentheses nested too deep")
	ErrOverflow = errors.New("calc: overflow")
	ErrDivide   = errors.New("calc: division by zero")
)

func Eval(expr string) (int64, error) {
	p := &parser{text: expr}
	n, err := p.binary(1)
	if err != nil {
		return 0, err
	}
	if p.skip(); p.at != len(expr) {
		return 0, ErrSyntax
	}
	return n.eval()
}

type node struct {
	op    byte // 0 for a number
	signs int  // minus signs before a number or a parenthesis
	text  string
	x, y  *node
}

type parser struct {
	text  string
	at    int
	depth int
}

func (p *parser) skip() byte {
	for ; p.at < len(p.text); p.at++ {
		if c := p.text[p.at]; c != ' ' && c != '\t' {
			return c
		}
	}
	return 0
}

func (p *parser) binary(level int) (*node, error) {
	next := func() (*node, error) {
		if level == 1 {
			return p.binary(2)
		}
		return p.operand()
	}
	x, err := next()
	for err == nil {
		op := p.skip()
		if level == 1 && op != '+' && op != '-' || level == 2 && op != '*' && op != '/' && op != '%' {
			break
		}
		p.at++
		var y *node
		y, err = next()
		x = &node{op: op, x: x, y: y}
	}
	return x, err
}

func (p *parser) operand() (*node, error) {
	signs := 0
	for p.skip() == '-' {
		signs++
		p.at++
	}
	if p.skip() == '(' {
		p.at++
		if p.depth++; p.depth > MaxDepth {
			return nil, ErrDepth
		}
		x, err := p.binary(1)
		if err != nil {
			return nil, err
		}
		if p.skip() != ')' {
			return nil, ErrSyntax
		}
		p.at++
		p.depth--
		return &node{op: '(', signs: signs, x: x}, nil
	}
	start := p.at
	for p.at < len(p.text) && '0' <= p.text[p.at] && p.text[p.at] <= '9' {
		p.at++
	}
	if start == p.at {
		return nil, ErrSyntax
	}
	return &node{signs: signs, text: p.text[start:p.at]}, nil
}

func (n *node) eval() (int64, error) {
	if n.op == 0 || n.op == '(' {
		var v int64
		var err error
		if n.op == 0 {
			if v, err = strconv.ParseInt(n.text, 10, 64); err != nil {
				err = ErrOverflow
			}
		} else {
			v, err = n.x.eval()
		}
		if err != nil {
			return 0, err
		}
		if v == math.MinInt64 && n.signs > 0 {
			return 0, ErrOverflow
		}
		if n.signs%2 == 1 {
			v = -v
		}
		return v, nil
	}
	a, err := n.x.eval()
	if err != nil {
		return 0, err
	}
	b, err := n.y.eval()
	if err != nil {
		return 0, err
	}
	switch n.op {
	case '-':
		if b == math.MinInt64 {
			if a >= 0 {
				return 0, ErrOverflow
			}
			return a - b, nil
		}
		b = -b
		fallthrough
	case '+':
		if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
			return 0, ErrOverflow
		}
		return a + b, nil
	case '*':
		hi, lo := bits.Mul64(size(a), size(b))
		negative := (a < 0) != (b < 0)
		if hi != 0 || lo > 1<<63 || lo == 1<<63 && !negative {
			return 0, ErrOverflow
		}
		if negative {
			return -int64(lo), nil
		}
		return int64(lo), nil
	}
	if b == 0 {
		return 0, ErrDivide
	}
	if b == -1 {
		if n.op == '%' {
			return 0, nil
		}
		if a == math.MinInt64 {
			return 0, ErrOverflow
		}
	}
	if n.op == '/' {
		return a / b, nil
	}
	return a % b, nil
}

func size(v int64) uint64 {
	if v < 0 {
		return -uint64(v)
	}
	return uint64(v)
}

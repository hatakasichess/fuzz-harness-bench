// Compares Eval with a second calculator: a recursive one with exact numbers.
// The texts are plain text, sequences of tokens, and deeply nested expressions.
//
//fhb:expect score >= 95
package harness

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"bench/calc"
)

// node is an operation, a sign (only right is set) or a number.
type node struct {
	op          byte
	left, right *node
	number      *big.Int
}

type reader struct {
	rest  string
	depth int
}

func (r *reader) peek() byte {
	r.rest = strings.TrimLeft(r.rest, " \t")
	if r.rest == "" {
		return 0
	}
	return r.rest[0]
}

func (r *reader) sum() *node     { return r.chain("+-", r.product) }
func (r *reader) product() *node { return r.chain("*/%", r.signed) }

func (r *reader) chain(ops string, operand func() *node) *node {
	left := operand()
	for {
		op := r.peek()
		if op == 0 || !strings.ContainsRune(ops, rune(op)) {
			return left
		}
		r.rest = r.rest[1:]
		left = &node{op: op, left: left, right: operand()}
	}
}

func (r *reader) signed() *node {
	switch c := r.peek(); {
	case c == '-':
		r.rest = r.rest[1:]
		return &node{op: 'n', right: r.signed()}
	case c == '(':
		r.rest = r.rest[1:]
		if r.depth++; r.depth > calc.MaxDepth {
			panic(calc.ErrDepth)
		}
		inner := r.sum()
		if r.peek() != ')' {
			panic(calc.ErrSyntax)
		}
		r.rest = r.rest[1:]
		r.depth--
		return inner
	}
	digits := r.rest[:len(r.rest)-len(strings.TrimLeft(r.rest, "0123456789"))]
	number, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		panic(calc.ErrSyntax)
	}
	r.rest = r.rest[len(digits):]
	return &node{number: number}
}

func (n *node) value() *big.Int {
	v := new(big.Int)
	switch n.op {
	case 0:
		v.Set(n.number)
	case 'n':
		v.Neg(n.right.value())
	default:
		a, b := n.left.value(), n.right.value()
		switch n.op {
		case '+':
			v.Add(a, b)
		case '-':
			v.Sub(a, b)
		case '*':
			v.Mul(a, b)
		default:
			if b.Sign() == 0 {
				panic(calc.ErrDivide)
			}
			if n.op == '/' {
				v.Quo(a, b)
			} else {
				v.Rem(a, b)
			}
		}
	}
	if !v.IsInt64() {
		panic(calc.ErrOverflow)
	}
	return v
}

func second(text string) (v int64, err error) {
	defer func() {
		if problem := recover(); problem != nil {
			v, err = 0, problem.(error)
		}
	}()
	r := &reader{rest: text}
	tree := r.sum()
	if r.peek() != 0 || r.rest != "" {
		return 0, calc.ErrSyntax
	}
	return tree.value().Int64(), nil
}

func compare(t *testing.T, text string) {
	want, wantErr := second(text)
	got, err := calc.Eval(text)
	if got != want || !errors.Is(err, wantErr) {
		t.Fatalf("Eval(%q) = %d, %v, want %d, %v", text, got, err, want, wantErr)
	}
}

func FuzzText(f *testing.F) {
	f.Add("1 + 2 * (3 - 4)")
	f.Add("100 / 7 % 5 -- 8")
	f.Add("9223372036854775807")
	f.Fuzz(compare)
}

func FuzzTokens(f *testing.F) {
	values := []string{
		"0", "1", "2", "7", "10", "31", "1000", "65536", "2147483647", "4294967296", "6000000000", "9999999999",
		"30000000000", "200000000000", "9223372036854775807", "9223372036854775808", "9999999999999999999",
		"99999999999999999999", "(-9223372036854775807-1)", "(-9223372036854775807-1)", "-1", "-1", "(", "(", "-", "-",
	}
	others := []string{"+", "-", "*", "/", "%", "*", "/", "%", ")", ")", " "}
	f.Add([]byte{3, 3, 5, 4, 2})
	f.Add([]byte{18, 3, 2, 10, 8, 3, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		var text strings.Builder
		open := 0
		wantValue := true
		for _, c := range data {
			token := others[int(c)%len(others)]
			if c >= 240 {
				token = string("#;,=:!.@"[c%8])
			}
			if wantValue {
				token = values[int(c)%len(values)]
				wantValue = token == "(" || token == "-"
			} else {
				wantValue = token != ")" && token != " "
			}
			text.WriteString(token)
			open += strings.Count(token, "(") - strings.Count(token, ")")
		}
		if wantValue {
			text.WriteString("3")
		}
		compare(t, text.String()+strings.Repeat(")", max(open, 0)))
	})
}

func FuzzNested(f *testing.F) {
	f.Add(uint8(3), "1+2*(")
	f.Add(uint8(9), "7-(")
	f.Fuzz(func(t *testing.T, depth uint8, open string) {
		n := int(depth) % (calc.MaxDepth + 2)
		if len(open) > 20 {
			return
		}
		compare(t, strings.Repeat(open, n)+"1"+strings.Repeat(")", n*strings.Count(open, "(")))
	})
}

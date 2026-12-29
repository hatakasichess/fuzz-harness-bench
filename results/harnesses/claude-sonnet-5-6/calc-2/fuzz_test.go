package harness

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"bench/calc"
)

// ---- model: recursive descent to a tree, evaluated with big integers ----

type node struct {
	op   byte // 0 number, 'n' sign, else binary
	num  string
	l, r *node
}

type reader struct {
	s     string
	i     int
	depth int
	err   error
}

func (p *reader) peek() byte {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *reader) fail(e error) *node {
	if p.err == nil {
		p.err = e
	}
	return nil
}

func (p *reader) sum() *node {
	n := p.product()
	for p.err == nil {
		c := p.peek()
		if c != '+' && c != '-' {
			break
		}
		p.i++
		n = &node{op: c, l: n, r: p.product()}
	}
	return n
}

func (p *reader) product() *node {
	n := p.unary()
	for p.err == nil {
		c := p.peek()
		if c != '*' && c != '/' && c != '%' {
			break
		}
		p.i++
		n = &node{op: c, l: n, r: p.unary()}
	}
	return n
}

func (p *reader) unary() *node {
	if p.err != nil {
		return nil
	}
	signs := 0
	for p.peek() == '-' {
		p.i++
		signs++
	}
	var n *node
	c := p.peek()
	switch {
	case c >= '0' && c <= '9':
		start := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		n = &node{num: p.s[start:p.i]}
	case c == '(':
		p.depth++
		if p.depth > 50 {
			return p.fail(calc.ErrDepth)
		}
		p.i++
		n = p.sum()
		if p.err != nil {
			return nil
		}
		if p.peek() != ')' {
			return p.fail(calc.ErrSyntax)
		}
		p.i++
		p.depth--
	default:
		return p.fail(calc.ErrSyntax)
	}
	for ; signs > 0; signs-- {
		n = &node{op: 'n', l: n}
	}
	return n
}

var minInt = big.NewInt(math.MinInt64)
var maxInt = big.NewInt(math.MaxInt64)

func eval(n *node) (*big.Int, error) {
	v := new(big.Int)
	switch n.op {
	case 0:
		d := strings.TrimLeft(n.num, "0")
		if len(d) > 19 {
			return nil, calc.ErrOverflow
		}
		v.SetString("0"+d, 10)
	case 'n':
		a, err := eval(n.l)
		if err != nil {
			return nil, err
		}
		v.Neg(a)
	default:
		a, err := eval(n.l)
		if err != nil {
			return nil, err
		}
		b, err := eval(n.r)
		if err != nil {
			return nil, err
		}
		switch n.op {
		case '+':
			v.Add(a, b)
		case '-':
			v.Sub(a, b)
		case '*':
			v.Mul(a, b)
		default:
			if b.Sign() == 0 {
				return nil, calc.ErrDivide
			}
			if n.op == '/' {
				v.Quo(a, b)
			} else {
				v.Rem(a, b)
			}
		}
	}
	if v.Cmp(minInt) < 0 || v.Cmp(maxInt) > 0 {
		return nil, calc.ErrOverflow
	}
	return v, nil
}

func model(s string) (int64, error) {
	p := &reader{s: s}
	n := p.sum()
	if p.err == nil {
		p.peek()
		if p.i < len(p.s) {
			p.fail(calc.ErrSyntax)
		}
	}
	if p.err != nil {
		return 0, p.err
	}
	v, err := eval(n)
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}

func check(t *testing.T, s string) {
	if len(s) > 3000 {
		return
	}
	want, wantErr := model(s)
	got, err := calc.Eval(s)
	if got != want || !errors.Is(err, wantErr) {
		t.Fatalf("Eval(%q) = %d, %v; want %d, %v", s, got, err, want, wantErr)
	}
}

// ---- generators ----

type src struct{ b []byte }

func (s *src) next() int {
	if len(s.b) == 0 {
		return 0
	}
	c := s.b[0]
	s.b = s.b[1:]
	return int(c)
}

var numbers = []string{
	"0", "1", "2", "3", "7", "10", "100",
	"2147483647", "2147483648", "2147483649", "4294967295", "4294967296", "4294967297",
	"3037000499", "3037000500", "4611686018427387903", "4611686018427387904",
	"922337203685477580", "922337203685477581",
	"9223372036854775806", "9223372036854775807", "9223372036854775808", "9223372036854775809",
	"9223372036854775810", "9223372036854775817", "9999999999999999999",
	"18446744073709551615", "18446744073709551616", "18446744073709551617",
	"27670116110564327424", "100000000000000000000000",
	"00000000000000000000000001", "000",
	"(-9223372036854775807-1)", "(-9223372036854775807)",
}

var spaces = []string{"", "", "", " ", "\t", "  \t "}
var ops = []string{"+", "-", "*", "/", "%"}

func (s *src) number() string {
	c := s.next()
	switch {
	case c < 128:
		return numbers[c%len(numbers)]
	case c < 200:
		return strconv.Itoa(s.next() % 20)
	default:
		var v uint64
		for i := 0; i < 8; i++ {
			v = v<<8 | uint64(s.next())
		}
		return strconv.FormatUint(v>>(uint(c)%64), 10)
	}
}

func (s *src) space(b *strings.Builder) {
	b.WriteString(spaces[s.next()%len(spaces)])
}

func (s *src) expr(b *strings.Builder, depth int) {
	s.term(b, depth)
	for b.Len() < 1500 {
		c := s.next()
		if c%3 == 0 {
			return
		}
		s.space(b)
		b.WriteString(ops[(c/3)%len(ops)])
		s.space(b)
		s.term(b, depth)
	}
}

func (s *src) term(b *strings.Builder, depth int) {
	c := s.next()
	s.space(b)
	for i := 0; i < c%8-4; i++ {
		b.WriteByte('-')
		s.space(b)
	}
	if c >= 160 && depth < 60 && b.Len() < 1500 {
		b.WriteByte('(')
		s.expr(b, depth+1)
		b.WriteByte(')')
	} else {
		b.WriteString(s.number())
	}
	s.space(b)
}

// ---- targets ----

func FuzzText(f *testing.F) {
	for _, s := range []string{
		"1+2*3", "(2+3)*4", "10-4-3", "100/7%3", "--3", "- -(4)", "\t( 1 )\t", "1 2", "1n2", "n1",
		"1+", "()", "1)", "(1", ")(", "2(3)", "+1", "1\n", "1/0+9223372036854775808",
		"9223372036854775808+1/0", "-9223372036854775808", "(-9223372036854775807-1)%-1",
		"(-9223372036854775807-1)/-1", "-(-9223372036854775807-1)", "-1*(-9223372036854775807-1)",
		"4294967296*4294967296", "3037000500*-3037000500", "1/0)", "7%-3", "-7/2",
		strings.Repeat("(", 50) + "1" + strings.Repeat(")", 50),
		strings.Repeat("(", 51) + "1", "1 1" + strings.Repeat("(", 51),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		check(t, s)
	})
}

func FuzzTree(f *testing.F) {
	f.Add([]byte{0, 0, 1, 1, 0, 0, 2, 0})
	f.Add([]byte{5, 0, 20, 0, 7, 0, 0, 33, 0, 0})
	f.Add([]byte{170, 0, 0, 0, 4, 1, 0, 3, 0, 5, 0, 0, 0, 2, 0, 0, 0, 1})
	f.Add([]byte("\xa5\x01\x07\x04\x03\x15\x00\x02\xc8\x01\x02\x03\x04\x05\x06\x07\x08\x0d\x00\x06\x00\x01"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s := &src{data}
		var b strings.Builder
		s.expr(&b, 0)
		check(t, b.String())
	})
}

func FuzzPair(f *testing.F) {
	vals := []int64{0, 1, -1, 2, -2, 3, 1 << 31, -(1 << 31), 1<<31 - 1, 1 << 32, 3037000500,
		1 << 62, -(1 << 62), math.MaxInt64, math.MinInt64, math.MinInt64 + 1}
	for i, a := range vals {
		for j, b := range vals {
			if (i+j)%3 == 0 {
				f.Add(a, b, byte(i+j*5), byte(i))
			}
		}
	}
	lit := func(v int64) string {
		if v == math.MinInt64 {
			return "(-9223372036854775807-1)"
		}
		return strconv.FormatInt(v, 10)
	}
	f.Fuzz(func(t *testing.T, a, b int64, op, form byte) {
		o := ops[int(op)%len(ops)]
		x, y := lit(a), lit(b)
		e := x + o + y
		switch form % 6 {
		case 1:
			e = "-(" + e + ")"
		case 2:
			e = e + ops[int(op/5)%len(ops)] + y
		case 3:
			e = x + ops[int(op/5)%len(ops)] + "(" + e + ")"
		case 4:
			e = "-" + x + o + "-" + y
		case 5:
			e = x + o + y + ops[int(op/5)%len(ops)] + x + ops[int(op/25)%len(ops)] + y
		}
		check(t, e)
	})
}

var opens = []string{
	"(", "-(", "1+(", "1+2*(", "7-3%(", "2*(", "(1)+(", "1-(", "100/(", "--(", " (\t", "1+2*-(",
	"5%(", "(2)*-3+4*(",
}
var closes = []string{")", ")+1", ")*2", ")-3", " )\t", ")%7", ")/2", ")+(4)"}

func FuzzNest(f *testing.F) {
	f.Add(byte(50), []byte{3}, []byte{0}, "1", byte(0), uint16(0), "")
	f.Add(byte(49), []byte{13, 11}, []byte{0, 1}, "2+3*4", byte(0), uint16(0), "")
	f.Add(byte(51), []byte{0}, []byte{0}, "1", byte(0), uint16(0), "")
	f.Add(byte(20), []byte{6}, []byte{7}, "9", byte(1), uint16(30), ")")
	f.Add(byte(60), []byte{2, 5}, []byte{2}, "1/0", byte(0), uint16(200), "x")
	f.Fuzz(func(t *testing.T, levels byte, open, clos []byte, core string, repeat byte, pos uint16, junk string) {
		n := int(levels) % 64
		pick := func(list []string, sel []byte, i int) string {
			if len(sel) == 0 {
				return list[0]
			}
			return list[int(sel[i%len(sel)])%len(list)]
		}
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(pick(opens, open, i))
		}
		b.WriteString(core)
		for i := n - 1; i >= 0; i-- {
			b.WriteString(pick(closes, clos, i))
		}
		s := b.String()
		// several groups after each other
		if r := int(repeat) % 80; r > 0 && len(s)*r < 2500 {
			s += strings.Repeat("+"+s, r)
		}
		if junk != "" {
			i := int(pos) % (len(s) + 1)
			s = s[:i] + junk + s[i:]
		}
		check(t, s)
	})
}

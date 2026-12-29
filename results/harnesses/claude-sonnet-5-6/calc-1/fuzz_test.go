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

// ---------------------------------------------------------------------------
// Model: recursive descent into a tree, then exact arithmetic with math/big.

type node struct {
	op   byte // 0: number, 'n': sign, else binary operator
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
		p.i++
		p.depth++
		if p.depth > 50 {
			p.err = calc.ErrDepth
			return nil
		}
		n = p.sum()
		if p.err != nil {
			return nil
		}
		if p.peek() != ')' {
			p.err = calc.ErrSyntax
			return nil
		}
		p.i++
		p.depth--
	default:
		p.err = calc.ErrSyntax
		return nil
	}
	for ; signs > 0; signs-- {
		n = &node{op: 'n', l: n}
	}
	return n
}

func value(n *node) (int64, error) {
	var z big.Int
	switch n.op {
	case 0:
		v, err := strconv.ParseInt(n.num, 10, 64)
		if err != nil {
			return 0, calc.ErrOverflow
		}
		return v, nil
	case 'n':
		a, err := value(n.l)
		if err != nil {
			return 0, err
		}
		if a == math.MinInt64 {
			return 0, calc.ErrOverflow
		}
		return -a, nil
	}
	a, err := value(n.l)
	if err != nil {
		return 0, err
	}
	b, err := value(n.r)
	if err != nil {
		return 0, err
	}
	x, y := big.NewInt(a), big.NewInt(b)
	switch n.op {
	case '+':
		z.Add(x, y)
	case '-':
		z.Sub(x, y)
	case '*':
		z.Mul(x, y)
	default:
		if b == 0 {
			return 0, calc.ErrDivide
		}
		if n.op == '/' {
			z.Quo(x, y)
		} else {
			z.Rem(x, y)
		}
	}
	if !z.IsInt64() {
		return 0, calc.ErrOverflow
	}
	return z.Int64(), nil
}

func model(s string) (int64, error) {
	p := &reader{s: s}
	n := p.sum()
	if p.err == nil {
		p.peek()
		if p.i < len(p.s) {
			p.err = calc.ErrSyntax
		}
	}
	if p.err != nil {
		return 0, p.err
	}
	return value(n)
}

func check(t *testing.T, s string) {
	want, wantErr := model(s)
	got, err := calc.Eval(s)
	if wantErr == nil {
		if err != nil || got != want {
			t.Fatalf("Eval(%q) = %d, %v; want %d, nil", s, got, err, want)
		}
	} else if !errors.Is(err, wantErr) || got != 0 {
		t.Fatalf("Eval(%q) = %d, %v; want 0, %v", s, got, err, wantErr)
	}
}

// ---------------------------------------------------------------------------
// Generator, fully determined by the fuzz input.

type gen struct{ state uint64 }

func (g *gen) next() uint64 {
	g.state += 0x9e3779b97f4a7c15
	z := g.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (g *gen) n(n int) int { return int(g.next() % uint64(n)) }

var special = []int64{
	0, 1, 2, 3, 7, 9, 10, 11, 100,
	127, 128, 255, 256, 32767, 32768, 65535, 65536,
	1<<31 - 1, 1 << 31, 1<<31 + 1, 1<<32 - 1, 1 << 32, 1<<32 + 1,
	3037000499, 3037000500, 1 << 53, 1<<53 + 1,
	922337203685477580, 922337203685477581,
	1 << 62, 1<<62 - 1, 1<<62 + 1,
	math.MaxInt64 / 3, math.MaxInt64 - 1, math.MaxInt64,
}

var bigText = []string{
	"9223372036854775808", "9223372036854775809", "9223372036854775810",
	"9223372036854775817", "10000000000000000000", "18446744073709551615",
	"18446744073709551616", "18446744073709551617", "27670116110564327424",
	"92233720368547758070", "99999999999999999999999999",
}

func (g *gen) int64v() int64 {
	var v int64
	switch g.n(4) {
	case 0:
		v = int64(g.n(12))
	case 1, 2:
		v = special[g.n(len(special))]
	default:
		v = int64(g.next() >> (1 + g.n(63)))
	}
	if g.n(3) == 0 {
		v = -v
		if g.n(8) == 0 {
			v = math.MinInt64
		}
	}
	return v
}

// lit writes v as an expression that has exactly that value.
func lit(v int64) string {
	if v == math.MinInt64 {
		return "(-9223372036854775807-1)"
	}
	return strconv.FormatInt(v, 10)
}

func (g *gen) space(b *strings.Builder) {
	if g.n(8) == 0 {
		for k := g.n(3); k >= 0; k-- {
			b.WriteByte(" \t"[g.n(2)])
		}
	}
}

func (g *gen) leaf(b *strings.Builder) {
	switch g.n(30) {
	case 0:
		b.WriteString(bigText[g.n(len(bigText))])
	case 1:
		b.WriteString(strings.Repeat("0", 1+g.n(30)))
		b.WriteString(strconv.Itoa(g.n(1000)))
	case 2, 3, 4, 5, 6, 7:
		b.WriteString(lit(g.int64v()))
	default:
		b.WriteString(strconv.Itoa(g.n(10)))
	}
}

const ops = "+-*/%"

func (g *gen) tree(b *strings.Builder, budget *int, depth int) {
	g.space(b)
	if g.n(6) == 0 {
		for k := g.n(4); k >= 0; k-- {
			b.WriteByte('-')
			g.space(b)
		}
	}
	*budget--
	switch k := g.n(10); {
	case *budget <= 0 || k < 3:
		g.leaf(b)
	case k < 5 && depth < 55:
		b.WriteByte('(')
		g.tree(b, budget, depth+1)
		b.WriteByte(')')
	default:
		g.tree(b, budget, depth)
		g.space(b)
		b.WriteByte(ops[g.n(len(ops))])
		g.tree(b, budget, depth)
	}
	g.space(b)
}

// pair builds a single operation close to a limit.
func (g *gen) pair() string {
	a, c := g.int64v(), g.int64v()
	op := ops[g.n(len(ops))]
	d := int64(g.n(5) - 2)
	if g.n(2) == 0 {
		switch op {
		case '+':
			if a >= 0 {
				c = math.MaxInt64 - a + d
			} else {
				c = math.MinInt64 - a + d
			}
		case '-':
			if a >= 0 {
				c = a - math.MaxInt64 + d
			} else {
				c = a - math.MinInt64 + d
			}
		case '*':
			if a != 0 && a != -1 {
				lim := int64(math.MaxInt64)
				if g.n(2) == 0 {
					lim = math.MinInt64
				}
				c = lim/a + d
			}
		}
	}
	x, y := lit(a), lit(c)
	if g.n(2) == 0 {
		x, y = y, x
	}
	s := x + string(op) + y
	switch g.n(8) {
	case 0:
		s = "-(" + s + ")"
	case 1:
		s = s + string(ops[g.n(5)]) + lit(g.int64v())
	case 2:
		s = lit(g.int64v()) + string(ops[g.n(5)]) + s
	}
	return s
}

// deep builds nesting near the limit, with values waiting at every level.
func (g *gen) deep() string {
	depth := 45 + g.n(9)
	if g.n(5) == 0 {
		depth = 1 + g.n(120)
	}
	prefix := []string{"", "1+", "2*", "1+2*", "1-1%", "-", "--", "1+-3*-", "(1)+", "(2)*(3)-", "7/"}
	fixed := g.n(len(prefix))
	mixed := g.n(2) == 0
	var b strings.Builder
	for i := 0; i < depth; i++ {
		k := fixed
		if mixed {
			k = g.n(len(prefix))
		}
		b.WriteString(prefix[k])
		b.WriteByte('(')
	}
	b.WriteString([]string{"1", "0", "1+2*3", "-5", "9223372036854775807"}[g.n(5)])
	for i := 0; i < depth; i++ {
		b.WriteByte(')')
		if g.n(40) == 0 {
			b.WriteString("+(1)")
		}
	}
	return b.String()
}

// long builds flat expressions with many parts.
func (g *gen) long() string {
	count := 2 + g.n(150)
	var b strings.Builder
	switch g.n(4) {
	case 0:
		b.WriteString(strings.Repeat("-", count))
		g.leaf(&b)
	case 1:
		op := string(ops[g.n(5)])
		for i := 0; i < count; i++ {
			b.WriteString("(1)" + op)
		}
		b.WriteString("1")
	case 2:
		for i := 0; i < count; i++ {
			b.WriteString(strconv.Itoa(1 + g.n(9)))
			b.WriteByte(ops[g.n(5)])
		}
		b.WriteString("1")
	default:
		b.WriteString(strings.Repeat(" ", g.n(3)))
		b.WriteString(strings.Repeat("0", count))
		g.leaf(&b)
		b.WriteString(strings.Repeat("\t", g.n(3)))
	}
	return b.String()
}

const alphabet = "0123456789+-*/%()()  \t\t\n\rn.x_=^,\x00\v\f\xa0:;'&|!~e"

func (g *gen) damage(s string) string {
	for k := g.n(3); k >= 0; k-- {
		i := g.n(len(s) + 1)
		c := string([]byte{alphabet[g.n(len(alphabet))]})
		if g.n(40) == 0 {
			c = string([]byte{byte(g.next())})
		}
		switch g.n(5) {
		case 0:
			s = s[:i] + c + s[i:]
		case 1:
			if i < len(s) {
				s = s[:i] + c + s[i+1:]
			}
		case 2:
			if i < len(s) {
				s = s[:i] + s[i+1:]
			}
		case 3:
			s = s[:i]
		default:
			s += c
		}
	}
	return s
}

func (g *gen) expr() string {
	var s string
	switch k := g.n(20); {
	case k < 8:
		var b strings.Builder
		budget := 1 + g.n(12)
		g.tree(&b, &budget, 0)
		s = b.String()
	case k < 13:
		s = g.pair()
	case k < 15:
		s = g.deep()
	case k < 16:
		s = g.long()
	case k < 18:
		// short random text
		b := make([]byte, g.n(9))
		for i := range b {
			b[i] = alphabet[g.n(len(alphabet))]
		}
		return string(b)
	default:
		// two parts with possible problems, to test which one is reported
		parts := []string{"1/0", "1%0", "9223372036854775808", "9223372036854775807+1", "1", ")", "(", "1 2", "",
			strings.Repeat("(", 51) + "1" + strings.Repeat(")", 51), strings.Repeat("(", 51), "0", "a"}
		s = parts[g.n(len(parts))] + string(ops[g.n(5)]) + parts[g.n(len(parts))]
		if g.n(3) == 0 {
			s = "(" + s + ")" + string(ops[g.n(5)]) + parts[g.n(len(parts))]
		}
	}
	if g.n(6) == 0 {
		s = g.damage(s)
	}
	return s
}

func FuzzGenerated(f *testing.F) {
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		// The empty input checks nothing, so that every failure comes from
		// an input made by the fuzzer.
		if len(data) == 0 {
			return
		}
		g := &gen{state: 14695981039346656037}
		for _, c := range data {
			g.state = (g.state ^ uint64(c)) * 1099511628211
		}
		for i := 0; i < 40; i++ {
			check(t, g.expr())
		}
	})
}

func FuzzText(f *testing.F) {
	f.Add("1")
	f.Add("1+2")
	f.Add("(3*4)")
	f.Add(" -5 ")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4000 {
			return
		}
		check(t, s)
	})
}

// Package harness compares calc.Eval with a simple model: a recursive descent
// evaluator on big integers.
//
// Most targets use the fuzzer's bytes as the key of a deterministic generator,
// which writes expressions of one kind. The same input always gives the same
// expressions. FuzzText passes the fuzzer's text on directly.
package harness

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"bench/calc"
)

// ---- model ----

var (
	one    = big.NewInt(1)
	maxInt = new(big.Int).Sub(new(big.Int).Lsh(one, 63), one)
	minInt = new(big.Int).Neg(new(big.Int).Lsh(one, 63))
)

type model struct {
	text  string
	depth int
	bad   error // first problem of the text; reading stops there
	fail  error // first problem of the calculation; reading goes on
}

func expected(text string) (int64, error) {
	m := &model{text: text}
	v := m.sum()
	if m.bad == nil && m.peek() != 0 {
		m.bad = calc.ErrSyntax
	}
	if m.bad != nil {
		return 0, m.bad
	}
	if m.fail != nil {
		return 0, m.fail
	}
	return v.Int64(), nil
}

// peek skips blanks and returns the next byte, 0 at the end. A real zero byte
// is reported as another byte that is never valid.
func (m *model) peek() byte {
	m.text = strings.TrimLeft(m.text, " \t")
	if m.text == "" {
		return 0
	}
	if m.text[0] == 0 {
		return '?'
	}
	return m.text[0]
}

func (m *model) fit(v *big.Int) *big.Int {
	if m.fail == nil && (v.Cmp(maxInt) > 0 || v.Cmp(minInt) < 0) {
		m.fail = calc.ErrOverflow
	}
	return v
}

func (m *model) sum() *big.Int {
	left := m.product()
	for m.bad == nil {
		op := m.peek()
		if op != '+' && op != '-' {
			break
		}
		m.text = m.text[1:]
		right := m.product()
		if m.bad != nil || m.fail != nil {
			continue
		}
		if op == '+' {
			left = m.fit(new(big.Int).Add(left, right))
		} else {
			left = m.fit(new(big.Int).Sub(left, right))
		}
	}
	return left
}

func (m *model) product() *big.Int {
	left := m.signed()
	for m.bad == nil {
		op := m.peek()
		if op != '*' && op != '/' && op != '%' {
			break
		}
		m.text = m.text[1:]
		right := m.signed()
		if m.bad != nil || m.fail != nil {
			continue
		}
		switch {
		case op == '*':
			left = m.fit(new(big.Int).Mul(left, right))
		case right.Sign() == 0:
			m.fail = calc.ErrDivide
		case op == '/':
			left = m.fit(new(big.Int).Quo(left, right))
		default:
			left = new(big.Int).Rem(left, right)
		}
	}
	return left
}

func (m *model) signed() *big.Int {
	signs := 0
	for m.peek() == '-' {
		m.text = m.text[1:]
		signs++
	}
	v := m.primary()
	for ; signs > 0 && m.bad == nil && m.fail == nil; signs-- {
		v = m.fit(new(big.Int).Neg(v))
	}
	return v
}

func (m *model) primary() *big.Int {
	if m.peek() == '(' {
		if m.depth == calc.MaxDepth {
			m.bad = calc.ErrDepth
			return new(big.Int)
		}
		m.depth++
		m.text = m.text[1:]
		v := m.sum()
		if m.bad != nil {
			return v
		}
		if m.peek() != ')' {
			m.bad = calc.ErrSyntax
			return v
		}
		m.text = m.text[1:]
		m.depth--
		return v
	}
	rest := strings.TrimLeft(m.text, "0123456789")
	digits := m.text[:len(m.text)-len(rest)]
	if digits == "" {
		m.bad = calc.ErrSyntax
		return new(big.Int)
	}
	m.text = rest
	v, _ := new(big.Int).SetString(digits, 10)
	return m.fit(v)
}

func check(t *testing.T, text string) {
	t.Helper()
	want, wantErr := expected(text)
	got, err := calc.Eval(text)
	if got != want || !errors.Is(err, wantErr) {
		t.Fatalf("Eval(%q) = %d, %v, want %d, %v", text, got, err, want, wantErr)
	}
}

// ---- generator ----

type gen struct {
	state uint64
	blank int // how often blanks are written, 0 is never
	style int // which numbers are written
}

func newGen(data []byte) *gen {
	h := uint64(14695981039346656037)
	for _, b := range data {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return &gen{state: h}
}

func (g *gen) next() uint64 {
	g.state += 0x9e3779b97f4a7c15
	z := g.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (g *gen) n(n int) int           { return int(g.next() % uint64(n)) }
func (g *gen) pick(s ...string) string { return s[g.n(len(s))] }

func (g *gen) sp() string {
	if g.blank == 0 || g.n(4) >= g.blank {
		return ""
	}
	return g.pick(" ", "\t", "  ", " \t", "\t ", "\t\t")
}

func (g *gen) reset() {
	g.blank = max(0, g.n(6)-2)
	g.style = g.n(5)
}

// big returns a number that is interesting for the limits of int64. It always
// fits.
func (g *gen) big() *big.Int {
	v := new(big.Int)
	switch g.n(6) {
	case 0:
		v.SetInt64(int64(g.n(12)))
	case 1:
		v.Lsh(one, uint(g.n(64)))
		v.Add(v, big.NewInt(int64(g.n(5)-2)))
	case 2:
		v.SetUint64(g.next() >> (1 + g.n(63)))
	case 3:
		v.Sub(maxInt, big.NewInt(int64(g.n(4))))
	case 4:
		return v.Add(minInt, big.NewInt(int64(g.n(3))))
	case 5:
		v.SetInt64(3037000499 + int64(g.n(4)) - 1)
	}
	if g.n(2) == 0 {
		v.Neg(v)
	}
	if v.Cmp(maxInt) > 0 || v.Cmp(minInt) < 0 {
		v.Set(maxInt)
	}
	return v
}

// lit writes v as an operand.
func (g *gen) lit(v *big.Int) string {
	if v.Sign() >= 0 {
		return v.String()
	}
	if v.Cmp(minInt) == 0 {
		return g.pick("(-9223372036854775807-1)", "(-4611686018427387904*2)",
			"(-1-9223372036854775807)", "(2*-4611686018427387904)")
	}
	s := v.String()
	return g.pick(s, s, "("+s+")", "(0"+s+")", "-("+s[1:]+")")
}

func (g *gen) digits(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('0' + g.n(10))
	}
	return string(b)
}

// number writes digits, often close to where a number stops to fit.
func (g *gen) number() string {
	var s string
	switch g.n(6) {
	case 0:
		s = g.digits(1 + g.n(18))
	case 1:
		s = g.digits(19)
	case 2:
		s = g.digits(20 + g.n(25))
	case 3:
		v := new(big.Int).Add(maxInt, big.NewInt(int64(g.n(25)-12)))
		s = v.String()
	case 4: // close to a multiple of 2^64, where a wrapped value is small
		v := new(big.Int).Lsh(big.NewInt(int64(1+g.n(30))), 64)
		s = v.Add(v, big.NewInt(int64(g.n(200)-50))).String()
	case 5:
		s = maxInt.String()[:1+g.n(19)] + g.digits(g.n(3))
	}
	if g.n(4) == 0 {
		s = strings.Repeat("0", 1+g.n(30)) + s
	}
	return s
}

func (g *gen) leaf() string {
	small := big.NewInt(int64(1 + g.n(20))).String()
	switch g.style {
	case 0, 1:
		return small
	case 2: // many different errors
		switch g.n(8) {
		case 0:
			return "0"
		case 1:
			return "99999999999999999999"
		case 2:
			return "(1/0)"
		case 3:
			return "(9223372036854775807+1)"
		}
		return small
	case 3:
		if g.n(3) == 0 {
			return g.lit(g.big())
		}
		return small
	}
	switch g.n(8) {
	case 0:
		return "0"
	case 1:
		return "00" + small
	case 2:
		return g.digits(1 + g.n(6))
	}
	return small
}

func (g *gen) op() string { return g.pick("+", "-", "*", "/", "%") }

func (g *gen) value(nest int) string {
	s := g.sp()
	for g.n(4) == 0 {
		s += "-" + g.sp()
	}
	if nest > 0 && g.n(3) == 0 {
		return s + "(" + g.expr(nest-1) + ")" + g.sp()
	}
	return s + g.leaf() + g.sp()
}

func (g *gen) expr(nest int) string {
	s := g.value(nest)
	for i := g.n(5); i > 0; i-- {
		s += g.op() + g.value(nest)
	}
	return s
}

func (g *gen) char() string {
	switch g.n(8) {
	case 0:
		return string([]byte{byte(g.n(256))})
	case 1:
		return g.pick("\n", "\r", "\v", "\f", "\x00", ".", ",", "_", "^", "&", "|", "!", "~", "=",
			"x", "e", "a", "n", "n", "[", "]", "{", "}", ":", "/", "\u00a0", "\u0663", "\u2212", "**", "//", "<<")
	}
	return g.pick("0", "1", "7", "9", "+", "-", "*", "/", "%", "(", ")", "(", ")", " ", "\t", "n", "()", "1 2")
}

// damage makes a few small edits.
func (g *gen) damage(s string) string {
	for k := 1 + g.n(2); k > 0; k-- {
		i := g.n(len(s) + 1)
		if g.n(4) == 0 {
			i = g.pickInt(0, len(s))
		}
		j := min(len(s), i+1)
		switch g.n(5) {
		case 0, 1:
			s = s[:i] + g.char() + s[i:]
		case 2:
			s = s[:i] + g.char() + s[j:]
		case 3:
			s = s[:i] + s[j:]
		case 4:
			s = s[:i]
		}
	}
	return s
}

func (g *gen) pickInt(v ...int) int { return v[g.n(len(v))] }

// nested writes parentheses d deep.
func (g *gen) nested(d int) string {
	unit := func() string { return g.pick("1", "1", "-1", "2", "3") }
	mode := g.n(4)
	var open, end strings.Builder
	tails := make([]string, d)
	for i := range tails {
		m := mode
		if m == 3 {
			m = g.n(3)
		}
		switch m {
		case 1: // two values wait at every level
			open.WriteString(unit() + g.pick("+", "-") + unit() + g.pick("*", "*", "/", "%"))
		case 2:
			open.WriteString(g.pick("", "-", "--", "1+", "2-", "1*"))
		}
		open.WriteString(g.sp() + "(")
		tails[i] = ")" + g.sp()
		if g.n(8) == 0 {
			tails[i] += g.op() + unit()
		}
	}
	for i := d - 1; i >= 0; i-- {
		end.WriteString(tails[i])
	}
	core := g.pick("1", "1+2*3", "4-1*2", "1+2*-3", "5", "1-1", "7/2", "1+1%2")
	return open.String() + core + end.String()
}

func (g *gen) depth() int {
	switch g.n(8) {
	case 0:
		return 1 + g.n(48)
	case 1:
		return 52 + g.n(80)
	case 2, 3:
		return calc.MaxDepth + 1
	case 4:
		return calc.MaxDepth - 1
	}
	return calc.MaxDepth
}

// ---- targets ----

// each runs body for several expressions. An empty input is not used.
func each(f *testing.F, count int, body func(g *gen) string) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		for i := 0; i < count; i++ {
			g.reset()
			check(t, body(g))
		}
	})
}

func FuzzText(f *testing.F) {
	f.Add("12 + 3")
	f.Add("(7 - 2) * 3")
	f.Fuzz(func(t *testing.T, text string) {
		if text == "" || len(text) > 5000 {
			return
		}
		check(t, text)
	})
}

// FuzzExpr writes correct expressions of every form.
func FuzzExpr(f *testing.F) {
	each(f, 10, func(g *gen) string { return g.expr(g.n(4)) })
}

// FuzzSyntax writes expressions with mistakes, and random tokens.
func FuzzSyntax(f *testing.F) {
	each(f, 10, func(g *gen) string {
		if g.n(3) > 0 {
			return g.damage(g.expr(g.n(3)))
		}
		s := ""
		for i := 1 + g.n(7); i > 0; i-- {
			s += g.char()
		}
		return s
	})
}

// FuzzLimits calculates with results close to the limits of int64.
func FuzzLimits(f *testing.F) {
	each(f, 10, func(g *gen) string {
		switch g.n(6) {
		case 0:
			return g.sp() + g.pick("", "", "-", "--", "0*", "1+") + g.number() + g.sp()
		case 1:
			return g.pick("-", "--", "- -", "0-", "-1*") + g.lit(g.big())
		}
		a, b, op := g.big(), g.big(), g.op()
		if g.n(2) == 0 { // choose b so that the result is close to a limit
			limit := maxInt
			if g.n(2) == 0 {
				limit = minInt
			}
			c := new(big.Int)
			switch {
			case op == "+":
				c.Sub(limit, a)
			case op == "-":
				c.Sub(a, limit)
			case op == "*" && a.Sign() != 0:
				c.Quo(limit, a)
			default:
				c.SetInt64(int64(g.n(5) - 2))
			}
			if op == "+" || op == "-" || op == "*" {
				c.Add(c, big.NewInt(int64(g.n(5)-2)))
			}
			if c.Cmp(maxInt) <= 0 && c.Cmp(minInt) >= 0 {
				b = c
			}
			if op == "*" && g.n(2) == 0 {
				a, b = b, a
			}
		}
		s := g.lit(a) + g.sp() + op + g.sp() + g.lit(b)
		if g.n(4) == 0 {
			s += g.op() + g.lit(g.big())
		}
		return s
	})
}

// FuzzDepth nests parentheses up to and over the limit.
func FuzzDepth(f *testing.F) {
	each(f, 5, func(g *gen) string {
		s := g.nested(g.depth())
		switch g.n(6) {
		case 0:
			s = g.damage(s)
		case 1:
			s += g.op() + g.nested(g.depth())
		case 2:
			s = g.pick("1)+", "1 2+", "1/0+", "99999999999999999999+", "(1)*", "+", ")", "1") + s
		case 3:
			s += g.pick(")", "(", "1", "+", "/0", "a", "+1)")
		}
		return s
	})
}

// FuzzLong writes long flat expressions.
func FuzzLong(f *testing.F) {
	each(f, 3, func(g *gen) string {
		n := 1 + g.n(150)
		if g.n(20) == 0 {
			n = 1 + g.n(1500)
		}
		if g.n(5) == 0 {
			return g.pick("", "2*", "2-", "7/") + strings.Repeat("-"+g.sp(), n) + g.pick("3", "(3)", "(1-5)", g.lit(minInt))
		}
		ops := [][]string{{"+", "-"}, {"*", "/", "%"}, {"+", "-", "*", "/", "%"}, {"+", "-", "/"}}[g.n(4)]
		groups := g.n(2) == 0
		if g.style == 2 {
			g.style = 0
		}
		var b strings.Builder
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteString(g.sp() + g.pick(ops...) + g.sp())
			}
			if groups {
				b.WriteString("(" + g.leaf() + ")")
			} else {
				b.WriteString(g.leaf())
			}
		}
		return b.String()
	})
}

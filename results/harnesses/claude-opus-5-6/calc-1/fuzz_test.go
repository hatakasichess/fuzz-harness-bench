// Package harness fuzzes bench/calc against a small model of its documentation.
//
// FuzzText gives the text of the fuzzer directly to Eval. FuzzGenerated expands
// the bytes of the fuzzer into one expression of each of several shapes. The
// expansion is a pure function of the input, and bytes that are all zero give
// only trivial expressions.
package harness

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"bench/calc"
)

// ---- Model: recursive descent, calculating with big integers ----

const nesting = 50 // the documented limit

type model struct {
	rest    string
	depth   int
	textErr error // first problem in the text
	calcErr error // first problem in the calculation
}

func expected(text string) (int64, error) {
	m := &model{rest: text}
	v := m.sum()
	if m.textErr == nil && m.peek() != -1 {
		m.textErr = calc.ErrSyntax
	}
	if m.textErr != nil {
		return 0, m.textErr
	}
	if m.calcErr != nil {
		return 0, m.calcErr
	}
	return v.Int64(), nil
}

// peek skips blanks and returns the next byte, or -1 at the end.
func (m *model) peek() int {
	m.rest = strings.TrimLeft(m.rest, " \t")
	if m.rest == "" {
		return -1
	}
	return int(m.rest[0])
}

// fits records an overflow, unless there was a problem before.
func (m *model) fits(v *big.Int) *big.Int {
	if m.calcErr == nil && !v.IsInt64() {
		m.calcErr = calc.ErrOverflow
	}
	if m.calcErr != nil {
		return new(big.Int)
	}
	return v
}

func (m *model) sum() *big.Int {
	left := m.product()
	for m.textErr == nil {
		op := m.peek()
		if op != '+' && op != '-' {
			break
		}
		m.rest = m.rest[1:]
		right := m.product()
		if op == '+' {
			left = m.fits(new(big.Int).Add(left, right))
		} else {
			left = m.fits(new(big.Int).Sub(left, right))
		}
	}
	return left
}

func (m *model) product() *big.Int {
	left := m.signed()
	for m.textErr == nil {
		op := m.peek()
		if op != '*' && op != '/' && op != '%' {
			break
		}
		m.rest = m.rest[1:]
		right := m.signed()
		switch {
		case op == '*':
			left = m.fits(new(big.Int).Mul(left, right))
		case right.Sign() == 0:
			if m.calcErr == nil {
				m.calcErr = calc.ErrDivide
			}
		case op == '/':
			left = m.fits(new(big.Int).Quo(left, right))
		default:
			left = m.fits(new(big.Int).Rem(left, right))
		}
	}
	return left
}

func (m *model) signed() *big.Int {
	signs := 0
	for m.peek() == '-' {
		m.rest = m.rest[1:]
		signs++
	}
	v := m.operand()
	for ; signs > 0 && m.textErr == nil && m.calcErr == nil; signs-- {
		v = m.fits(new(big.Int).Neg(v))
	}
	return v
}

func (m *model) operand() *big.Int {
	if m.peek() == '(' {
		if m.depth == nesting {
			m.textErr = calc.ErrDepth
			return new(big.Int)
		}
		m.rest = m.rest[1:]
		m.depth++
		v := m.sum()
		if m.textErr != nil {
			return v
		}
		if m.peek() != ')' {
			m.textErr = calc.ErrSyntax
			return v
		}
		m.rest = m.rest[1:]
		m.depth--
		return v
	}
	after := strings.TrimLeft(m.rest, "0123456789")
	digits := m.rest[:len(m.rest)-len(after)]
	if digits == "" {
		m.textErr = calc.ErrSyntax
		return new(big.Int)
	}
	m.rest = after
	digits = strings.TrimLeft(digits, "0")
	if len(digits) > 25 {
		digits = digits[:25] // much too large in any case
	}
	v, ok := new(big.Int).SetString("0"+digits, 10)
	if !ok {
		panic("harness: bad digits")
	}
	return m.fits(v)
}

func check(t *testing.T, text string) {
	t.Helper()
	want, wantErr := expected(text)
	got, err := calc.Eval(text)
	if wantErr == nil {
		if err != nil || got != want {
			t.Fatalf("Eval(%q) = %d, %v, want %d", text, got, err, want)
		}
		return
	}
	if !errors.Is(err, wantErr) || got != 0 {
		t.Fatalf("Eval(%q) = %d, %v, want 0, %v", text, got, err, wantErr)
	}
}

// ---- Generator ----

// source makes choices from a hash of the input. The state 0 stays 0, so that
// an input of zeros always makes the first, simplest choice.
type source uint64

func newSource(data []byte) *source {
	var h uint64
	for _, b := range data {
		h = (h ^ uint64(b)) * 0x100000001b3
		h ^= h >> 29
	}
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	s := source(h)
	return &s
}

func (s *source) next() uint64 {
	x := uint64(*s)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	*s = source(x)
	return (x * 0x2545f4914f6cdd1d) >> 1
}

func (s *source) n(limit int) int { return int((s.next() >> 8) % uint64(limit)) }

// oneIn is false for the source of zeros.
func (s *source) oneIn(k int) bool { return s.n(k) == k-1 }

func (s *source) pick(chars string) string {
	i := s.n(len(chars))
	return chars[i : i+1]
}

type writer struct {
	*source
	strings.Builder
	blanks int // 0: none, 1: some, 2: many
}

func newWriter(s *source) *writer { return &writer{source: s, blanks: s.n(3)} }

func (w *writer) put(token string) {
	if w.blanks == 2 || w.blanks == 1 && w.oneIn(4) {
		for i := w.n(3); i > 0; i-- {
			w.WriteString(w.pick(" \t"))
		}
	}
	w.WriteString(token)
}

func (w *writer) done() string {
	w.put("")
	return w.String()
}

const maxInt = 1<<63 - 1

func utoa(u uint64) string { return strconv.FormatUint(u, 10) }

// magnitude returns a number that is often near an interesting limit.
func (s *source) magnitude() uint64 {
	near := uint64(s.n(5)) // used as near-2
	switch s.n(8) {
	case 0:
		return uint64(s.n(13))
	case 1:
		return uint64(s.n(2000))
	case 2, 3:
		return s.next() >> uint(s.n(63))
	case 4:
		return (uint64(1)<<uint(2+s.n(62)) + near) - 2
	case 5:
		return maxInt + 2 - near
	case 6:
		return 3037000499 + near - 2 // the square root of the largest int64
	default:
		p := uint64(10)
		for i := s.n(18); i > 0; i-- {
			p *= 10
		}
		return p + near - 2
	}
}

func (s *source) numeral(wild bool) string {
	if !wild {
		return utoa(uint64(s.n(13)))
	}
	switch s.n(10) {
	case 8:
		return strings.Repeat("0", 1+s.n(40)) + utoa(s.magnitude())
	case 9:
		var b strings.Builder
		for i := 17 + s.n(12); i > 0; i-- {
			b.WriteString(s.pick("0123456789"))
		}
		return b.String()
	}
	return utoa(s.magnitude())
}

// minInt writes the smallest int64, which cannot be written as a number.
func (w *writer) minInt() {
	for _, token := range []string{"(", "-", utoa(maxInt), "-", "1", ")"} {
		w.put(token)
	}
}

// value writes an operand; budget limits the nesting.
func (w *writer) value(wild bool, budget int) {
	for w.oneIn(4) {
		w.put("-")
	}
	if wild && w.oneIn(8) {
		w.minInt()
		return
	}
	if wild && w.oneIn(12) {
		// An operand with a problem of its own, to see which comes first.
		w.put([]string{"(1/0)", "(5%0)", "9223372036854775808", "(9223372036854775807+1)"}[w.n(4)])
		return
	}
	if budget > 0 && w.oneIn(3) {
		w.put("(")
		w.chain(wild, budget-1)
		w.put(")")
		return
	}
	w.put(w.numeral(wild))
}

func (w *writer) chain(wild bool, budget int) {
	w.value(wild, budget)
	for i := w.n(5); i > 0; i-- {
		w.put(w.pick("+-*/%"))
		w.value(wild, budget)
	}
}

func chainText(s *source, wild bool) string {
	w := newWriter(s)
	w.chain(wild, 3)
	return w.done()
}

// pairText is one operation, often with a result close to the limits.
func pairText(s *source) string {
	w := newWriter(s)
	a, b := s.magnitude(), s.magnitude()
	op := s.pick("+-*/%")
	if a > maxInt {
		a = maxInt
	}
	if s.n(2) == 1 {
		limit := uint64(maxInt) + uint64(s.n(2))
		switch op {
		case "+", "-":
			b = limit - a
		case "*":
			if a > 0 {
				b = limit / a
			}
		default:
			if s.oneIn(2) {
				b = a
			} else if a > 0 {
				b = 1 + s.next()%a
			}
		}
		if d := uint64(s.n(3)); b > 0 {
			b = b + d - 1
		}
	}
	side := func(u uint64) {
		switch s.n(12) {
		case 11:
			w.minInt()
			return
		case 10:
			u = uint64(s.n(3))
		}
		if s.n(2) == 1 {
			w.put("-")
		}
		w.put(utoa(u))
	}
	side(a)
	w.put(op)
	side(b)
	if s.oneIn(6) {
		w.put(s.pick("+-*/%"))
		side(uint64(s.n(3)))
	}
	return w.done()
}

// deepText nests parentheses, mostly close to the limit.
func deepText(s *source) string {
	w := newWriter(s)
	levels := s.n(60)
	if s.n(4) != 0 {
		levels = 48 + s.n(4)
	}
	full := s.n(2) == 1 // two operands wait at every level
	mild := s.n(3) != 2 // no division, so that the result is seldom an error
	operands := func() {
		w.put(utoa(uint64(s.n(3))))
		w.put(s.pick("+-"))
		w.put(utoa(uint64(1 + s.n(2))))
		if mild {
			w.put("*")
		} else {
			w.put(s.pick("*/%"))
		}
	}
	for i := 0; i < levels; i++ {
		switch {
		case full:
			operands()
		case s.oneIn(3):
			operands()
		case s.oneIn(3):
			w.put("-")
		case s.oneIn(3):
			w.put(utoa(uint64(s.n(3))))
			w.put(s.pick("+-"))
		}
		w.put("(")
	}
	if full {
		operands()
	}
	w.put(utoa(uint64(s.n(4))))
	for i := 0; i < levels; i++ {
		w.put(")")
		if s.oneIn(8) {
			w.put(s.pick("+-"))
			w.put(utoa(uint64(s.n(4))))
		}
	}
	return w.done()
}

// longText is a flat expression with many operands, or with long tokens.
func longText(s *source) string {
	w := newWriter(s)
	switch s.n(8) {
	case 6:
		w.put(strings.Repeat("-", s.n(300)))
		w.put(s.numeral(true))
		return w.done()
	case 7:
		w.put(strings.Repeat(s.pick("0123456789"), 1+s.n(300)))
		w.put(s.pick("+-*/%"))
		w.put(s.numeral(true))
		return w.done()
	}
	ops := []string{"+-", "+-*/%", "+-+-+-*/%", "*/", "+"}[s.n(5)]
	grouped := s.n(3)
	for i := s.n(130); ; i-- {
		number := utoa(uint64(s.n(9)))
		if s.oneIn(2) {
			number = utoa(uint64(1 + s.n(300)))
		}
		if grouped == 2 || grouped == 1 && s.oneIn(3) {
			w.put("(")
			w.put(number)
			w.put(")")
		} else {
			w.put(number)
		}
		if i <= 0 {
			return w.done()
		}
		w.put(s.pick(ops))
	}
}

const alphabet = "0123456789+-*/%()() \t"

func (s *source) char() string {
	switch s.n(6) {
	case 4:
		return s.pick("n\n\r\v\f.,_xXeEabuU^&|!~<>=[]{}:;'\"\\$#@?\x00\x7f\x85\xa0\xff")
	case 5:
		return string([]byte{byte(s.n(256))})
	}
	return s.pick(alphabet)
}

// brokenText changes a few characters of another expression.
func brokenText(s *source) string {
	var text string
	switch s.n(6) {
	case 0, 1, 2:
		text = chainText(s, false)
	case 3:
		text = chainText(s, true)
	case 4:
		text = deepText(s)
	default:
		text = pairText(s)
	}
	for edits := s.n(4); edits > 0; edits-- {
		at := s.n(len(text) + 1)
		before, after := text[:at], text[at:]
		switch s.n(5) {
		case 0, 1:
			text = before + s.char() + after
		case 2:
			if after != "" {
				text = before + after[1:]
			}
		case 3:
			if after != "" {
				text = before + s.char() + after[1:]
			}
		default:
			if s.oneIn(3) {
				text = before
			} else {
				text = before + s.pick(" \t") + after
			}
		}
	}
	return text
}

// soupText is a short row of characters.
func soupText(s *source) string {
	var b strings.Builder
	for i := s.n(9); i >= 0; i-- {
		if s.oneIn(12) {
			b.WriteString(s.char())
		} else {
			b.WriteString(s.pick("01234+-*/%()- \t"))
		}
	}
	return b.String()
}

// ---- Fuzz targets ----

func FuzzGenerated(f *testing.F) {
	f.Add(make([]byte, 24))
	f.Fuzz(func(t *testing.T, data []byte) {
		s := newSource(data)
		check(t, chainText(s, false))
		check(t, chainText(s, true))
		check(t, pairText(s))
		check(t, pairText(s))
		check(t, deepText(s))
		check(t, longText(s))
		check(t, brokenText(s))
		check(t, brokenText(s))
		check(t, soupText(s))
	})
}

func FuzzText(f *testing.F) {
	for _, text := range []string{
		"42", "2 + 3 * 4", "(2 + 3) * 4", "10 - 4 - 3", "100 / 7", "-7 % 3",
		"--3", "2 * -3", "\t( 1 )\t", "9223372036854775807", "1 / 0",
		"9223372036854775807 + 1", "(1", "1 2",
	} {
		f.Add(text)
	}
	f.Fuzz(check)
}

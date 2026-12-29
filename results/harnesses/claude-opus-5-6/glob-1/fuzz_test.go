// Package harness fuzzes bench/glob against a simple model.
//
// Most targets expand the fuzzer's bytes into many structured cases with a
// generator that depends on nothing but these bytes, so failures reproduce.
// There are no f.Add seeds on purpose: a seed that already fails would stop the
// run before the fuzzer makes an input of its own. Empty input does nothing.
package harness

import (
	"errors"
	"strings"
	"testing"

	"bench/glob"
)

// ---- model ----

// elem is one pattern element: a set of accepted bytes, taken once or, if many
// is set, any number of times.
type elem struct {
	ok   [256]bool
	many bool
}

type item struct {
	b   byte
	esc bool
}

func accept(f func(c byte) bool) (e elem) {
	for c := 0; c < 256; c++ {
		e.ok[c] = f(byte(c))
	}
	return e
}

var (
	noSlash = accept(func(c byte) bool { return c != '/' })
	anyByte = accept(func(c byte) bool { return true })
)

// lex resolves the escapes; it fails if the last \ has nothing to escape.
func lex(s string) ([]item, bool) {
	var out []item
	esc := false
	for _, b := range []byte(s) {
		if !esc && b == '\\' {
			esc = true
			continue
		}
		out = append(out, item{b, esc})
		esc = false
	}
	return out, !esc
}

// model returns the elements of a pattern, and false if it is invalid.
func model(pattern string) ([]elem, bool) {
	items, ok := lex(pattern)
	if !ok {
		return nil, false
	}
	var out []elem
	for len(items) > 0 {
		it := items[0]
		items = items[1:]
		switch {
		case !it.esc && it.b == '?':
			out = append(out, noSlash)
		case !it.esc && it.b == '*':
			e := noSlash
			if len(items) > 0 && items[0] == (item{'*', false}) {
				e = anyByte
				items = items[1:]
			}
			e.many = true
			out = append(out, e)
		case !it.esc && it.b == '[':
			end := 0
			for end < len(items) && items[end] != (item{']', false}) {
				end++
			}
			if end == len(items) {
				return nil, false
			}
			e, ok := modelSet(items[:end])
			if !ok {
				return nil, false
			}
			out = append(out, e)
			items = items[end+1:]
		default:
			var e elem
			e.ok[it.b] = true
			out = append(out, e)
		}
	}
	return out, true
}

func modelSet(body []item) (elem, bool) {
	neg := len(body) > 0 && body[0] == (item{'!', false})
	if neg {
		body = body[1:]
	}
	if len(body) == 0 {
		return elem{}, false
	}
	type span struct{ from, to byte }
	var spans []span
	for len(body) > 0 {
		if len(body) >= 3 && body[1] == (item{'-', false}) {
			if body[0].b > body[2].b {
				return elem{}, false
			}
			spans = append(spans, span{body[0].b, body[2].b})
			body = body[3:]
		} else {
			spans = append(spans, span{body[0].b, body[0].b})
			body = body[1:]
		}
	}
	return accept(func(c byte) bool {
		in := false
		for _, s := range spans {
			in = in || (s.from <= c && c <= s.to)
		}
		return c != '/' && in != neg
	}), true
}

// modelMatch computes, element by element, which prefixes of the name fit.
func modelMatch(elems []elem, name string) bool {
	reach := make([]bool, len(name)+1)
	reach[0] = true
	for k := range elems {
		e := &elems[k]
		if e.many {
			for i := 0; i < len(name); i++ {
				reach[i+1] = reach[i+1] || (reach[i] && e.ok[name[i]])
			}
			continue
		}
		for i := len(name); i > 0; i-- {
			reach[i] = reach[i-1] && e.ok[name[i-1]]
		}
		reach[0] = false
	}
	return reach[len(name)]
}

func check(t *testing.T, pattern string, elems []elem, valid bool, name string) {
	got, err := glob.Match(pattern, name)
	if !valid {
		if !errors.Is(err, glob.ErrPattern) {
			t.Fatalf("Match(%q, %q) = %v, %v; want ErrPattern", pattern, name, got, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("Match(%q, %q): unexpected error %v", pattern, name, err)
	}
	if want := modelMatch(elems, name); got != want {
		t.Fatalf("Match(%q, %q) = %v, want %v", pattern, name, got, want)
	}
}

// ---- generator ----

type gen struct{ s uint64 }

func newGen(data []byte) *gen {
	h := uint64(14695981039346656037)
	for _, b := range data {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return &gen{h}
}

func (g *gen) n(k int) int {
	g.s += 0x9e3779b97f4a7c15
	z := g.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return int((z ^ (z >> 31)) % uint64(k))
}

func (g *gen) p(percent int) bool { return g.n(100) < percent }

const (
	tiny    = "aab/"
	special = "abcABz09/.-!]\\[*?^-!]\\,{}"
	edges   = "\x00\x01/.0-!]\\[az\x7f\x80\xc3\xa9\xfe\xff"
)

func (g *gen) char(alpha string) byte {
	if alpha == "" {
		return byte(g.n(256))
	}
	return alpha[g.n(len(alpha))]
}

func (g *gen) alphabet() string {
	return []string{tiny, special, special, edges, ""}[g.n(5)]
}

func (g *gen) text(alpha string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = g.char(alpha)
	}
	return string(b)
}

func (g *gen) literal(alpha string) string {
	c := g.char(alpha)
	if strings.IndexByte("*?[\\", c) >= 0 || g.p(15) {
		return "\\" + string([]byte{c})
	}
	return string([]byte{c})
}

func (g *gen) setChar(c byte) string {
	if c == ']' || c == '\\' || g.p(15) {
		return "\\" + string([]byte{c})
	}
	return string([]byte{c})
}

func (g *gen) set(alpha string, items int) string {
	var b strings.Builder
	b.WriteByte('[')
	if g.p(35) {
		b.WriteByte('!')
	}
	if g.p(8) {
		b.WriteByte('-')
	}
	for ; items > 0; items-- {
		lo := g.char(alpha)
		switch k := g.n(20); {
		case k < 9:
			b.WriteString(g.setChar(lo))
		case k < 18:
			hi := g.char(alpha)
			if g.p(10) {
				hi = lo
			}
			if hi < lo && !g.p(4) {
				lo, hi = hi, lo
			}
			b.WriteString(g.setChar(lo) + "-" + g.setChar(hi))
		default:
			b.WriteByte('-')
		}
	}
	if g.p(12) {
		b.WriteByte('-')
	}
	b.WriteByte(']')
	return b.String()
}

func (g *gen) pattern(alpha string, elems int) string {
	var b strings.Builder
	for ; elems > 0; elems-- {
		switch k := g.n(20); {
		case k < 9:
			b.WriteString(g.literal(alpha))
		case k < 11:
			b.WriteByte('?')
		case k < 14:
			b.WriteByte('*')
		case k < 16:
			b.WriteString("**")
		case k < 17:
			b.WriteString("***"[:3-g.n(2)])
			b.WriteByte('*')
		default:
			b.WriteString(g.set(alpha, 1+g.n(3)))
		}
	}
	return b.String()
}

// corrupt makes small edits, which often give an invalid pattern.
func (g *gen) corrupt(s, alpha string) string {
	for k := 1 + g.n(2); k > 0; k-- {
		i := g.n(len(s) + 1)
		switch g.n(4) {
		case 0:
			s = s[:i]
		case 1:
			s = s[:i] + string([]byte{g.char(alpha)}) + s[i:]
		case 2:
			if i < len(s) {
				s = s[:i] + s[i+1:]
			}
		default:
			if i < len(s) {
				s = s[:i] + string([]byte{g.char(alpha)}) + s[i+1:]
			}
		}
	}
	return s
}

// name builds a name that fits the elements.
func (g *gen) name(elems []elem, alpha string, run int) string {
	var b []byte
	for k := range elems {
		e := &elems[k]
		count := 1
		if e.many {
			count = g.n(run + 1)
		}
		for ; count > 0; count-- {
			c := g.char(alpha)
			for try := 0; try < 4 && !e.ok[c]; try++ {
				c = g.char(alpha)
			}
			for try := 0; try < 256 && !e.ok[c]; try++ {
				c++
			}
			b = append(b, c)
		}
	}
	return string(b)
}

// names checks a pattern with several names: fitting ones, almost fitting ones
// and unrelated ones.
func (g *gen) names(t *testing.T, pattern, alpha string, count int) {
	elems, valid := model(pattern)
	check(t, pattern, elems, valid, "")
	for ; count > 0; count-- {
		var name string
		switch g.n(6) {
		case 0:
			name = g.text(alpha, g.n(8))
		case 1, 2:
			name = g.name(elems, alpha, 4)
		case 3:
			name = g.name(elems, tiny, 3)
		default:
			a := alpha
			if g.p(30) {
				a = "/"
			}
			name = g.corrupt(g.name(elems, alpha, 4), a)
		}
		check(t, pattern, elems, valid, name)
	}
}

// ---- targets ----

// FuzzRaw gives the fuzzer's strings to Match without any change.
func FuzzRaw(f *testing.F) {
	f.Fuzz(func(t *testing.T, pattern, name string) {
		if pattern == "" && name == "" || len(pattern) > 2000 || len(name) > 2000 {
			return
		}
		elems, valid := model(pattern)
		check(t, pattern, elems, valid, name)
		check(t, pattern, elems, valid, "")
		check(t, pattern, elems, valid, pattern)
	})
}

// FuzzSingle compares patterns for one byte with all 256 bytes.
func FuzzSingle(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		for k := 0; k < 6; k++ {
			alpha := g.alphabet()
			var pattern string
			switch g.n(12) {
			case 0:
				pattern = g.literal(alpha)
			case 1:
				pattern = g.pattern(alpha, 1)
			case 2, 3, 4:
				// Any bytes between brackets.
				pattern = "[" + g.text(alpha, g.n(7)) + "]"
			case 5:
				pattern = "[" + g.text("ac-!\\]-", g.n(8)) + "]"
			default:
				pattern = g.set(alpha, 1+g.n(4))
			}
			elems, valid := model(pattern)
			check(t, pattern, elems, valid, "")
			if !valid {
				check(t, pattern, elems, valid, "a")
				continue
			}
			for c := 0; c < 256; c++ {
				check(t, pattern, elems, valid, string([]byte{byte(c)}))
			}
		}
	})
}

// FuzzStars uses few different bytes, so that stars must go back often.
func FuzzStars(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		parts := []string{"a", "a", "b", "/", "/", "*", "*", "*", "**", "**", "?", "[!a]", "***"}
		for k := 0; k < 12; k++ {
			var b strings.Builder
			for n := g.n(10); n > 0; n-- {
				b.WriteString(parts[g.n(len(parts))])
			}
			g.names(t, b.String(), tiny, 10)
		}
	})
}

// FuzzMixed uses the whole syntax, with valid and invalid patterns.
func FuzzMixed(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		for k := 0; k < 12; k++ {
			alpha := g.alphabet()
			pattern := g.pattern(alpha, g.n(7))
			if g.p(25) {
				pattern = g.corrupt(pattern, special)
			}
			if g.p(5) {
				pattern = g.text(special, g.n(10))
			}
			g.names(t, pattern, alpha, 7)
		}
	})
}

// FuzzLong uses long patterns and names, and patterns with so many stars that
// a matcher that tries all possibilities does not come to an end.
func FuzzLong(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		alpha := g.alphabet()
		var pattern, name string
		switch g.n(5) {
		case 0:
			units := []string{"*a", "**a", "*a**a", "*?a", "**[ab]", "*a*", "**a*a", "**/*a"}
			unit := units[g.n(len(units))]
			pattern = strings.Repeat(unit, 25+g.n(10)) + []string{"b", "/b", "c", ""}[g.n(4)]
			fill := []string{"a", "a", "aa/", "/a"}[g.n(4)]
			name = strings.Repeat(fill, 120/len(fill)) + []string{"", "b", "/", "/b"}[g.n(4)]
		case 1:
			for try := 0; try < 8; try++ {
				pattern = g.pattern(alpha, 20+g.n(100))
				if _, ok := model(pattern); ok {
					break
				}
			}
		case 2:
			var b strings.Builder
			for n := g.n(400); n > 0; n-- {
				b.WriteString(g.literal(alpha))
			}
			pattern = b.String()
		case 3:
			var b strings.Builder
			b.WriteString("[" + []string{"", "!"}[g.n(2)])
			for n := 1 + g.n(300); n > 0; n-- {
				b.WriteString("\\" + string([]byte{g.char(alpha)}))
			}
			pattern = b.String() + "]" + g.literal(alpha)
		default:
			pattern = g.pattern(alpha, 1+g.n(5))
		}
		elems, valid := model(pattern)
		if name != "" {
			check(t, pattern, elems, valid, name)
			return
		}
		run := 8
		if len(elems) < 10 {
			run = 700
		}
		name = g.name(elems, alpha, run)
		check(t, pattern, elems, valid, name)
		check(t, pattern, elems, valid, g.corrupt(name, alpha))
		check(t, pattern, elems, valid, name+string([]byte{g.char(alpha)}))
		if name != "" {
			check(t, pattern, elems, valid, name[:len(name)-1])
		}
		check(t, pattern+"\\", nil, false, name)
	})
}

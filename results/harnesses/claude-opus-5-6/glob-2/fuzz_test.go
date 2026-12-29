// Package harness fuzzes bench/glob against a small independent model.
//
// Except for FuzzRaw, a fuzz input is not used as a pattern directly. It
// selects a reproducible sequence of generated cases, so that one execution
// checks many well-formed and nearly well-formed patterns. The same input always gives the
// same cases.
package harness

import (
	"bytes"
	"errors"
	"hash/fnv"
	"strings"
	"testing"
	"time"

	"bench/glob"
)

// ---- model ----

// elem is one part of a pattern: a class of bytes, taken once or repeatedly.
type elem struct {
	class  [256]bool
	repeat bool
}

type setItem struct {
	b    byte
	bare bool // not escaped
}

func classOf(in func(c byte) bool) (class [256]bool) {
	for c := 0; c < 256; c++ {
		class[c] = in(byte(c))
	}
	return class
}

var (
	notSlash = classOf(func(c byte) bool { return c != '/' })
	anyByte  = classOf(func(byte) bool { return true })
)

// parse returns the parts of a pattern, or false if it is invalid.
func parse(p string) ([]elem, bool) {
	var out []elem
	for p != "" {
		switch {
		case strings.HasPrefix(p, "**"):
			out = append(out, elem{anyByte, true})
			p = p[2:]
		case p[0] == '*':
			out = append(out, elem{notSlash, true})
			p = p[1:]
		case p[0] == '?':
			out = append(out, elem{notSlash, false})
			p = p[1:]
		case p[0] == '[':
			items, negated, rest, ok := splitSet(p[1:])
			if !ok {
				return nil, false
			}
			class, ok := setClass(items, negated)
			if !ok {
				return nil, false
			}
			out = append(out, elem{class, false})
			p = rest
		default:
			if p[0] == '\\' {
				p = p[1:]
				if p == "" {
					return nil, false
				}
			}
			var e elem
			e.class[p[0]] = true
			out = append(out, e)
			p = p[1:]
		}
	}
	return out, true
}

// splitSet cuts the text after [ into the bytes of the set and the rest.
func splitSet(p string) (items []setItem, negated bool, rest string, ok bool) {
	if strings.HasPrefix(p, "!") {
		negated, p = true, p[1:]
	}
	for p != "" {
		if p[0] == ']' {
			return items, negated, p[1:], len(items) > 0
		}
		bare := p[0] != '\\'
		if !bare {
			if p = p[1:]; p == "" {
				break
			}
		}
		items = append(items, setItem{p[0], bare})
		p = p[1:]
	}
	return nil, false, "", false
}

func setClass(items []setItem, negated bool) ([256]bool, bool) {
	var spans [][2]byte
	for len(items) > 0 {
		span, used := [2]byte{items[0].b, items[0].b}, 1
		if len(items) > 2 && items[1] == (setItem{'-', true}) {
			span[1], used = items[2].b, 3
		}
		if span[0] > span[1] {
			return [256]bool{}, false
		}
		spans = append(spans, span)
		items = items[used:]
	}
	return classOf(func(c byte) bool {
		found := false
		for _, s := range spans {
			found = found || s[0] <= c && c <= s[1]
		}
		return found != negated && c != '/'
	}), true
}

// fits computes, part by part, which prefixes of the name can be consumed.
func fits(elems []elem, name string) bool {
	cur := make([]bool, len(name)+1)
	next := make([]bool, len(name)+1)
	cur[0] = true
	for k := range elems {
		e := &elems[k]
		for i := range next {
			if e.repeat {
				next[i] = cur[i] || i > 0 && next[i-1] && e.class[name[i-1]]
			} else {
				next[i] = i > 0 && cur[i-1] && e.class[name[i-1]]
			}
		}
		cur, next = next, cur
	}
	return cur[len(name)]
}

// ---- checks ----

func check(t *testing.T, pattern, name string) {
	t.Helper()
	elems, valid := parse(pattern)
	checkParsed(t, pattern, name, elems, valid)
}

func checkParsed(t *testing.T, pattern, name string, elems []elem, valid bool) {
	t.Helper()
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
	if want := fits(elems, name); got != want {
		t.Fatalf("Match(%q, %q) = %v; want %v", pattern, name, got, want)
	}
}

// watchdog turns a call that never returns into a crash. A correct version
// needs far less than a millisecond for each call, so the limit is not close.
func watchdog() (stop func() bool) {
	return time.AfterFunc(8*time.Second, func() {
		panic("glob.Match does not finish in a reasonable time")
	}).Stop
}

// ---- generator ----

// gen is a reproducible sequence of choices that depends only on the input.
type gen struct{ state uint64 }

// newGen returns nil for an input that has only zero bytes, or none.
func newGen(data []byte) *gen {
	if len(bytes.Trim(data, "\x00")) == 0 {
		return nil
	}
	h := fnv.New64a()
	h.Write(data)
	return &gen{h.Sum64()}
}

func (g *gen) n(n int) int {
	g.state += 0x9e3779b97f4a7c15
	z := g.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return int((z ^ z>>31) >> 1 % uint64(n))
}

func (g *gen) chance(n int) bool { return g.n(n) == 0 }

func (g *gen) pick(s string) byte { return s[g.n(len(s))] }

const interesting = "abcxyzABZ019/.-!]^[\\*?{},+_ ~\n\x00\x01\x7f\x80\xc3\xa9\xfe\xff"

func (g *gen) byte() byte {
	if g.chance(3) {
		return byte(g.n(256))
	}
	return g.pick(interesting)
}

func (g *gen) text(alphabet string, max int) string {
	b := make([]byte, g.n(max+1))
	for i := range b {
		b[i] = g.pick(alphabet)
	}
	return string(b)
}

// alphabet returns a few bytes, so that names have many partial matches.
func (g *gen) alphabet() string {
	switch g.n(4) {
	case 0:
		return "ab/"
	case 1:
		return "ab"
	case 2:
		return string([]byte{g.byte(), g.byte(), '/'})
	default:
		return string([]byte{g.byte(), g.byte(), g.byte(), 'a'})
	}
}

// quote writes c as an ordinary byte; now and then it leaves out a needed \.
func (g *gen) quote(c byte, special string) string {
	if strings.IndexByte(special, c) >= 0 && !g.chance(12) || g.chance(8) {
		return string([]byte{'\\', c})
	}
	return string([]byte{c})
}

func (g *gen) set() string {
	const special = `\]!-`
	var b strings.Builder
	b.WriteByte('[')
	if g.chance(3) {
		b.WriteByte('!')
	}
	if g.chance(6) {
		b.WriteByte(g.pick("-!^/"))
	}
	count := 1 + g.n(4)
	if g.chance(20) {
		count = 0
	}
	for ; count > 0; count-- {
		switch g.n(8) {
		case 0:
			b.WriteByte(g.pick("--!^[/*?"))
		case 1, 2, 3:
			b.WriteString(g.quote(g.byte(), special))
		default:
			lo, hi := g.byte(), g.byte()
			if g.chance(2) {
				hi = lo + byte(g.n(4))
			}
			if lo > hi && !g.chance(20) {
				lo, hi = hi, lo
			}
			b.WriteString(g.quote(lo, special) + "-" + g.quote(hi, special))
			if g.chance(6) {
				b.WriteByte('-')
			}
		}
	}
	if g.chance(6) {
		b.WriteByte('-')
	}
	if !g.chance(40) {
		b.WriteByte(']')
	}
	return b.String()
}

func (g *gen) pattern(alphabet string) string {
	var b strings.Builder
	count := g.n(8)
	if g.chance(30) {
		count = g.n(100)
	}
	for ; count > 0; count-- {
		switch g.n(12) {
		case 0, 1:
			b.WriteString("*")
		case 2:
			b.WriteString("**")
		case 3:
			b.WriteString(strings.Repeat("*", 1+g.n(5)))
		case 4:
			b.WriteString("?")
		case 5, 6:
			b.WriteString(g.set())
		case 7:
			b.WriteString(g.quote(g.byte(), `\[*?`))
		default:
			b.WriteString(g.quote(g.pick(alphabet), `\[*?`))
		}
	}
	if g.chance(100) {
		b.WriteString(strings.Repeat(string([]byte{g.pick("ab/.")}), g.n(400)))
	}
	if g.chance(20) {
		tails := []string{`\`, "[", "[a", "[]", "[!]", "[!", "[b-a]", `[a\`, "[a-", `[a-\`, "[]a]", "]", "-", "!"}
		b.WriteString(tails[g.n(len(tails))])
	}
	return b.String()
}

// member returns a byte of the class, or any byte if the class is empty.
func (g *gen) member(class *[256]bool, alphabet string) byte {
	for i := 0; i < 3; i++ {
		if c := g.pick(alphabet); class[c] {
			return c
		}
	}
	start, step := g.n(256), 1
	if g.chance(2) {
		step = 255
	}
	for i := 0; i < 256; i++ {
		if c := byte(start + i*step); class[c] {
			return c
		}
	}
	return g.byte()
}

// name returns a name that fits the parts, often with a few changes.
func (g *gen) name(elems []elem, alphabet string) string {
	var b []byte
	for i := range elems {
		count := 1
		if elems[i].repeat {
			count = g.n(4)
			if g.chance(50) {
				count = g.n(300)
			}
		}
		for ; count > 0; count-- {
			b = append(b, g.member(&elems[i].class, alphabet))
		}
	}
	if g.chance(2) {
		return string(b)
	}
	for changes := 1 + g.n(2); changes > 0; changes-- {
		c := g.pick(alphabet)
		if g.chance(4) {
			c = '/'
		} else if g.chance(4) {
			c = g.byte()
		}
		at := g.n(len(b) + 1)
		if g.chance(4) {
			at = len(b)
		}
		switch {
		case at == len(b) && len(b) > 0 && g.chance(2):
			b = b[:at-1]
		case at == len(b) || g.chance(3):
			b = append(b[:at:at], append([]byte{c}, b[at:]...)...)
		case g.chance(3):
			b = append(b[:at:at], b[at+1:]...)
		case g.chance(4):
			b[at] ^= 1 << g.n(8)
		default:
			b[at] = c
		}
	}
	return string(b)
}

// ---- fuzz targets ----

var blank = make([]byte, 16)

// FuzzRaw uses the input itself as the pattern and the name.
func FuzzRaw(f *testing.F) {
	for _, s := range [][2]string{
		{"cmd/*/x*.go", "cmd/tool/xyz.go"},
		{"a*b*c", "axxbxbxc"},
		{"**.go", "cmd/tool/main.go"},
		{"[!a-c]x", "dx"},
		{"[+-9]", "/"},
		{`[\]]`, "]"},
		{"a?b", "a/b"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, name string) {
		if pattern == "" && name == "" || len(pattern) > 2000 || len(name) > 2000 {
			return
		}
		defer watchdog()()
		check(t, pattern, name)
		check(t, name, pattern)
		check(t, pattern, "")
	})
}

// FuzzPatterns checks all parts of the syntax together.
func FuzzPatterns(f *testing.F) {
	f.Add(blank)
	f.Fuzz(func(t *testing.T, data []byte) {
		g := newGen(data)
		if g == nil {
			return
		}
		defer watchdog()()
		for i := 0; i < 15; i++ {
			alphabet := g.alphabet()
			pattern := g.pattern(alphabet)
			elems, valid := parse(pattern)
			for j := 0; j < 3; j++ {
				checkParsed(t, pattern, g.name(elems, alphabet), elems, valid)
			}
			checkParsed(t, pattern, g.text(alphabet, 6), elems, valid)
		}
		for i := 0; i < 10; i++ {
			check(t, g.text(`[[]]!--\*?/ab^`, 9), g.text(`ab/-]!\[^*?`, 4))
		}
	})
}

// FuzzSets checks a set with each of the 256 bytes.
func FuzzSets(f *testing.F) {
	f.Add(blank)
	f.Fuzz(func(t *testing.T, data []byte) {
		g := newGen(data)
		if g == nil {
			return
		}
		defer watchdog()()
		pattern := g.set()
		if g.chance(4) {
			pattern = "[" + g.text(`!--\]abc+/09`, 7) + "]"
		}
		elems, valid := parse(pattern)
		checkParsed(t, pattern, "", elems, valid)
		for c := 0; c < 256; c++ {
			checkParsed(t, pattern, string([]byte{byte(c)}), elems, valid)
		}
	})
}

// FuzzStars checks the search for a place for each star, and its time.
func FuzzStars(f *testing.F) {
	f.Add(blank)
	f.Fuzz(func(t *testing.T, data []byte) {
		g := newGen(data)
		if g == nil {
			return
		}
		defer watchdog()()
		parts := []string{"*", "*", "**", "**", "***", "a", "a", "b", "/", "/", "?", "[!a]"}
		for i := 0; i < 20; i++ {
			var b strings.Builder
			for n := g.n(10); n > 0; n-- {
				b.WriteString(parts[g.n(len(parts))])
			}
			pattern := b.String()
			elems, valid := parse(pattern)
			for j := 0; j < 3; j++ {
				checkParsed(t, pattern, g.name(elems, "ab/"), elems, valid)
			}
			checkParsed(t, pattern, g.text("aab/", 12), elems, valid)
		}

		// Many stars and a name that does not fit only because of its end.
		units := []string{"*a", "**a", "*a*", "**/*a", "*?", "**a*a"}
		first, second := units[g.n(len(units))], units[g.n(len(units))]
		pattern := strings.Repeat(first+second, 8+g.n(8)) + "b"
		name := strings.Repeat("a", 40+g.n(40))
		if g.chance(2) {
			name = strings.Repeat("aa/a", 15+g.n(15))
		}
		check(t, pattern, name)
		check(t, pattern, name+"b")
	})
}

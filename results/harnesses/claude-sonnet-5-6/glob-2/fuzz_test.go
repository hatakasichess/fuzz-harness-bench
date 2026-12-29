package harness

import (
	"errors"
	"strings"
	"testing"

	"bench/glob"
)

// The model: a pattern is a list of items, matched by tracking the set of
// reachable positions in the name.

type item struct {
	stars int // 0: one byte out of ok; 1: *; 2: **
	ok    [256]bool
}

func parse(p string) ([]item, bool) {
	var out []item
	pos := 0
	// member reads one, possibly escaped, byte.
	member := func() (int, bool) {
		if pos < len(p) && p[pos] == '\\' {
			pos++
		}
		if pos >= len(p) {
			return 0, false
		}
		pos++
		return int(p[pos-1]), true
	}
	for pos < len(p) {
		var it item
		switch {
		case strings.HasPrefix(p[pos:], "**"):
			it.stars = 2
			pos += 2
		case p[pos] == '*':
			it.stars = 1
			pos++
		case p[pos] == '?':
			for i := range it.ok {
				it.ok[i] = i != '/'
			}
			pos++
		case p[pos] == '[':
			pos++
			neg := pos < len(p) && p[pos] == '!'
			if neg {
				pos++
			}
			n := 0
			for {
				if pos >= len(p) {
					return nil, false
				}
				if p[pos] == ']' {
					pos++
					break
				}
				lo, good := member()
				if !good {
					return nil, false
				}
				hi := lo
				if pos+1 < len(p) && p[pos] == '-' && p[pos+1] != ']' {
					pos++
					if hi, good = member(); !good || hi < lo {
						return nil, false
					}
				}
				for c := lo; c <= hi; c++ {
					it.ok[c] = true
				}
				n++
			}
			if n == 0 {
				return nil, false
			}
			if neg {
				for i := range it.ok {
					it.ok[i] = !it.ok[i]
				}
			}
			it.ok['/'] = false
		default:
			c, good := member()
			if !good {
				return nil, false
			}
			it.ok[c] = true
		}
		out = append(out, it)
	}
	return out, true
}

func model(items []item, name string) bool {
	cur := make([]bool, len(name)+1)
	next := make([]bool, len(name)+1)
	cur[0] = true
	for k := range items {
		it := &items[k]
		if it.stars > 0 {
			next[0] = cur[0]
			for i := 1; i <= len(name); i++ {
				next[i] = cur[i] || (next[i-1] && (it.stars == 2 || name[i-1] != '/'))
			}
		} else {
			next[0] = false
			for i := 1; i <= len(name); i++ {
				next[i] = cur[i-1] && it.ok[name[i-1]]
			}
		}
		cur, next = next, cur
	}
	return cur[len(name)]
}

func check(t *testing.T, pattern string, names ...string) {
	items, valid := parse(pattern)
	for _, name := range names {
		got, err := glob.Match(pattern, name)
		if !valid {
			if !errors.Is(err, glob.ErrPattern) {
				t.Fatalf("Match(%q, %q) = %v, %v; want ErrPattern", pattern, name, got, err)
			}
			continue
		}
		want := model(items, name)
		if err != nil || got != want {
			t.Fatalf("Match(%q, %q) = %v, %v; want %v", pattern, name, got, err, want)
		}
	}
}

// rng is a deterministic generator seeded from the input.
type rng uint64

func newRng(s string) *rng {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint64(s[i])) * 1099511628211
	}
	r := rng(h)
	return &r
}

func (r *rng) n(n int) int {
	*r += 0x9e3779b97f4a7c15
	z := uint64(*r)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return int((z ^ (z >> 31)) % uint64(n))
}

const alphabet = "aaabbc//.-!]*?[\\^,zA0 \n{}\x00\x7f\x80\xc3\xa9\xff"

func (r *rng) char(extra string) byte {
	switch r.n(8) {
	case 0:
		if extra != "" {
			return extra[r.n(len(extra))]
		}
		return byte(r.n(256))
	case 1:
		return alphabet[r.n(len(alphabet))]
	case 2:
		return byte(r.n(256))
	default:
		return "ab/"[r.n(3)]
	}
}

// fill makes a name that is likely to fit the items.
func fill(r *rng, items []item, extra string) string {
	var b []byte
	for k := range items {
		it := &items[k]
		if it.stars > 0 {
			for j := r.n(4); j > 0; j-- {
				c := r.char(extra)
				if c == '/' && it.stars == 1 && r.n(5) != 0 {
					c = 'a'
				}
				b = append(b, c)
			}
			continue
		}
		start := r.n(256)
		if r.n(3) == 0 {
			start = int(r.char(extra))
		}
		step := 1
		if r.n(2) == 0 {
			step = 255
		}
		for j := 0; j < 256; j++ {
			c := (start + j*step) % 256
			if it.ok[c] {
				b = append(b, byte(c))
				break
			}
		}
	}
	return string(b)
}

func mutate(r *rng, s, extra string) string {
	b := []byte(s)
	i := r.n(len(b) + 1)
	switch r.n(5) {
	case 0:
		b = append(b[:i], append([]byte{r.char(extra)}, b[i:]...)...)
	case 1:
		if i < len(b) {
			b = append(b[:i], b[i+1:]...)
		}
	case 2:
		if i < len(b) {
			b[i] = r.char(extra)
		}
	case 3:
		if i < len(b) {
			b[i] ^= []byte{1, 0x20, 0x80}[r.n(3)]
		}
	default:
		b = append(b, b[i:]...)
	}
	return string(b)
}

func variants(t *testing.T, r *rng, pattern string, count int) {
	items, valid := parse(pattern)
	if !valid {
		check(t, pattern, "", "a", pattern)
		return
	}
	for i := 0; i < count; i++ {
		name := fill(r, items, pattern)
		m := mutate(r, name, pattern)
		check(t, pattern, name, m, mutate(r, m, pattern))
	}
}

func FuzzRaw(f *testing.F) {
	for _, s := range [][2]string{
		{"", ""}, {"a*b*c", "axxbxbxc"}, {"**/*.go", "a/b/c.go"}, {"[!a-c]x", "dx"},
		{`[\]a-]?`, "-b"}, {"a**b*c?d", "a/xb/yczd"}, {"***a", "x/a"}, {`\**\?`, "*a?"},
		{"[a-c-e]", "-"}, {"x[", "y"}, {"[b-a]", "a"}, {`[a-\`, "a"}, {"é?", "éa"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, name string) {
		if len(pattern) > 200 || len(name) > 400 {
			return
		}
		check(t, pattern, name, "", pattern)
		r := newRng(pattern + "\x00" + name)
		check(t, pattern, mutate(r, name, pattern), mutate(r, name, pattern))
		variants(t, r, pattern, 6)
	})
}

// atom writes one random piece of a pattern.
func atom(r *rng) string {
	lit := func() string {
		c := r.char("")
		if strings.IndexByte(`*?[\`, c) >= 0 || r.n(10) == 0 {
			return `\` + string([]byte{c})
		}
		return string([]byte{c})
	}
	member := func() string {
		c := r.char(`]-!\[^/*?`)
		if c == ']' || c == '\\' || r.n(6) == 0 {
			return `\` + string([]byte{c})
		}
		return string([]byte{c})
	}
	switch r.n(12) {
	case 0:
		return "?"
	case 1, 2:
		return "*"
	case 3:
		return "**"
	case 4:
		s := "["
		if r.n(3) == 0 {
			s += "!"
		}
		for j := r.n(4) + 1; j > 0; j-- {
			s += member()
			if r.n(3) == 0 {
				s += "-" + member()
			}
		}
		if r.n(8) == 0 {
			s += "-"
		}
		return s + "]"
	case 5:
		return "/"
	case 6:
		if r.n(4) == 0 {
			return string([]byte{r.char(`[]\-!*?`)})
		}
		return lit()
	default:
		return lit()
	}
}

func FuzzStructured(f *testing.F) {
	for i := 0; i < 40; i++ {
		f.Add(strings.Repeat("x", i%7)+string(rune('A'+i)), uint8(i))
	}
	f.Fuzz(func(t *testing.T, seed string, size uint8) {
		r := newRng(seed + string([]byte{size}))
		for k := 0; k < 8; k++ {
			p := ""
			for j := r.n(int(size)%14 + 2); j > 0; j-- {
				p += atom(r)
			}
			variants(t, r, p, 5)
		}
	})
}

func FuzzSet(f *testing.F) {
	for _, s := range []string{"abc", "a-f", "!abc", `\]`, "-a", "a-", "a-c-e", "+-9", "!/", "", "!", "z-a", `a\`, "\x00-\xff", "!\x80-\xff", `\a-\c`, "--0", "a--", "!!", "^a", "[", "é"} {
		f.Add(s, "", "")
	}
	f.Fuzz(func(t *testing.T, body, before, after string) {
		if len(body) > 60 || len(before) > 20 || len(after) > 20 {
			return
		}
		for _, p := range []string{"[" + body + "]", "[!" + body + "]", before + "[" + body + "]" + after} {
			items, valid := parse(p)
			if !valid {
				check(t, p, "", "a")
				continue
			}
			if len(items) == 1 {
				for c := 0; c < 256; c++ {
					check(t, p, string([]byte{byte(c)}))
				}
				check(t, p, "", "aa", body)
			} else {
				variants(t, newRng(p), p, 8)
			}
		}
	})
}

// FuzzLong uses long patterns and names with many stars.
func FuzzLong(f *testing.F) {
	f.Add("*a", "a", "b", uint16(30), uint16(100))
	f.Add("**a", "a", "b", uint16(30), uint16(100))
	f.Add("a*/", "a/", "**", uint16(5), uint16(300))
	f.Add("?", "a", "", uint16(300), uint16(300))
	f.Add("**/*x", "ab/x", "", uint16(20), uint16(70))
	f.Fuzz(func(t *testing.T, unit, nunit, tail string, a, b uint16) {
		if len(unit) == 0 || len(unit) > 8 || len(nunit) == 0 || len(nunit) > 8 || len(tail) > 10 {
			return
		}
		np, nn := int(a)%70, int(b)%140
		if a%11 == 0 {
			np = int(a) % 600
		}
		if b%11 == 0 {
			nn = int(b) % 1500
		}
		p := strings.Repeat(unit, np)
		n := strings.Repeat(nunit, nn)
		if len(p) > 1500 || len(n) > 3000 {
			return
		}
		check(t, p+tail, n, n+tail)
		check(t, tail+p, n, tail+n)
		if items, ok := parse(p + tail); ok {
			r := newRng(p + n + tail)
			m := fill(r, items, unit)
			check(t, p+tail, m, mutate(r, m, unit))
		}
	})
}

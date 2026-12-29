package harness

import (
	"errors"
	"strings"
	"testing"

	"bench/glob"
)

// The model: a pattern is a list of byte classes, some of them repeated.
type item struct {
	class  [256]bool
	repeat bool
}

func readByte(p string) (byte, string, bool) {
	if p == "" || p == `\` {
		return 0, "", false
	}
	if p[0] == '\\' {
		return p[1], p[2:], true
	}
	return p[0], p[1:], true
}

func parse(p string) (items []item, ok bool) {
	for p != "" {
		var it item
		switch {
		case strings.HasPrefix(p, "**"):
			p = p[2:]
			it.repeat = true
			for i := range it.class {
				it.class[i] = true
			}
		case p[0] == '*' || p[0] == '?':
			it.repeat = p[0] == '*'
			p = p[1:]
			for i := range it.class {
				it.class[i] = i != '/'
			}
		case p[0] == '[':
			p = p[1:]
			neg := strings.HasPrefix(p, "!")
			if neg {
				p = p[1:]
			}
			count := 0
			for !strings.HasPrefix(p, "]") {
				lo, rest, ok := readByte(p)
				if !ok {
					return nil, false
				}
				hi := lo
				p = rest
				if len(p) >= 2 && p[0] == '-' && p[1] != ']' {
					hi, p, ok = readByte(p[1:])
					if !ok || hi < lo {
						return nil, false
					}
				}
				for c := int(lo); c <= int(hi); c++ {
					it.class[c] = true
				}
				count++
			}
			p = p[1:]
			if count == 0 {
				return nil, false
			}
			if neg {
				for i := range it.class {
					it.class[i] = !it.class[i]
				}
			}
			it.class['/'] = false
		default:
			c, rest, ok := readByte(p)
			if !ok {
				return nil, false
			}
			p = rest
			it.class[c] = true
		}
		items = append(items, it)
	}
	return items, true
}

// fits tracks the set of name prefixes that the items so far can produce.
func fits(items []item, name string) bool {
	cur := make([]bool, len(name)+1)
	cur[0] = true
	for k := range items {
		it := &items[k]
		if it.repeat {
			for i := 0; i < len(name); i++ {
				if cur[i] && it.class[name[i]] {
					cur[i+1] = true
				}
			}
			continue
		}
		for i := len(name); i > 0; i-- {
			cur[i] = cur[i-1] && it.class[name[i-1]]
		}
		cur[0] = false
	}
	return cur[len(name)]
}

func checkParsed(t *testing.T, items []item, ok bool, pattern, name string) {
	got, err := glob.Match(pattern, name)
	if !ok {
		if !errors.Is(err, glob.ErrPattern) {
			t.Fatalf("Match(%q, %q) = %v, %v; want ErrPattern", pattern, name, got, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("Match(%q, %q): unexpected error %v", pattern, name, err)
	}
	if want := fits(items, name); got != want {
		t.Fatalf("Match(%q, %q) = %v, want %v", pattern, name, got, want)
	}
}

func check(t *testing.T, pattern, name string) {
	items, ok := parse(pattern)
	checkParsed(t, items, ok, pattern, name)
}

type source struct{ data []byte }

func (s *source) next() int {
	if len(s.data) == 0 {
		return 0
	}
	b := s.data[0]
	s.data = s.data[1:]
	return int(b)
}

const alphabet = "abc/.-!][\\*?^z09A{},"

func (s *source) char() byte {
	v := s.next()
	if v < 200 {
		return alphabet[v%len(alphabet)]
	}
	return byte(s.next())
}

// member returns a byte that is in the class (or not), if there is one.
func member(class *[256]bool, start int, in bool) byte {
	for i := 0; i < 256; i++ {
		c := (start + i) % 256
		if class[c] == in {
			return byte(c)
		}
	}
	return byte(start)
}

// nameFor builds a name that usually fits the items.
func nameFor(items []item, s *source) string {
	var b []byte
	for i := range items {
		it := &items[i]
		n := 1
		if it.repeat {
			n = s.next() % 4
		}
		for ; n > 0; n-- {
			b = append(b, member(&it.class, int(s.char()), true))
		}
	}
	return string(b)
}

// around checks a name and its close neighbours.
func around(t *testing.T, items []item, pattern, name string, pos int) {
	checkParsed(t, items, true, pattern, name)
	try := func(n string) { checkParsed(t, items, true, pattern, n) }
	try(name + "/")
	try("/" + name)
	try(name + "a")
	try("a" + name)
	if name == "" {
		return
	}
	try(name[1:])
	try(name[:len(name)-1])
	for k := 0; k < 3 && k < len(name); k++ {
		i := (pos + k*(len(name)/3+1)) % len(name)
		a, c, b := name[:i], name[i], name[i+1:]
		try(a + b)
		try(a + "/" + b)
		try(a + "/" + name[i:])
		try(a + string([]byte{c, c}) + b)
		try(a + string([]byte{c + 1}) + b)
		try(a + string([]byte{c - 1}) + b)
		try(a + string([]byte{c ^ 0x20}) + b)
		try(a + string([]byte{c ^ 0x80}) + b)
	}
}

func FuzzRaw(f *testing.F) {
	seeds := [][2]string{
		{"a*b*c", "axxbxbxc"}, {"**/*.go", "a/b/c.go"}, {"**a*b", "x/a/yab"}, {"a/**/*x?", "a/b/c/dxe"},
		{"***", "a/b"}, {`[!a-c\]]x`, "dx"}, {`[-a-c-e-]`, "-"}, {`\**[?*]`, "*a?"}, {"[\x80-\xff]?", "\x90a"},
		{`[a-\]]`, "^"}, {`[\--0]`, "."}, {"[a!]", "!"}, {"**/a", "a"}, {"*a**b*c", "a/bxc"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1], []byte{1, 2, 3, 4})
	}
	f.Fuzz(func(t *testing.T, pattern, name string, choice []byte) {
		if len(pattern) > 200 || len(name) > 400 {
			return
		}
		items, ok := parse(pattern)
		checkParsed(t, items, ok, pattern, name)
		if !ok {
			checkParsed(t, items, ok, pattern, "")
			return
		}
		s := &source{choice}
		pos := s.next()
		around(t, items, pattern, nameFor(items, s), pos)
	})
}

func (s *source) esc(c byte) string {
	if c == '\\' || c == ']' || c == '-' || c == '!' || s.next()%8 == 0 {
		return `\` + string([]byte{c})
	}
	return string([]byte{c})
}

func (s *source) piece() string {
	switch s.next() % 10 {
	case 0:
		return "?"
	case 1:
		return "*"
	case 2:
		return "**"
	case 3:
		return "/"
	case 4, 5:
		p := "["
		if s.next()%3 == 0 {
			p += "!"
		}
		for n := s.next()%4 + 1; n > 0; n-- {
			switch s.next() % 4 {
			case 0:
				lo, hi := s.char(), s.char()
				if lo > hi {
					lo, hi = hi, lo
				}
				p += s.esc(lo) + "-" + s.esc(hi)
			case 1:
				p += string([]byte{s.char()}) // raw, may change the meaning
			case 2:
				p += "-"
			default:
				p += s.esc(s.char())
			}
		}
		return p + "]"
	case 6:
		return `\` + string([]byte{s.char()})
	case 7:
		return string([]byte{s.char()})
	default:
		return string("ab"[s.next()%2])
	}
}

func FuzzStructured(f *testing.F) {
	f.Add([]byte{1, 8, 0, 2, 8, 1, 3, 2, 8, 0, 1, 1, 1, 2, 3, 4, 5, 6, 7, 8})
	f.Add([]byte{4, 4, 0, 2, 0, 0, 1, 2, 2, 3, 0, 1, 2, 3})
	f.Add([]byte{7, 2, 8, 0, 3, 1, 8, 1, 2, 8, 0, 1, 9, 9, 9, 9, 3, 3, 3, 3})
	f.Fuzz(func(t *testing.T, data []byte) {
		s := &source{data}
		pattern := ""
		for n := s.next()%10 + 1; n > 0; n-- {
			pattern += s.piece()
		}
		items, ok := parse(pattern)
		if !ok {
			checkParsed(t, items, ok, pattern, "a")
			return
		}
		pos := s.next()
		around(t, items, pattern, nameFor(items, s), pos)
		around(t, items, pattern, nameFor(items, s), pos+1)
		// truncated patterns, often invalid
		cut := pattern[:pos%(len(pattern)+1)]
		check(t, cut, nameFor(items, s))
	})
}

// FuzzSet tries every byte against one set.
func FuzzSet(f *testing.F) {
	for _, s := range []string{"a-c", "!a", `\]`, "-a", "a-", "a-c-e", "--0", "+-9", "!", "\x00-\xff", "!!", `a\-z`, `\\`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 24 {
			return
		}
		pattern := "[" + body + "]"
		items, ok := parse(pattern)
		for c := 0; c < 256; c++ {
			checkParsed(t, items, ok, pattern, string([]byte{byte(c)}))
			if !ok {
				break
			}
		}
		check(t, body, body)
		check(t, "["+body, "a")
		check(t, "x"+pattern+"*", "")
	})
}

// FuzzLong repeats parts, to reach long patterns and names and many stars.
func FuzzLong(f *testing.F) {
	f.Add("", "*a", "b", "", "a", "", byte(20), byte(60))
	f.Add("**/", "a", "*", "x/", "a", "b", byte(70), byte(70))
	f.Add("*", "?", "", "", "a", "", byte(255), byte(255))
	f.Add("", "**a*", "b", "", "a/", "", byte(15), byte(50))
	f.Add("x", "[ab]", "**", "x", "ab", "/c", byte(130), byte(65))
	f.Fuzz(func(t *testing.T, head, unit, tail, nhead, nunit, ntail string, k, j byte) {
		if len(head)+len(tail)+len(nhead)+len(ntail) > 40 || len(unit) > 8 || len(nunit) > 8 {
			return
		}
		pk, nk := int(k), int(j)
		if len(unit)*pk > 600 {
			pk = 600 / len(unit)
		}
		if len(nunit)*nk > 600 {
			nk = 600 / len(nunit)
		}
		pattern := head + strings.Repeat(unit, pk) + tail
		name := nhead + strings.Repeat(nunit, nk) + ntail
		items, ok := parse(pattern)
		checkParsed(t, items, ok, pattern, name)
		if ok {
			s := &source{[]byte(nunit + ntail + unit)}
			own := nameFor(items, s)
			checkParsed(t, items, ok, pattern, own)
			checkParsed(t, items, ok, pattern, own+ntail)
		}
	})
}

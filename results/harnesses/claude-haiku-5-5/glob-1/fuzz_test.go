package harness

import (
	"errors"
	"testing"

	"bench/glob"
)

// This file checks glob.Match against a small reference written from the
// documentation. The reference does not compile the pattern to tokens: it walks
// the pattern text with a memoised recursion, and it re-reads a set's text each
// time it asks whether a byte is in it.

// refByte reads one literal byte at j, where a backslash escapes the next byte.
func refByte(p string, j int) (byte, int, bool) {
	if p[j] != '\\' {
		return p[j], j + 1, true
	}
	if j+1 >= len(p) {
		return 0, 0, false
	}
	return p[j+1], j + 2, true
}

// refAtomEnd returns the index just after the atom that starts at i (which is
// not a star), and whether that atom is well formed.
func refAtomEnd(p string, i int) (int, bool) {
	switch p[i] {
	case '\\':
		if i+1 >= len(p) {
			return 0, false
		}
		return i + 2, true
	case '[':
		j := i + 1
		if j < len(p) && p[j] == '!' {
			j++
		}
		items := 0
		for j < len(p) && p[j] != ']' {
			lo, nj, ok := refByte(p, j)
			if !ok {
				return 0, false
			}
			j = nj
			items++
			if j+1 < len(p) && p[j] == '-' && p[j+1] != ']' {
				hi, nj2, ok := refByte(p, j+1)
				if !ok || hi < lo {
					return 0, false
				}
				j = nj2
			}
		}
		if j >= len(p) || items == 0 {
			return 0, false
		}
		return j + 1, true
	}
	return i + 1, true
}

// refSetHas reports whether c is accepted by the set spanning p[i:e].
func refSetHas(p string, i, e int, c byte) bool {
	if c == '/' {
		return false
	}
	k := i + 1
	neg := false
	if p[k] == '!' {
		neg = true
		k++
	}
	end := e - 1 // index of the closing bracket
	found := false
	for k < end {
		lo, nk, _ := refByte(p, k)
		hi := lo
		k = nk
		if k+1 <= end && p[k] == '-' && p[k+1] != ']' {
			var ok bool
			hi, k, ok = refByte(p, k+1)
			if !ok {
				return false
			}
		}
		if lo <= c && c <= hi {
			found = true
		}
	}
	return found != neg
}

// refSingle reports whether the one-byte atom p[i:e] accepts c.
func refSingle(p string, i, e int, c byte) bool {
	switch p[i] {
	case '?':
		return c != '/'
	case '[':
		return refSetHas(p, i, e, c)
	case '\\':
		return c == p[i+1]
	}
	return c == p[i]
}

// refValid reports whether the whole pattern is well formed.
func refValid(p string) bool {
	i := 0
	for i < len(p) {
		if p[i] == '*' {
			if i+1 < len(p) && p[i+1] == '*' {
				i += 2
			} else {
				i++
			}
			continue
		}
		e, ok := refAtomEnd(p, i)
		if !ok {
			return false
		}
		i = e
	}
	return true
}

type refKey struct{ pi, ni int }

// refMatch reports whether p[pi:] matches name[ni:].
func refMatch(p, name string, pi, ni int, memo map[refKey]bool) bool {
	key := refKey{pi, ni}
	if v, ok := memo[key]; ok {
		return v
	}
	var r bool
	switch {
	case pi == len(p):
		r = ni == len(name)
	case p[pi] == '*' && pi+1 < len(p) && p[pi+1] == '*':
		r = refMatch(p, name, pi+2, ni, memo) ||
			(ni < len(name) && refMatch(p, name, pi, ni+1, memo))
	case p[pi] == '*':
		r = refMatch(p, name, pi+1, ni, memo) ||
			(ni < len(name) && name[ni] != '/' && refMatch(p, name, pi, ni+1, memo))
	default:
		e, _ := refAtomEnd(p, pi)
		if ni < len(name) && refSingle(p, pi, e, name[ni]) {
			r = refMatch(p, name, e, ni+1, memo)
		}
	}
	memo[key] = r
	return r
}

// check compares glob.Match with the reference on one pattern and name.
func check(t *testing.T, pattern, name string) {
	t.Helper()
	got, err := glob.Match(pattern, name)
	if !refValid(pattern) {
		if !errors.Is(err, glob.ErrPattern) {
			t.Fatalf("Match(%q, %q): err = %v, want ErrPattern", pattern, name, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("Match(%q, %q): unexpected err %v", pattern, name, err)
	}
	want := refMatch(pattern, name, 0, 0, map[refKey]bool{})
	if got != want {
		t.Fatalf("Match(%q, %q) = %v, want %v", pattern, name, got, want)
	}
}

// FuzzMatch checks arbitrary patterns and names, including invalid patterns.
func FuzzMatch(f *testing.F) {
	seeds := [][2]string{
		{"", ""},
		{"main.go", "main.go"},
		{"ma?n.go", "main.go"},
		{"a?b", "a/b"},
		{"*.go", "cmd/main.go"},
		{"cmd/**", "cmd/a/b"},
		{"**.go", "cmd/tool/main.go"},
		{"a*b*c", "axxbxbxc"},
		{"[a-c]x", "bx"},
		{"[!a-c]x", "dx"},
		{"[+-9]", "/"},
		{`\*`, "*"},
		{`[\]]`, "]"},
		{"[-a]", "-"},
		{"[a-]", "-"},
		{"***", "a/b"},
		{`a\`, "x"},
		{"[b-a]", "x"},
		{"[]", "x"},
		{"[!]", "x"},
		{"[a", "a"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, name string) {
		check(t, pattern, name)
	})
}

// FuzzStructured builds patterns from meaningful pieces so that the star,
// double star, set and escape logic is exercised much more often.
func FuzzStructured(f *testing.F) {
	f.Add([]byte{0, 4, 5, 3}, []byte{0, 1, 2, 3, 4})
	f.Add([]byte{5, 6, 7, 8, 9}, []byte{2, 2, 0, 1})
	f.Add([]byte{12, 11, 3, 1, 10}, []byte{0, 0, 1, 1, 2, 2})
	f.Add([]byte{14, 13, 2, 0}, []byte{5, 6, 7})

	pieces := []string{
		"a", "b", "/", "?", "*", "**", "[ab]", "[!a]", "[a-b]",
		"[!/]", "[/a]", `\*`, `\?`, `\/`, "[-a]", "[a-]", `[\]]`, "[!b-c]",
	}
	alphabet := []byte("ab/*?-]")

	f.Fuzz(func(t *testing.T, pat, nm []byte) {
		if len(pat) > 16 {
			pat = pat[:16]
		}
		if len(nm) > 12 {
			nm = nm[:12]
		}
		var p []byte
		for _, b := range pat {
			p = append(p, pieces[int(b)%len(pieces)]...)
		}
		name := make([]byte, len(nm))
		for i, b := range nm {
			name[i] = alphabet[int(b)%len(alphabet)]
		}
		check(t, string(p), string(name))
	})
}

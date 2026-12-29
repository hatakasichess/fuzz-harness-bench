package harness

import (
	"errors"
	"strings"
	"testing"

	"bench/glob"
)

// refUnit is one character inside a bracket expression, with a flag saying
// whether it was escaped by a backslash.
type refUnit struct {
	b       byte
	escaped bool
}

// refClass reads a bracket expression whose opening '[' is at index open-1.
// It returns a membership test for the set and the index after the closing ']'.
func refClass(p string, open int) (func(byte) bool, int, bool) {
	i := open
	negate := false
	if i < len(p) && p[i] == '!' {
		negate = true
		i++
	}
	var units []refUnit
	for {
		if i >= len(p) {
			return nil, 0, false
		}
		if p[i] == ']' {
			break
		}
		if p[i] == '\\' {
			if i+1 >= len(p) {
				return nil, 0, false
			}
			units = append(units, refUnit{p[i+1], true})
			i += 2
			continue
		}
		units = append(units, refUnit{p[i], false})
		i++
	}
	end := i + 1
	if len(units) == 0 {
		return nil, 0, false
	}
	type span struct{ lo, hi byte }
	var spans []span
	for k := 0; k < len(units); {
		sp := span{units[k].b, units[k].b}
		if k+2 < len(units) && !units[k+1].escaped && units[k+1].b == '-' {
			sp.hi = units[k+2].b
			if sp.hi < sp.lo {
				return nil, 0, false
			}
			k += 3
		} else {
			k++
		}
		spans = append(spans, sp)
	}
	member := func(c byte) bool {
		if c == '/' {
			return false
		}
		in := false
		for _, sp := range spans {
			if c >= sp.lo && c <= sp.hi {
				in = true
				break
			}
		}
		return in != negate
	}
	return member, end, true
}

// refStep describes the single item of the pattern at index pi: its byte
// predicate (nil for a star or deep star) and the index of the next item.
type refStep struct {
	deep, star bool
	pred       func(byte) bool
	next       int
}

func refNext(p string, pi int) (refStep, bool) {
	switch p[pi] {
	case '*':
		if pi+1 < len(p) && p[pi+1] == '*' {
			return refStep{deep: true, next: pi + 2}, true
		}
		return refStep{star: true, next: pi + 1}, true
	case '?':
		return refStep{pred: func(c byte) bool { return c != '/' }, next: pi + 1}, true
	case '\\':
		if pi+1 >= len(p) {
			return refStep{}, false
		}
		lit := p[pi+1]
		return refStep{pred: func(c byte) bool { return c == lit }, next: pi + 2}, true
	case '[':
		member, end, ok := refClass(p, pi+1)
		if !ok {
			return refStep{}, false
		}
		return refStep{pred: member, next: end}, true
	default:
		lit := p[pi]
		return refStep{pred: func(c byte) bool { return c == lit }, next: pi + 1}, true
	}
}

// refValid reports whether the whole pattern is well formed.
func refValid(p string) bool {
	for pi := 0; pi < len(p); {
		st, ok := refNext(p, pi)
		if !ok {
			return false
		}
		pi = st.next
	}
	return true
}

// refMatch decides the match by recursion over (pattern index, name index),
// memoising the answers. The pattern must already be valid.
func refMatch(p, s string) bool {
	type key struct{ pi, si int }
	memo := map[key]bool{}
	var rec func(pi, si int) bool
	rec = func(pi, si int) bool {
		if pi == len(p) {
			return si == len(s)
		}
		k := key{pi, si}
		if v, seen := memo[k]; seen {
			return v
		}
		st, _ := refNext(p, pi)
		var v bool
		switch {
		case st.star || st.deep:
			v = rec(st.next, si)
			if !v && si < len(s) && (st.deep || s[si] != '/') {
				v = rec(pi, si+1)
			}
		default:
			v = si < len(s) && st.pred(s[si]) && rec(st.next, si+1)
		}
		memo[k] = v
		return v
	}
	return rec(0, 0)
}

// escapeAll writes every byte of s as an escaped literal.
func escapeAll(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteByte('\\')
		b.WriteByte(s[i])
	}
	return b.String()
}

// FuzzMatchModel compares Match with the recursive model on arbitrary patterns
// and names, including the error for invalid patterns.
func FuzzMatchModel(f *testing.F) {
	seeds := [][2]string{
		{"", ""},
		{"*.go", "cmd/main.go"},
		{"**.go", "cmd/tool/main.go"},
		{"cmd/**", "cmd/a/b"},
		{"a*b*c", "axxbxbxc"},
		{"[+-9]", "/"},
		{"[!a-c]x", "dx"},
		{`[\]]`, "]"},
		{"***", "a/b/c"},
		{"[a-]", "-"},
		{"[--/]", "."},
		{"a?b", "a/b"},
		{"[", "x"},
		{`a\`, "x"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, name string) {
		if len(pattern) > 128 || len(name) > 128 {
			return
		}
		got, err := glob.Match(pattern, name)
		if !refValid(pattern) {
			if !errors.Is(err, glob.ErrPattern) {
				t.Fatalf("Match(%q, %q) = %v, %v; want ErrPattern", pattern, name, got, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("Match(%q, %q) returned error %v", pattern, name, err)
		}
		if want := refMatch(pattern, name); got != want {
			t.Fatalf("Match(%q, %q) = %v; want %v", pattern, name, got, want)
		}
	})
}

// FuzzLiteral checks that an escaped pattern matches exactly its own text.
func FuzzLiteral(f *testing.F) {
	f.Add("main.go")
	f.Add("a/b*?[]")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 256 {
			return
		}
		p := escapeAll(s)
		got, err := glob.Match(p, s)
		if err != nil || !got {
			t.Fatalf("Match(%q, %q) = %v, %v; want true, nil", p, s, got, err)
		}
		if got, _ := glob.Match(p, s+"x"); got {
			t.Fatalf("Match(%q, %q) = true; want false", p, s+"x")
		}
		if len(s) > 0 {
			if got, _ := glob.Match(p, s[:len(s)-1]); got {
				t.Fatalf("Match(%q, %q) = true; want false", p, s[:len(s)-1])
			}
		}
	})
}

// FuzzSuffix checks the rules for * and ** against a literal suffix: ** matches
// any prefix, while * and ? match a prefix only if it has no '/'.
func FuzzSuffix(f *testing.F) {
	f.Add("go", "cmd/tool/")
	f.Add("", "a/b")
	f.Add("x/y", "/")
	f.Fuzz(func(t *testing.T, suffix, prefix string) {
		if len(suffix) > 128 || len(prefix) > 256 {
			return
		}
		name := prefix + suffix
		ps := escapeAll(suffix)
		noSlash := !strings.Contains(prefix, "/")

		if got, err := glob.Match("**"+ps, name); err != nil || !got {
			t.Fatalf("Match(%q, %q) = %v, %v; want true", "**"+ps, name, got, err)
		}
		if got, err := glob.Match("*"+ps, name); err != nil || got != noSlash {
			t.Fatalf("Match(%q, %q) = %v, %v; want %v", "*"+ps, name, got, err, noSlash)
		}
		qs := strings.Repeat("?", len(prefix)) + ps
		if got, err := glob.Match(qs, name); err != nil || got != noSlash {
			t.Fatalf("Match(%q, %q) = %v, %v; want %v", qs, name, got, err, noSlash)
		}
	})
}

// Compares Match with a slow matcher that follows the definition: it reads the
// pattern from left to right and tries every length for a star.
//
//fhb:expect score >= 95
package harness

import (
	"strings"
	"testing"

	"bench/glob"
)

// piece is one part of a pattern: a star, or a test for one byte.
type piece struct {
	star, deep bool
	fits       func(byte) bool
}

// pieces returns ok = false for an invalid pattern.
func pieces(p string) (list []piece, ok bool) {
	for p != "" {
		switch {
		case strings.HasPrefix(p, "**"):
			list, p = append(list, piece{star: true, deep: true}), p[2:]
		case p[0] == '*':
			list, p = append(list, piece{star: true}), p[1:]
		case p[0] == '?':
			list, p = append(list, piece{fits: func(c byte) bool { return c != '/' }}), p[1:]
		case p[0] == '[':
			var fits func(byte) bool
			if fits, p, ok = bracket(p[1:]); !ok {
				return nil, false
			}
			list = append(list, piece{fits: fits})
		default:
			want, rest, ok := single(p)
			if !ok {
				return nil, false
			}
			list, p = append(list, piece{fits: func(c byte) bool { return c == want }}), rest
		}
	}
	return list, true
}

// single takes one byte, or the byte after a backslash.
func single(p string) (c byte, rest string, ok bool) {
	p = strings.TrimPrefix(p, `\`)
	if p == "" {
		return 0, "", false
	}
	return p[0], p[1:], true
}

func bracket(p string) (fits func(byte) bool, rest string, ok bool) {
	p, not := strings.CutPrefix(p, "!")
	var ranges [][2]byte
	for !strings.HasPrefix(p, "]") {
		from, rest, ok := single(p)
		if !ok {
			return nil, "", false
		}
		to := from
		if len(rest) >= 2 && rest[0] == '-' && rest[1] != ']' {
			if to, rest, ok = single(rest[1:]); !ok || to < from {
				return nil, "", false
			}
		}
		ranges = append(ranges, [2]byte{from, to})
		p = rest
	}
	return func(c byte) bool {
		in := false
		for _, r := range ranges {
			in = in || r[0] <= c && c <= r[1]
		}
		return c != '/' && in != not
	}, p[1:], len(ranges) > 0
}

// follow goes from the last piece to the first. After each one, fits[i] says
// whether the pieces so far fit name[i:].
func follow(list []piece, name string) bool {
	fits := make([]bool, len(name)+1)
	fits[len(name)] = true
	for k := len(list) - 1; k >= 0; k-- {
		before := make([]bool, len(name)+1)
		for i := range before {
			if !list[k].star {
				before[i] = i < len(name) && list[k].fits(name[i]) && fits[i+1]
				continue
			}
			for j := i; j <= len(name); j++ {
				if fits[j] {
					before[i] = true
					break
				}
				if j < len(name) && name[j] == '/' && !list[k].deep {
					break
				}
			}
		}
		fits = before
	}
	return fits[0]
}

func compare(t *testing.T, pattern, name string) {
	if len(pattern) > 100 || len(name) > 100 {
		return
	}
	list, valid := pieces(pattern)
	want := valid && follow(list, name)
	got, err := glob.Match(pattern, name)
	if got != want || (err == nil) != valid {
		t.Fatalf("Match(%q, %q) = %v, %v, want %v, valid %v", pattern, name, got, err, want, valid)
	}
}

func FuzzText(f *testing.F) {
	f.Add("a[b-x]*", "ap/")
	f.Add("[!a-c]?", "/x")
	f.Add("**/a*b", "x/a/ab")
	f.Fuzz(compare)
}

// FuzzPieces puts a pattern together from pieces, and then a name that follows
// it piece by piece. Most names fit or nearly fit, which random ones never do.
func FuzzPieces(f *testing.F) {
	parts := []string{
		"*", "**", "?", "a", "b", "/", "[a-z]", "[!a]", "[!-~]", "[ab]", `\*`, "[A-Za-z]", "*", "**", "a", "/",
		"[", "]", "-", "!", `\`, "[a-", `[\a-m]`,
	}
	const bytes = "ab/zmxt-Zq*[0\xe9"
	f.Add([]byte{1, 5, 3, 0, 4}, []byte{0, 6, 0, 7, 1, 4})
	f.Add([]byte{0, 6, 1, 0}, []byte{9, 4, 2, 0})
	f.Fuzz(func(t *testing.T, pattern, choice []byte) {
		var p strings.Builder
		for _, c := range pattern {
			p.WriteString(parts[int(c)%len(parts)])
		}
		list, _ := pieces(p.String())
		var name []byte
		for i, piece := range list {
			if i >= len(choice) {
				break
			}
			c := int(choice[i])
			if piece.star || c >= 240 {
				for n := range c % 3 {
					name = append(name, bytes[(c/3+n)%len(bytes)])
				}
				continue
			}
			for n := range len(bytes) {
				if b := bytes[(c+n)%len(bytes)]; piece.fits(b) {
					name = append(name, b)
					break
				}
			}
		}
		compare(t, p.String(), string(name))
	})
}

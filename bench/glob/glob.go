// Package glob compares path names with patterns. It works on bytes.
//
// In a pattern,
//
//	?        stands for one byte, but not for /
//	*        stands for any number of bytes, also none, but not for /
//	**       stands for any number of bytes, also none, including /
//	[abc]    stands for one byte of the set
//	[a-f]    stands for one byte of the range, both ends included
//	[!abc]   stands for one byte that is not in the set
//	\x       stands for the byte x, also inside a set
//
// and every other byte stands for itself. A set never matches /, even if / is
// in the set or in a range, or if the set starts with !. Inside a set, only
// \, ], a ! at the start and a - between two bytes are special. A - that is
// the first or the last byte of a set, or directly after a range, stands for
// itself; like every other byte it can start a range. Stars are read from left to right, so *** is ** and then *.
package glob

import "errors"

// ErrPattern means that the pattern is not valid: it ends with a single \ or
// inside a set, it has an empty set such as [] or [!], or a range whose first
// byte is larger than its last.
var ErrPattern = errors.New("glob: invalid pattern")

type kind byte

const (
	exact kind = iota // one byte
	one               // ?
	set               // [...]
	star              // *
	deep              // **
)

type token struct {
	kind kind
	char byte
	set  *[256]bool
}

// Match reports whether the whole name fits the pattern. An invalid pattern is
// always an error, also if the name could be rejected without reading all of
// it. Match never panics, and its time does not explode for patterns with many
// stars.
func Match(pattern, name string) (bool, error) {
	tokens, err := compile(pattern)
	if err != nil {
		return false, err
	}
	return match(tokens, name), nil
}

func compile(pattern string) ([]token, error) {
	var tokens []token
	for i := 0; i < len(pattern); {
		c := pattern[i]
		i++
		switch c {
		case '?':
			tokens = append(tokens, token{kind: one})
		case '*':
			if i < len(pattern) && pattern[i] == '*' {
				i++
				tokens = append(tokens, token{kind: deep})
			} else {
				tokens = append(tokens, token{kind: star})
			}
		case '[':
			members, next, err := compileSet(pattern, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{kind: set, set: members})
			i = next
		case '\\':
			if i == len(pattern) {
				return nil, ErrPattern
			}
			tokens = append(tokens, token{kind: exact, char: pattern[i]})
			i++
		default:
			tokens = append(tokens, token{kind: exact, char: c})
		}
	}
	return tokens, nil
}

// compileSet reads a set. The position i is after the opening bracket, and the
// returned one is after the closing bracket.
func compileSet(pattern string, i int) (*[256]bool, int, error) {
	var members [256]bool
	negated := false
	if i < len(pattern) && pattern[i] == '!' {
		negated = true
		i++
	}
	empty := true
	for {
		if i == len(pattern) {
			return nil, 0, ErrPattern
		}
		if pattern[i] == ']' {
			i++
			break
		}
		lo, next, err := setByte(pattern, i)
		if err != nil {
			return nil, 0, err
		}
		hi := lo
		i = next
		if i+1 < len(pattern) && pattern[i] == '-' && pattern[i+1] != ']' {
			hi, i, err = setByte(pattern, i+1)
			if err != nil {
				return nil, 0, err
			}
			if hi < lo {
				return nil, 0, ErrPattern
			}
		}
		for c := int(lo); c <= int(hi); c++ {
			members[c] = true
		}
		empty = false
	}
	if empty {
		return nil, 0, ErrPattern
	}
	if negated {
		for c := range members {
			members[c] = !members[c]
		}
	}
	members['/'] = false
	return &members, i, nil
}

// setByte reads one byte of a set, which may be escaped.
func setByte(pattern string, i int) (c byte, next int, err error) {
	if pattern[i] != '\\' {
		return pattern[i], i + 1, nil
	}
	if i+1 == len(pattern) {
		return 0, 0, ErrPattern
	}
	return pattern[i+1], i + 2, nil
}

// match goes through the name once and remembers the last star and the last
// double star. If the rest does not fit, the star takes one byte more. If it
// cannot, because the byte is a /, the double star does.
func match(tokens []token, name string) bool {
	t, n := 0, 0
	starToken, starName := -1, 0
	deepToken, deepName := -1, 0
	for n < len(name) {
		if t < len(tokens) {
			switch tok := tokens[t]; tok.kind {
			case star:
				starToken, starName = t, n
				t++
				continue
			case deep:
				deepToken, deepName = t, n
				starToken = -1
				t++
				continue
			default:
				if tok.fits(name[n]) {
					t++
					n++
					continue
				}
			}
		}
		if starToken >= 0 && name[starName] != '/' {
			starName++
			t, n = starToken+1, starName
			continue
		}
		if deepToken >= 0 {
			deepName++
			starToken = -1
			t, n = deepToken+1, deepName
			continue
		}
		return false
	}
	for t < len(tokens) && (tokens[t].kind == star || tokens[t].kind == deep) {
		t++
	}
	return t == len(tokens)
}

func (t token) fits(c byte) bool {
	switch t.kind {
	case one:
		return c != '/'
	case set:
		return t.set[c]
	default:
		return t.char == c
	}
}

// Package glob is the correct package written in another way: it keeps the set
// of all positions in the pattern that fit so far. A harness must not fail on
// it.
package glob

import "errors"

var ErrPattern = errors.New("glob: invalid pattern")

// A part is a set of bytes, which is taken once or any number of times.
type part struct {
	bytes  [4]uint64
	repeat bool
}

func (p *part) add(c byte)      { p.bytes[c/64] |= 1 << (c % 64) }
func (p *part) drop(c byte)     { p.bytes[c/64] &^= 1 << (c % 64) }
func (p *part) has(c byte) bool { return p.bytes[c/64]>>(c%64)&1 == 1 }

func (p *part) invert() {
	for i := range p.bytes {
		p.bytes[i] = ^p.bytes[i]
	}
}

func Match(pattern, name string) (bool, error) {
	parts, err := split(pattern)
	if err != nil {
		return false, err
	}
	// now[i] says that the first i parts fit the name up to here.
	now := make([]bool, len(parts)+1)
	now[0] = true
	skipStars(parts, now)
	for i := range len(name) {
		next := make([]bool, len(parts)+1)
		for k := range parts {
			if !now[k] || !parts[k].has(name[i]) {
				continue
			}
			if parts[k].repeat {
				next[k] = true
			} else {
				next[k+1] = true
			}
		}
		skipStars(parts, next)
		now = next
	}
	return now[len(parts)], nil
}

func skipStars(parts []part, at []bool) {
	for k := range parts {
		if at[k] && parts[k].repeat {
			at[k+1] = true
		}
	}
}

func split(pattern string) ([]part, error) {
	var parts []part
	rest := []byte(pattern)
	take := func() (byte, error) {
		if len(rest) > 0 && rest[0] == '\\' {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			return 0, ErrPattern
		}
		c := rest[0]
		rest = rest[1:]
		return c, nil
	}
	for len(rest) > 0 {
		var p part
		switch rest[0] {
		case '*', '?':
			p.invert()
			p.repeat = rest[0] == '*'
			rest = rest[1:]
			if p.repeat && len(rest) > 0 && rest[0] == '*' {
				rest = rest[1:]
			} else {
				p.drop('/')
			}
		case '[':
			rest = rest[1:]
			not := len(rest) > 0 && rest[0] == '!'
			if not {
				rest = rest[1:]
			}
			for empty := true; ; empty = false {
				if len(rest) == 0 || empty && rest[0] == ']' {
					return nil, ErrPattern
				}
				if rest[0] == ']' {
					rest = rest[1:]
					break
				}
				from, err := take()
				if err != nil {
					return nil, err
				}
				to := from
				if len(rest) > 1 && rest[0] == '-' && rest[1] != ']' {
					rest = rest[1:]
					if to, err = take(); err != nil || to < from {
						return nil, ErrPattern
					}
				}
				for c := from; ; c++ {
					p.add(c)
					if c == to {
						break
					}
				}
			}
			if not {
				p.invert()
			}
			p.drop('/')
		default:
			c, err := take()
			if err != nil {
				return nil, err
			}
			p.add(c)
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// Package runpack is the correct package written in another way: Pack adds one
// byte at a time to the open block, and Unpack measures the result first. A
// harness must not fail on it.
package runpack

import "errors"

var ErrTruncated = errors.New("runpack: truncated data")

func Pack(src []byte) []byte {
	out := make([]byte, 0, len(src)/2)
	head := -1 // the header of the open block of copied bytes
	for len(src) > 0 {
		c := src[0]
		n := 1
		for n < len(src) && n < 130 && src[n] == c {
			n++
		}
		if n >= 3 {
			out = append(out, byte(n+125), c)
			src = src[n:]
			head = -1
			continue
		}
		if head < 0 || out[head] == 127 {
			head = len(out)
			out = append(out, 0)
		} else {
			out[head]++
		}
		out = append(out, c)
		src = src[1:]
	}
	return out
}

func Unpack(src []byte) ([]byte, error) {
	size := 0
	for i := 0; i < len(src); {
		if h := int(src[i]); h < 128 {
			size += h + 1
			i += h + 2
		} else {
			size += h - 125
			i += 2
		}
		if i > len(src) {
			return nil, ErrTruncated
		}
	}
	out := make([]byte, size)
	for to := out; len(src) > 0; {
		if h := int(src[0]); h < 128 {
			copy(to, src[1:h+2])
			to, src = to[h+1:], src[h+2:]
		} else {
			n := h - 125
			for i := range to[:n] {
				to[i] = src[1]
			}
			to, src = to[n:], src[2:]
		}
	}
	return out, nil
}

// Package runpack makes byte slices with many repeated bytes shorter.
//
// The packed form is a sequence of blocks. Each block starts with one byte h:
//
//	h = 0 to 127     h+1 bytes follow and are copied as they are (1 to 128)
//	h = 128 to 255   one byte follows and is repeated h-125 times (3 to 130)
package runpack

import "errors"

// ErrTruncated means that the packed data ends inside a block.
var ErrTruncated = errors.New("runpack: truncated data")

const (
	minRun  = 3
	maxRun  = 130
	maxCopy = 128
)

// Pack returns the packed form of src. For every src,
//
//   - Unpack(Pack(src)) gives the bytes of src again,
//   - the packed form has at most len(src) + ceil(len(src)/128) bytes.
//
// Pack does not change src, and the result does not share memory with it.
func Pack(src []byte) []byte {
	var out []byte
	start := 0 // the first byte that is not packed yet
	i := 0
	for i < len(src) {
		n := 1
		for n < maxRun && i+n < len(src) && src[i+n] == src[i] {
			n++
		}
		if n < minRun {
			i += n
			continue
		}
		out = appendCopies(out, src[start:i])
		out = append(out, 0x80|byte(n-minRun), src[i])
		i += n
		start = i
	}
	return appendCopies(out, src[start:])
}

// appendCopies adds blocks that hold the bytes of src as they are.
func appendCopies(out, src []byte) []byte {
	for len(src) > 0 {
		n := min(len(src), maxCopy)
		out = append(out, byte(n-1))
		out = append(out, src[:n]...)
		src = src[n:]
	}
	return out
}

// Unpack returns the original bytes. It accepts every sequence of complete
// blocks, also one that Pack would not produce, and returns ErrTruncated and
// no bytes if the data ends inside a block. It never panics.
//
// Unpack does not change src, and the result does not share memory with it.
func Unpack(src []byte) ([]byte, error) {
	src = src[:len(src):len(src)]
	if len(src) > 0 && int(src[0])+2 == len(src) && src[0] < 0x80 {
		// One block of copied bytes: no need to grow the result step by step.
		return append(make([]byte, 0, len(src)-1), src[1:]...), nil
	}
	var out []byte
	for i := 0; i < len(src); {
		h := src[i]
		i++
		if h < 0x80 {
			n := int(h) + 1
			if i+n > len(src) {
				return nil, ErrTruncated
			}
			out = append(out, src[i:i+n]...)
			i += n
			continue
		}
		n := int(h&0x7f) + minRun
		if i == len(src) {
			return nil, ErrTruncated
		}
		for range n {
			out = append(out, src[i])
		}
		i++
	}
	return out, nil
}

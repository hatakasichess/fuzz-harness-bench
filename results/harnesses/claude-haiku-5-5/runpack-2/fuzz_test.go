package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

// refUnpack is an independent model of the documented block format:
//
//	h < 0x80:  h+1 bytes follow and are copied
//	h >= 0x80: one byte follows and is repeated h-125 times
//
// It reports ok=false if the data ends inside a block.
func refUnpack(src []byte) ([]byte, bool) {
	var out []byte
	for i := 0; i < len(src); {
		h := src[i]
		i++
		if h < 0x80 {
			n := int(h) + 1
			if len(src)-i < n {
				return nil, false
			}
			out = append(out, src[i:i+n]...)
			i += n
			continue
		}
		if i >= len(src) {
			return nil, false
		}
		n := int(h) - 125
		for k := 0; k < n; k++ {
			out = append(out, src[i])
		}
		i++
	}
	return out, true
}

// checkPack checks the documented properties of Pack and Unpack on src.
func checkPack(t *testing.T, src []byte) {
	t.Helper()
	orig := bytes.Clone(src)

	packed := runpack.Pack(src)
	if !bytes.Equal(src, orig) {
		t.Fatalf("Pack changed its input: %x -> %x", orig, src)
	}

	maxLen := len(src) + (len(src)+127)/128
	if len(packed) > maxLen {
		t.Fatalf("Pack(%x) has %d bytes, more than %d", src, len(packed), maxLen)
	}

	// The packed form must be a valid sequence of blocks that decodes to src
	// under the documented format, independent of our Unpack.
	if m, ok := refUnpack(packed); !ok || !bytes.Equal(m, src) {
		t.Fatalf("reference decode of Pack(%x) = %x, ok=%v; want %x", src, m, ok, src)
	}

	got, err := runpack.Unpack(packed)
	if err != nil {
		t.Fatalf("Unpack(Pack(%x)) error: %v", src, err)
	}
	if !bytes.Equal(got, src) {
		t.Fatalf("Unpack(Pack(%x)) = %x", src, got)
	}

	// The packed form must not share memory with src.
	if len(packed) > 0 && len(src) > 0 {
		packed[0] ^= 0xff
		if !bytes.Equal(src, orig) {
			t.Fatalf("Pack result shares memory with its input: %x -> %x", orig, src)
		}
	}
}

// expand turns fuzz input into data made of long runs and literal stretches,
// so that run lengths near the limits and blocks near 128 bytes are common.
func expand(data []byte) []byte {
	var src []byte
	for i := 0; i+1 < len(data); i += 2 {
		v, n := data[i], int(data[i+1])
		if v&1 == 0 {
			for k := 0; k < n; k++ {
				src = append(src, v)
			}
		} else {
			for k := 0; k < n; k++ {
				src = append(src, v+byte(k))
			}
		}
	}
	return src
}

func FuzzPackRoundTrip(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("a"))
	f.Add([]byte("aaaa"))
	f.Add([]byte("abccccd"))
	f.Add(bytes.Repeat([]byte("z"), 20))
	f.Add(bytes.Repeat([]byte{0}, 131))
	f.Add(bytes.Repeat([]byte{7}, 130))
	f.Add(bytes.Repeat([]byte{7}, 129))
	f.Add(bytes.Repeat([]byte("abcdefgh"), 40))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkPack(t, data)
	})
}

func FuzzPackRuns(f *testing.F) {
	f.Add([]byte{0, 130})
	f.Add([]byte{0, 131, 1, 5})
	f.Add([]byte{2, 3, 4, 200, 6, 129})
	f.Add([]byte{8, 128, 9, 127, 10, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		checkPack(t, expand(data))
	})
}

func FuzzUnpackModel(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("\x00a"))
	f.Add([]byte("\x81a"))
	f.Add([]byte("\x80a"))
	f.Add([]byte("\xffz"))
	f.Add([]byte("\x01ab\x81c\x00d"))
	f.Add([]byte("\x80"))
	f.Add([]byte("\x0fabc"))
	f.Add([]byte("\x00a\x81"))
	f.Fuzz(func(t *testing.T, data []byte) {
		orig := bytes.Clone(data)
		want, ok := refUnpack(data)

		got, err := runpack.Unpack(data)
		if !bytes.Equal(data, orig) {
			t.Fatalf("Unpack changed its input: %x -> %x", orig, data)
		}
		if !ok {
			if !errors.Is(err, runpack.ErrTruncated) {
				t.Fatalf("Unpack(%x) error = %v, want ErrTruncated", orig, err)
			}
			if got != nil {
				t.Fatalf("Unpack(%x) returned %x with error", orig, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("Unpack(%x) error = %v, want %x", orig, err, want)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%x) = %x, want %x", orig, got, want)
		}

		// The result must not share memory with the input.
		if len(got) > 0 {
			got[0] ^= 0xff
			if !bytes.Equal(data, orig) {
				t.Fatalf("Unpack result shares memory with its input: %x -> %x", orig, data)
			}
		}
	})
}

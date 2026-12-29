package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

// refUnpack is a small independent model of the documented block format.
// It reports ok=false when the data ends inside a block.
func refUnpack(src []byte) (out []byte, ok bool) {
	i := 0
	for i < len(src) {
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
		// h = 128..255 repeats one byte h-125 times (3..130).
		n := int(h) - 125
		if i >= len(src) {
			return nil, false
		}
		for k := 0; k < n; k++ {
			out = append(out, src[i])
		}
		i++
	}
	return out, true
}

func ceilDiv128(n int) int {
	return (n + 127) / 128
}

// checkUnpack compares Unpack(data) with the model.
func checkUnpack(t *testing.T, data []byte) {
	t.Helper()
	before := bytes.Clone(data)
	got, err := runpack.Unpack(data)
	if !bytes.Equal(before, data) {
		t.Fatalf("Unpack changed its input: %x -> %x", before, data)
	}
	want, ok := refUnpack(data)
	if !ok {
		if !errors.Is(err, runpack.ErrTruncated) {
			t.Fatalf("Unpack(%x) err = %v, want ErrTruncated", data, err)
		}
		if got != nil {
			t.Fatalf("Unpack(%x) returned bytes %x together with an error", data, got)
		}
		return
	}
	if err != nil {
		t.Fatalf("Unpack(%x) err = %v, want nil", data, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Unpack(%x) = %x, want %x", data, got, want)
	}
}

// checkPack checks the documented properties of Pack on src.
func checkPack(t *testing.T, src []byte) []byte {
	t.Helper()
	before := bytes.Clone(src)
	packed := runpack.Pack(src)
	if !bytes.Equal(before, src) {
		t.Fatalf("Pack changed its input")
	}
	if limit := len(src) + ceilDiv128(len(src)); len(packed) > limit {
		t.Fatalf("Pack(%d bytes) gave %d bytes, limit %d", len(src), len(packed), limit)
	}
	// The packed form must be a sequence of complete blocks that decodes to src.
	dec, ok := refUnpack(packed)
	if !ok {
		t.Fatalf("Pack(%x) = %x is not a sequence of complete blocks", src, packed)
	}
	if !bytes.Equal(dec, src) {
		t.Fatalf("model decode of Pack(%x) = %x, want the input", src, dec)
	}
	got, err := runpack.Unpack(packed)
	if err != nil {
		t.Fatalf("Unpack(Pack(%x)) err = %v", src, err)
	}
	if !bytes.Equal(got, src) {
		t.Fatalf("Unpack(Pack(%x)) = %x", src, got)
	}
	return packed
}

// FuzzRoundTrip checks Pack and Unpack together on arbitrary bytes.
func FuzzRoundTrip(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("a"))
	f.Add([]byte("abc"))
	f.Add([]byte("aaaa"))
	f.Add([]byte("aab"))
	f.Add([]byte("abccccd"))
	f.Add(bytes.Repeat([]byte("z"), 20))
	f.Add(bytes.Repeat([]byte{0}, 300))
	f.Add(bytes.Repeat([]byte("xy"), 200))
	f.Fuzz(func(t *testing.T, src []byte) {
		packed := checkPack(t, src)

		// The result of Pack must not share memory with src.
		orig := bytes.Clone(src)
		for i := range packed {
			packed[i] ^= 0xFF
		}
		if !bytes.Equal(orig, src) {
			t.Fatalf("Pack result shares memory with its input")
		}
	})
}

// FuzzUnpack compares Unpack with an independent model on arbitrary input.
func FuzzUnpack(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("\x80"))
	f.Add([]byte("\x0fabc"))
	f.Add([]byte("\x00a\x81"))
	f.Add([]byte("\x00a"))
	f.Add([]byte("\x01ab"))
	f.Add([]byte("\x02abc"))
	f.Add([]byte("\x81a"))
	f.Add([]byte("\x00a\x81b\x01cd"))
	f.Add([]byte("\xff\x00"))
	f.Add([]byte("\x7f" + string(bytes.Repeat([]byte("q"), 128))))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkUnpack(t, data)

		// Output must not share memory with the input.
		out, err := runpack.Unpack(data)
		if err == nil && len(out) > 0 {
			before := bytes.Clone(data)
			for i := range out {
				out[i] ^= 0xFF
			}
			if !bytes.Equal(before, data) {
				t.Fatalf("Unpack result shares memory with its input")
			}
		}
	})
}

// FuzzRuns checks Pack on long runs of one byte, where it must compress well.
func FuzzRuns(f *testing.F) {
	f.Add(byte('z'), uint16(20))
	f.Add(byte(0), uint16(131))
	f.Add(byte(7), uint16(260))
	f.Add(byte(255), uint16(261))
	f.Add(byte(1), uint16(3))
	f.Fuzz(func(t *testing.T, b byte, n uint16) {
		size := int(n) % 3000
		src := bytes.Repeat([]byte{b}, size)
		packed := checkPack(t, src)
		if limit := 2*ceilDiv128(size) + 2; len(packed) > limit {
			t.Fatalf("run of %d bytes packed to %d bytes, limit %d", size, len(packed), limit)
		}
	})
}

// FuzzPackMixed checks Pack on inputs made of runs and literal bytes.
func FuzzPackMixed(f *testing.F) {
	f.Add([]byte("abccccdddd"))
	f.Add(bytes.Repeat([]byte{1, 1, 1, 2}, 100))
	f.Add(bytes.Repeat([]byte{9}, 129))
	f.Fuzz(func(t *testing.T, data []byte) {
		// Expand each input byte into a run whose length depends on the byte.
		var src []byte
		for _, c := range data {
			src = append(src, bytes.Repeat([]byte{c}, int(c%7))...)
		}
		checkPack(t, src)
	})
}

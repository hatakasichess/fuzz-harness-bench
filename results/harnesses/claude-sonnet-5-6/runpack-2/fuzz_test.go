package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

// decode is a small model of the documented packed format.
func decode(p []byte) (out []byte, ok bool) {
	for len(p) > 0 {
		h := int(p[0])
		p = p[1:]
		if h >= 128 {
			if len(p) == 0 {
				return nil, false
			}
			out = append(out, bytes.Repeat(p[:1], h-125)...)
			p = p[1:]
		} else {
			if len(p) <= h {
				return nil, false
			}
			out = append(out, p[:h+1]...)
			p = p[h+1:]
		}
	}
	return out, true
}

// room returns a copy of data with spare capacity that holds the byte fill.
func room(data []byte, fill byte) []byte {
	b := make([]byte, len(data)+300)
	copy(b, data)
	for i := len(data); i < len(b); i++ {
		b[i] = fill
	}
	return b[:len(data)]
}

func scribble(b []byte) {
	b = b[:cap(b)]
	for i := range b {
		b[i] ^= 0xa5
	}
}

func checkUnpack(t *testing.T, data []byte) {
	want, ok := decode(data)
	var last byte
	if len(data) > 0 {
		last = data[len(data)-1]
	}
	exact := make([]byte, len(data))
	copy(exact, data)
	for _, src := range [][]byte{exact, room(data, last), room(data, 0)} {
		before := bytes.Clone(src[:cap(src)])
		got, err := runpack.Unpack(src)
		if !bytes.Equal(src[:cap(src)], before) {
			t.Fatalf("Unpack changed its input %x", data)
		}
		if !ok {
			if !errors.Is(err, runpack.ErrTruncated) || len(got) != 0 {
				t.Fatalf("Unpack(%x) = %x, %v, want ErrTruncated", data, got, err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%x) = %x, %v, want %x", data, got, err, want)
		}
		// A later call must not change an earlier result.
		other, _ := runpack.Unpack([]byte{2, 'x', 'y', 'z', 0x85, 'q'})
		if !bytes.Equal(got, want) {
			t.Fatalf("result of Unpack(%x) changed by a later call", data)
		}
		scribble(other)
		scribble(got)
		if !bytes.Equal(src[:cap(src)], before) {
			t.Fatalf("Unpack result shares memory with input %x", data)
		}
		got, _ = runpack.Unpack(src)
		for i := range src {
			src[i] ^= 0xff
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("Unpack result shares memory with input %x", data)
		}
		copy(src, data)
	}
}

func checkPack(t *testing.T, data []byte) {
	var last byte
	if len(data) > 0 {
		last = data[len(data)-1]
	}
	exact := make([]byte, len(data))
	copy(exact, data)
	for _, src := range [][]byte{exact, room(data, last)} {
		before := bytes.Clone(src[:cap(src)])
		p := runpack.Pack(src)
		if !bytes.Equal(src[:cap(src)], before) {
			t.Fatalf("Pack changed its input %x", data)
		}
		if limit := len(data) + (len(data)+127)/128; len(p) > limit {
			t.Fatalf("Pack(%x) has %d bytes, limit %d", data, len(p), limit)
		}
		if m, ok := decode(p); !ok || !bytes.Equal(m, data) {
			t.Fatalf("Pack(%x) = %x does not decode to the input", data, p)
		}
		saved := bytes.Clone(p)
		got, err := runpack.Unpack(p)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("Unpack(Pack(%x)) = %x, %v", data, got, err)
		}
		other := runpack.Pack([]byte("some other input ----------------"))
		if !bytes.Equal(p, saved) {
			t.Fatalf("result of Pack(%x) changed by a later call", data)
		}
		scribble(other)
		for i := range src {
			src[i] ^= 0xff
		}
		if !bytes.Equal(p, saved) {
			t.Fatalf("Pack result shares memory with input %x", data)
		}
		copy(src, data)
		scribble(p)
		if !bytes.Equal(src[:cap(src)], before) {
			t.Fatalf("Pack result shares memory with input %x", data)
		}
	}
	checkUnpack(t, runpack.Pack(exact))
}

var edges = []int{1, 2, 3, 4, 5, 126, 127, 128, 129, 130, 131, 132, 133, 134,
	255, 256, 257, 258, 259, 260, 261, 262, 263, 384, 385, 390, 391, 392, 393, 512, 513, 520}

func length(k, l byte) int {
	if k&4 != 0 {
		return edges[int(l)%len(edges)]
	}
	return int(l)
}

// build turns a short description into data with runs and long stretches
// without runs. Each segment is described by three bytes.
func build(d []byte) []byte {
	var out []byte
	for len(d) >= 3 && len(out) < 3000 {
		k, l, v := d[0], d[1], d[2]
		d = d[3:]
		n := length(k, l)
		switch k & 3 {
		case 0: // one run
			out = append(out, bytes.Repeat([]byte{v}, n)...)
		case 1: // no two equal neighbours
			for i := range n {
				out = append(out, v+byte(i))
			}
		case 2: // short runs and single bytes in turn
			a, b := 1+int(k>>3)%4, 1+int(k>>5)%4
			for i := 0; i < n; i++ {
				out = append(out, bytes.Repeat([]byte{v}, a)...)
				out = append(out, bytes.Repeat([]byte{v + 1}, b)...)
				if len(out) >= 3000 {
					break
				}
			}
		case 3: // pairs
			for i := range n {
				out = append(out, v+byte(i/2))
			}
		}
	}
	return out
}

// buildPacked makes a sequence of blocks and then cuts bytes off its end.
func buildPacked(d []byte, cut uint8) []byte {
	var out []byte
	for len(d) >= 3 && len(out) < 3000 {
		k, l, v := d[0], d[1], d[2]
		d = d[3:]
		n := (length(k, l) - 1) & 127
		if k&1 == 0 {
			out = append(out, byte(n))
			for i := 0; i <= n; i++ {
				out = append(out, v+byte(i))
			}
		} else {
			out = append(out, 0x80|byte(l), v)
		}
	}
	return out[:len(out)-min(len(out), int(cut))]
}

func FuzzRaw(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("abc"))
	f.Add([]byte("\x02abc\x81d"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkUnpack(t, data)
		checkPack(t, data)
	})
}

func FuzzPack(f *testing.F) {
	f.Add([]byte{0, 4, 'a'})
	f.Add([]byte{1, 5, 'a', 0, 5, 'z', 1, 2, 'b'})
	f.Fuzz(func(t *testing.T, d []byte) {
		checkPack(t, build(d))
	})
}

func FuzzUnpack(f *testing.F) {
	f.Add([]byte{0, 4, 'a'}, uint8(0))
	f.Add([]byte{0, 3, 'a', 1, 5, 'z'}, uint8(0))
	f.Fuzz(func(t *testing.T, d []byte, cut uint8) {
		checkUnpack(t, buildPacked(d, cut))
	})
}

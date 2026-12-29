package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

const maxInput = 1 << 13

// guarded returns a copy of b with spare capacity behind it, filled with fill,
// and the whole backing array.
func guarded(b []byte, fill byte) (s, whole []byte) {
	whole = make([]byte, len(b)+300)
	for i := range whole {
		whole[i] = fill
	}
	copy(whole, b)
	return whole[:len(b)], whole
}

func flip(b []byte) {
	b = b[:cap(b)]
	for i := range b {
		b[i] ^= 0x5a
	}
}

// decode is a model of the documented format. ok is false for truncated data.
func decode(p []byte) (out []byte, ok bool) {
	for len(p) > 0 {
		h := int(p[0])
		p = p[1:]
		if h <= 127 {
			if len(p) < h+1 {
				return nil, false
			}
			out = append(out, p[:h+1]...)
			p = p[h+1:]
		} else {
			if len(p) == 0 {
				return nil, false
			}
			out = append(out, bytes.Repeat(p[:1], h-125)...)
			p = p[1:]
		}
	}
	return out, true
}

func checkUnpack(t *testing.T, data []byte) {
	want, ok := decode(data)
	for _, fill := range []byte{0x00, 0x81} {
		src, whole := guarded(data, fill)
		before := bytes.Clone(whole)
		got, err := runpack.Unpack(src)
		if !bytes.Equal(whole, before) {
			t.Fatalf("Unpack changed src %x", data)
		}
		if !ok {
			if !errors.Is(err, runpack.ErrTruncated) || len(got) != 0 {
				t.Fatalf("Unpack(%x) = %x, %v; want truncated", data, got, err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%x) = %x, %v; want %x", data, got, err, want)
		}
		// no memory shared with src, and none reused by later calls
		flip(src)
		if !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%x): result shares memory with src", data)
		}
		flip(src)
		flip(got)
		if !bytes.Equal(whole, before) {
			t.Fatalf("Unpack(%x): result shares memory with src", data)
		}
		flip(got)
		other := append([]byte{3, 9, 8, 7, 6}, data...)
		runpack.Unpack(other)
		runpack.Unpack([]byte{0xff, 0x11})
		if !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%x): result changed by a later call", data)
		}
	}
}

func checkPack(t *testing.T, data []byte) {
	for _, fill := range []byte{0x00, 0xff, lastByte(data)} {
		src, whole := guarded(data, fill)
		before := bytes.Clone(whole)
		p := runpack.Pack(src)
		if !bytes.Equal(whole, before) {
			t.Fatalf("Pack changed src %x", data)
		}
		if limit := len(data) + (len(data)+127)/128; len(p) > limit {
			t.Fatalf("Pack(%x) has %d bytes, limit %d", data, len(p), limit)
		}
		saved := bytes.Clone(p)
		if m, ok := decode(p); !ok || !bytes.Equal(m, data) {
			t.Fatalf("Pack(%x) = %x does not decode to the input", data, p)
		}
		got, err := runpack.Unpack(p)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("Unpack(Pack(%x)) = %x, %v", data, got, err)
		}
		flip(src)
		if !bytes.Equal(p, saved) {
			t.Fatalf("Pack(%x): result shares memory with src", data)
		}
		flip(src)
		flip(p)
		if !bytes.Equal(whole, before) {
			t.Fatalf("Pack(%x): result shares memory with src", data)
		}
		flip(p)
		runpack.Pack([]byte("qwertyuiopaaaaaaaaaasdfgh"))
		runpack.Pack(bytes.Repeat([]byte{7}, len(data)))
		if !bytes.Equal(p, saved) {
			t.Fatalf("Pack(%x): result changed by a later call", data)
		}
	}
}

func lastByte(b []byte) byte {
	if len(b) == 0 {
		return 1
	}
	return b[len(b)-1]
}

// plain builds input with long runs and long stretches without runs from
// triples (mode, length, value).
func plain(d []byte) []byte {
	var out []byte
	for ; len(d) >= 3 && len(out) < maxInput; d = d[3:] {
		mode, n, v := d[0], int(d[1]), d[2]
		switch mode % 8 {
		case 0: // short run
			n %= 6
		case 1: // any run
		case 2: // run near a multiple of the maximum
			n = 130*(1+int(mode>>3)%4) + n%9 - 4
		case 3: // any stretch
		case 4: // stretch near a multiple of 128
			n = 128*(1+int(mode>>3)%4) + n%9 - 4
		case 5: // pairs
		case 6: // short stretch
			n %= 6
		case 7: // very long run
			n *= 9
		}
		for i := range n {
			switch mode % 8 {
			case 3, 4, 6:
				out = append(out, v+byte(i))
			case 5:
				out = append(out, v+byte(i/2))
			default:
				out = append(out, v)
			}
		}
	}
	return out
}

// packed builds a sequence of blocks from pairs (header, value), then cuts
// some bytes off the end.
func packed(d []byte, cut int) []byte {
	var out []byte
	for ; len(d) >= 2 && len(out) < maxInput; d = d[2:] {
		h, v := d[0], d[1]
		out = append(out, h)
		if h < 128 {
			for i := range int(h) + 1 {
				out = append(out, v+byte(i))
			}
		} else {
			out = append(out, v)
		}
	}
	return out[:max(0, len(out)-cut)]
}

func FuzzRaw(f *testing.F) {
	// Seeds stay away from the edges: a failing seed would not count.
	for _, s := range []string{"abc", "\x02abc", "hello, world"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxInput {
			return
		}
		checkUnpack(t, data)
		checkPack(t, data)
	})
}

func FuzzPack(f *testing.F) {
	f.Add([]byte{1, 10, 'a'})
	f.Add([]byte{3, 20, 0, 1, 5, 'z'})
	f.Add([]byte{0, 3, 'a', 6, 2, 'c', 5, 8, 'd'})
	f.Fuzz(func(t *testing.T, d []byte) {
		if len(d) > 300 {
			return
		}
		checkPack(t, plain(d))
	})
}

func FuzzUnpack(f *testing.F) {
	f.Add([]byte{2, 'a', 130, 'b'}, uint16(0))
	f.Add([]byte{140, 'c', 5, 'd'}, uint16(0))
	f.Fuzz(func(t *testing.T, d []byte, cut uint16) {
		if len(d) > 300 {
			return
		}
		checkUnpack(t, packed(d, int(cut%140)))
		checkUnpack(t, packed(d, 0))
	})
}

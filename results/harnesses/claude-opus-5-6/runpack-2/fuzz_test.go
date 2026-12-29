// Package harness fuzzes bench/runpack against its documentation.
//
// The recipe targets read the fuzz input as a list of choices from which they
// build data with interesting lengths. When the input is used up, the choices
// go on with a sequence computed from the input alone, so that short inputs
// also give rich data and each input always gives the same data. An empty input
// holds no recipe and is skipped.
package harness

import (
	"bytes"
	"errors"
	"hash/fnv"
	"testing"

	"bench/runpack"
)

// ---- choices ----

type recipe struct {
	data  []byte
	state uint64
}

func newRecipe(data []byte) *recipe {
	h := fnv.New64a()
	h.Write(data)
	return &recipe{data, h.Sum64()}
}

func (r *recipe) byte() byte {
	if len(r.data) > 0 {
		b := r.data[0]
		r.data = r.data[1:]
		return b
	}
	// splitmix64
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return byte((z ^ z>>31) >> 24)
}

func (r *recipe) intn(n int) int {
	return (int(r.byte())<<8 | int(r.byte())) % n
}

func (r *recipe) value(prev byte) byte {
	switch r.intn(8) {
	case 0, 1:
		return prev
	case 2:
		return []byte{0, 1, 0x7f, 0x80, 0x81, 0xfe, 0xff, '\n'}[r.intn(8)]
	case 3:
		return prev + 1
	}
	return r.byte()
}

func (r *recipe) length() int {
	switch r.intn(8) {
	case 0, 1, 2:
		return r.intn(8)
	case 3:
		return r.intn(300)
	case 4, 5:
		return 124 + r.intn(12)
	case 6:
		return 128*(1+r.intn(5)) - 3 + r.intn(7)
	}
	if r.intn(100) == 0 {
		return 1<<(10+r.intn(7)) - 3 + r.intn(7)
	}
	return 130*(1+r.intn(5)) - 3 + r.intn(7)
}

// segment returns plain bytes of one kind.
func (r *recipe) segment(prev byte) []byte {
	kind, n, v := r.intn(8), r.length(), r.value(prev)
	out := make([]byte, 0, n)
	switch kind {
	case 0, 1, 2: // one run
		return bytes.Repeat([]byte{v}, n)
	case 3, 4: // no two neighbours are equal
		step := byte(1 + r.intn(255))
		for i := 0; i < n; i++ {
			out = append(out, v+byte(i)*step)
		}
	case 5: // two values in any order
		w := r.value(v)
		for len(out) < n {
			if r.byte()&1 == 0 {
				out = append(out, v)
			} else {
				out = append(out, w)
			}
		}
	case 6: // short groups in a fixed rhythm
		g := [3]int{1 + r.intn(4), 1 + r.intn(4), 1 + r.intn(4)}
		for i := 0; len(out) < n; i++ {
			for j := 0; j < g[i%3] && len(out) < n; j++ {
				out = append(out, v+byte(i))
			}
		}
	default: // any bytes
		for len(out) < n {
			out = append(out, r.byte())
		}
	}
	return out
}

// block returns one complete block.
func (r *recipe) block(prev byte) []byte {
	var h byte
	switch r.intn(4) {
	case 0:
		h = []byte{0, 1, 2, 126, 127, 128, 129, 130, 253, 254, 255}[r.intn(11)]
	case 1:
		h = byte(r.intn(6))
	default:
		h = r.byte()
	}
	if h >= 128 {
		return []byte{h, r.value(prev)}
	}
	out := []byte{h}
	for i := 0; i <= int(h); i++ {
		out = append(out, r.byte())
	}
	return out
}

// ---- checks ----

// expand is the model of the packed form: ok is false for truncated data.
func expand(packed []byte) (plain []byte, ok bool) {
	rd := bytes.NewBuffer(packed) // only read from
	var buf bytes.Buffer
	for rd.Len() > 0 {
		h, _ := rd.ReadByte()
		if h <= 127 {
			if rd.Len() < int(h)+1 {
				return nil, false
			}
			buf.Write(rd.Next(int(h) + 1))
			continue
		}
		b, err := rd.ReadByte()
		if err != nil {
			return nil, false
		}
		buf.Write(bytes.Repeat([]byte{b}, int(h)-125))
	}
	return buf.Bytes(), true
}

func short(b []byte) []byte {
	return b[:min(len(b), 60)]
}

const guard = 200

// onCopies calls fn with copies of src that differ in what lies behind the
// slice, and checks that src is not changed, that the result does not share
// memory with it, and that the result survives later calls.
func onCopies(t *testing.T, name string, src []byte, fn func([]byte) []byte) {
	t.Helper()
	var last byte
	if len(src) > 0 {
		last = src[len(src)-1]
	}
	var results, saved [3][]byte
	var bufs, before [3][]byte
	for mode := range results {
		buf := append(make([]byte, 0, len(src)+guard), src...)
		in := buf[:len(src):len(src)]
		if mode > 0 {
			fill := last
			if mode == 2 {
				fill ^= 0x55
			}
			buf = append(buf, bytes.Repeat([]byte{fill}, guard)...)
			in = buf[:len(src)]
		}
		bufs[mode], before[mode] = buf, bytes.Clone(buf)
		results[mode] = fn(in)
		saved[mode] = bytes.Clone(results[mode])
		if !bytes.Equal(buf, before[mode]) {
			t.Fatalf("%s changed its argument or the memory behind it (len %d, %x)", name, len(src), short(src))
		}
	}
	for mode, got := range results {
		if !bytes.Equal(got, saved[mode]) {
			t.Fatalf("%s: a later call changed an earlier result (len %d, %x)", name, len(src), short(src))
		}
		got = got[:cap(got)]
		for i := range got {
			got[i] ^= 0xff
		}
		if !bytes.Equal(bufs[mode], before[mode]) {
			t.Fatalf("%s: the result shares memory with the argument (len %d, %x)", name, len(src), short(src))
		}
	}
}

func checkUnpack(t *testing.T, packed []byte) {
	t.Helper()
	want, ok := expand(packed)
	onCopies(t, "Unpack", packed, func(in []byte) []byte {
		got, err := runpack.Unpack(in)
		if !ok {
			if !errors.Is(err, runpack.ErrTruncated) || len(got) != 0 {
				t.Fatalf("Unpack of truncated data (len %d, %x) = %d bytes, %v", len(packed), short(packed), len(got), err)
			}
			return got
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("Unpack(len %d, %x) = len %d, %x, %v, want len %d, %x",
				len(packed), short(packed), len(got), short(got), err, len(want), short(want))
		}
		return got
	})
}

func checkPack(t *testing.T, src []byte) {
	t.Helper()
	limit := len(src) + (len(src)+127)/128
	onCopies(t, "Pack", src, func(in []byte) []byte {
		packed := runpack.Pack(in)
		if len(packed) > limit {
			t.Fatalf("Pack(len %d, %x) has %d bytes, limit %d", len(src), short(src), len(packed), limit)
		}
		if plain, ok := expand(packed); !ok || !bytes.Equal(plain, src) {
			t.Fatalf("Pack(len %d, %x) = %x: not a packed form of the input", len(src), short(src), short(packed))
		}
		got, err := runpack.Unpack(packed)
		if err != nil || !bytes.Equal(got, src) {
			t.Fatalf("Unpack(Pack(len %d, %x)) = len %d, %x, %v", len(src), short(src), len(got), short(got), err)
		}
		// Many repeated bytes must get shorter.
		if len(src) >= 8 && bytes.Count(src, src[:1]) == len(src) && len(packed) >= len(src) {
			t.Fatalf("Pack does not shorten a run of %d bytes %#x", len(src), src[0])
		}
		return packed
	})
}

// ---- targets ----

func FuzzPack(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		r := newRecipe(data)
		var src []byte
		var prev byte
		for n := 1 + r.intn(7); n > 0; n-- {
			seg := r.segment(prev)
			checkPack(t, seg)
			src = append(src, seg...)
			checkPack(t, src)
			if len(src) > 0 {
				prev = src[len(src)-1]
			}
		}
	})
}

func FuzzUnpack(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		r := newRecipe(data)
		var packed []byte
		var prev byte
		for n := 1 + r.intn(7); n > 0; n-- {
			b := r.block(prev)
			prev = b[len(b)-1]
			checkUnpack(t, b)
			checkUnpack(t, b[:len(b)-1])
			checkUnpack(t, b[:r.intn(len(b))])
			start := len(packed)
			packed = append(packed, b...)
			checkUnpack(t, packed)
			checkUnpack(t, packed[:start+1])
			checkUnpack(t, packed[:len(packed)-1])
			checkUnpack(t, packed[:r.intn(len(packed))])
		}
		if r.intn(100) == 0 {
			checkUnpack(t, bytes.Repeat(packed, 1+70000/len(packed)))
		}
	})
}

func FuzzRaw(f *testing.F) {
	// Empty data is covered by the recipe targets.
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 || len(data) > 1<<16 {
			return
		}
		checkPack(t, data)
		checkUnpack(t, data)
	})
}

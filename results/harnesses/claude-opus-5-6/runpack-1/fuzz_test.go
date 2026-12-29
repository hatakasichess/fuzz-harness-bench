// Package harness fuzzes the documented behaviour of bench/runpack.
//
// Each target checks the fuzzer's bytes directly and then a few larger cases
// that are derived from them. The derivation is a pure function of the input,
// so a failing input fails every time.
package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

// ---- checks ----

// block is one block of the packed form, as the package documentation has it.
type block struct {
	run  bool
	data []byte // the bytes that the block stands for
}

// parse splits packed data into blocks. ok is false if the last one is cut.
func parse(p []byte) (blocks []block, ok bool) {
	for len(p) > 0 {
		h, rest := int(p[0]), p[1:]
		switch {
		case h <= 127 && len(rest) >= h+1:
			blocks = append(blocks, block{false, rest[:h+1]})
			p = rest[h+1:]
		case h >= 128 && len(rest) >= 1:
			blocks = append(blocks, block{true, bytes.Repeat(rest[:1], h-125)})
			p = rest[1:]
		default:
			return nil, false
		}
	}
	return blocks, true
}

func model(p []byte) ([]byte, bool) {
	blocks, ok := parse(p)
	var all []byte
	for _, b := range blocks {
		all = append(all, b.data...)
	}
	return all, ok
}

func short(b []byte) []byte { return b[:min(len(b), 300)] }

func flip(b []byte) {
	for i := range b {
		b[i] ^= 0xa5
	}
}

// guarded returns a copy of src inside a larger buffer. With spare, the copy
// has capacity left after its end.
func guarded(src []byte, spare bool) (buf, in []byte) {
	const pad = 150
	buf = bytes.Repeat([]byte{0x5a}, len(src)+2*pad)
	end := pad + len(src)
	copy(buf[pad:], src)
	if spare {
		return buf, buf[pad:end]
	}
	return buf, buf[pad:end:end]
}

// checkMemory checks that in was not changed and that got is independent.
func checkMemory(t *testing.T, name string, buf, before, got []byte) {
	t.Helper()
	if !bytes.Equal(buf, before) {
		t.Fatalf("%s changed its argument or the memory around it", name)
	}
	want := bytes.Clone(got)
	flip(buf)
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: the result changes with the argument", name)
	}
	flip(buf)
	flip(got[:cap(got)])
	if !bytes.Equal(buf, before) {
		t.Fatalf("%s: the argument changes with the result", name)
	}
	flip(got[:cap(got)])
}

var other = []byte("\x03wxyz\x85q\x01mn")

func checkUnpack(t *testing.T, src, want []byte, ok, spare bool) {
	t.Helper()
	buf, in := guarded(src, spare)
	before := bytes.Clone(buf)
	got, err := runpack.Unpack(in)
	if !ok {
		if !errors.Is(err, runpack.ErrTruncated) || len(got) != 0 {
			t.Fatalf("Unpack(%q) (%d bytes) = %d bytes, %v, want ErrTruncated", short(src), len(src), len(got), err)
		}
		if !bytes.Equal(buf, before) {
			t.Fatal("Unpack changed its argument")
		}
		return
	}
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Unpack(%q) (%d bytes) = %q (%d bytes), %v, want %q (%d bytes)",
			short(src), len(src), short(got), len(got), err, short(want), len(want))
	}
	checkMemory(t, "Unpack", buf, before, got)
	runpack.Unpack(other)
	if !bytes.Equal(got, want) {
		t.Fatal("a second Unpack changed the result of the first")
	}
}

func checkPack(t *testing.T, src []byte, spare bool) {
	t.Helper()
	buf, in := guarded(src, spare)
	before := bytes.Clone(buf)
	got := runpack.Pack(in)
	if plain, ok := model(got); !ok || !bytes.Equal(plain, src) {
		t.Fatalf("Pack(%q) (%d bytes) = %q (%d bytes), which stands for other data (complete: %v)",
			short(src), len(src), short(got), len(got), ok)
	}
	if limit := len(src) + (len(src)+127)/128; len(got) > limit {
		t.Fatalf("Pack(%q) (%d bytes) has %d bytes, limit %d", short(src), len(src), len(got), limit)
	}
	// Runs are what the package is for: one long run must get shorter.
	if len(src) >= 16 && len(got) >= len(src) && bytes.Count(src, src[:1]) == len(src) {
		t.Fatalf("Pack does not make a run of %d bytes shorter", len(src))
	}
	checkMemory(t, "Pack", buf, before, got)
	packed := bytes.Clone(got)
	runpack.Pack(other)
	if !bytes.Equal(got, packed) {
		t.Fatal("a second Pack changed the result of the first")
	}
	checkUnpack(t, packed, src, true, spare)
}

// ---- derived cases ----

// gen is a deterministic source of choices that depends only on the input.
type gen struct{ s uint64 }

func newGen(data []byte) *gen {
	h := uint64(14695981039346656037)
	for _, c := range data {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return &gen{h}
}

func (g *gen) n(n int) int {
	g.s += 0x9e3779b97f4a7c15
	z := g.s
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return int((z ^ z>>31) >> 1 % uint64(n))
}

func (g *gen) pick(v ...int) int { return v[g.n(len(v))] }

func (g *gen) value() byte {
	switch g.n(4) {
	case 0:
		return byte(g.pick(0, 1, 2, 3, 0x7e, 0x7f, 0x80, 0x81, 0xfe, 0xff))
	case 1:
		return byte('a' + g.n(2))
	}
	return byte(g.n(256))
}

func (g *gen) length() int {
	switch g.n(5) {
	case 0, 1:
		return 1 + g.n(6)
	case 2:
		return g.pick(128, 130, 256, 260, 384, 390) - 3 + g.n(7)
	case 3:
		return 1 + g.n(40)
	}
	return 1 + g.n(300)
}

// literal adds n bytes in which no two neighbours are equal.
func (g *gen) literal(out []byte, n int) []byte {
	for ; n > 0; n-- {
		c := g.value()
		if len(out) > 0 && out[len(out)-1] == c {
			c ^= byte(1 + g.n(255))
		}
		out = append(out, c)
	}
	return out
}

func (g *gen) run(out []byte, n int) []byte {
	c := g.value()
	if len(out) > 0 && out[len(out)-1] == c && g.n(4) > 0 {
		c ^= byte(1 + g.n(255))
	}
	return append(out, bytes.Repeat([]byte{c}, n)...)
}

func (g *gen) plain() []byte {
	var out []byte
	switch g.n(8) {
	case 0: // one piece
		if g.n(2) == 0 {
			return g.run(nil, g.length())
		}
		return g.literal(nil, g.length())
	case 1: // the same shape many times
		a, b := g.n(4), 1+g.n(5)
		for k := g.n(60); k >= 0; k-- {
			out = g.run(g.literal(out, a), b)
		}
		return out
	case 2: // few different bytes
		k := 1 + g.n(3)
		for n := g.length(); n > 0; n-- {
			out = append(out, byte(g.n(k)))
		}
		return out
	}
	for k := g.n(6); k > 0; k-- {
		switch g.n(5) {
		case 0, 1:
			out = g.run(out, g.length())
		case 2, 3:
			out = g.literal(out, g.length())
		default:
			for j := g.n(70); j > 0; j-- {
				out = g.run(out, 2)
			}
		}
	}
	// Sometimes give the whole input a length near a power of two.
	if g.n(5) == 0 {
		n := 1<<(5+g.n(7)) - 1 + g.n(3)
		if len(out) > n {
			out = out[:n]
		} else if g.n(2) == 0 {
			out = g.literal(out, n-len(out))
		} else {
			out = g.run(out, n-len(out))
		}
	}
	if g.n(3000) == 0 {
		if g.n(2) == 0 {
			out = g.run(out, 65400+g.n(400))
		} else {
			out = g.literal(out, 65400+g.n(400))
		}
	}
	return out
}

func (g *gen) runBlock(p, plain []byte, h int) ([]byte, []byte) {
	c := g.value()
	return append(p, byte(h), c), append(plain, bytes.Repeat([]byte{c}, h-125)...)
}

func (g *gen) copyBlock(p, plain []byte, h int) ([]byte, []byte) {
	p = append(p, byte(h))
	few := g.n(3) == 0
	for i := 0; i <= h; i++ {
		c := g.value()
		if few {
			c = byte(g.n(2))
		}
		p, plain = append(p, c), append(plain, c)
	}
	return p, plain
}

func (g *gen) header() int {
	switch g.n(4) {
	case 0:
		return g.pick(0, 1, 2, 126, 127, 128, 129, 130, 253, 254, 255)
	case 1:
		return g.n(8)
	case 2:
		return 128 + g.n(128)
	}
	return g.n(256)
}

func (g *gen) anyBlock(p, plain []byte, h int) ([]byte, []byte) {
	if h < 128 {
		return g.copyBlock(p, plain, h)
	}
	return g.runBlock(p, plain, h)
}

// packed returns complete blocks and the bytes that they stand for.
func (g *gen) packed() (p, plain []byte) {
	switch g.n(6) {
	case 0: // one block
		return g.anyBlock(nil, nil, g.header())
	case 1, 2: // the total size is close to the value of the first header
		h := g.header()
		p, plain = g.anyBlock(nil, nil, h)
		total := h + g.pick(2, 2, 2, 0, 1, 3, 4)
		if g.n(6) == 0 {
			total = h&0x7f + 2 + g.n(3)
		}
		for total-len(p) >= 2 {
			left := total - len(p)
			size := 2 + g.n(min(left, 129)-1)
			if left-size == 1 {
				if size == 2 { // three bytes left: one copy block
					size = 3
				} else {
					size--
				}
			}
			if size == 2 && g.n(4) > 0 {
				p, plain = g.runBlock(p, plain, 128+g.n(128))
			} else {
				p, plain = g.copyBlock(p, plain, size-2)
			}
		}
		return p, plain
	}
	k := g.n(7)
	if g.n(3000) == 0 {
		k = 500 + g.n(100)
	}
	for ; k > 0; k-- {
		p, plain = g.anyBlock(p, plain, g.header())
	}
	return p, plain
}

// ---- targets ----

// inert reports whether the input is empty or all zero. Such inputs (the zero
// value and the seed) are only a starting point for the fuzzer.
func inert(data []byte) bool {
	return len(bytes.Trim(data, "\x00")) == 0
}

func FuzzPack(f *testing.F) {
	f.Add(make([]byte, 24))
	f.Fuzz(func(t *testing.T, data []byte) {
		if inert(data) {
			return
		}
		checkPack(t, data, false)
		g := newGen(data)
		for range 5 {
			checkPack(t, g.plain(), g.n(2) == 0)
		}
	})
}

func FuzzUnpack(f *testing.F) {
	f.Add(make([]byte, 24))
	f.Fuzz(func(t *testing.T, data []byte) {
		if inert(data) {
			return
		}
		want, ok := model(data)
		checkUnpack(t, data, want, ok, false)
		g := newGen(data)
		for range 4 {
			p, plain := g.packed()
			checkUnpack(t, p, plain, true, g.n(2) == 0)
			// Prefixes: some end inside a block, some between two blocks.
			for j := range 6 {
				cut := len(p) - 1 - j
				if j >= 3 {
					cut = g.n(len(p) + 1)
				}
				if cut >= 0 {
					want, ok := model(p[:cut])
					checkUnpack(t, p[:cut], want, ok, g.n(2) == 0)
				}
			}
		}
	})
}

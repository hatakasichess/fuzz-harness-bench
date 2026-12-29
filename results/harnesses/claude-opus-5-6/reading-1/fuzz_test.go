// Package harness fuzzes bench/reading against a small model of the documented
// frame format.
package harness

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"math"
	"slices"
	"testing"

	"bench/reading"
)

// model says what the documentation promises for data. It relies on
// encoding/binary for the varints, as the documentation does.
func model(data []byte) (want reading.Frame, wantErr error) {
	fail := func(err error) (reading.Frame, error) { return reading.Frame{}, err }
	if len(data) == 0 {
		return fail(reading.ErrShort)
	}
	rest := data[:len(data)-1]
	total := 0
	for _, b := range rest {
		total += int(b)
	}
	if total%256 != int(data[len(data)-1]) {
		return fail(reading.ErrChecksum)
	}

	// skip drops n bytes, where n is the result of a function of
	// encoding/binary.
	skip := func(n int) error {
		switch {
		case n == 0:
			return reading.ErrShort
		case n < 0:
			return reading.ErrRange
		}
		rest = rest[n:]
		return nil
	}

	if len(rest) > 0 && rest[0] != 1 {
		return fail(reading.ErrVersion)
	}
	if len(rest) > 1 && rest[1] > 3 {
		return fail(reading.ErrFlags)
	}
	if len(rest) < 2 {
		return fail(reading.ErrShort)
	}
	hasTime, differences := rest[1]%2 == 1, rest[1] >= 2
	rest = rest[2:]

	meter, n := binary.Uvarint(rest)
	if err := skip(n); err != nil {
		return fail(err)
	}
	if meter > math.MaxUint32 {
		return fail(reading.ErrRange)
	}
	want.Meter = uint32(meter)

	if hasTime {
		if len(rest) < 4 {
			return fail(reading.ErrShort)
		}
		want.HasTime = true
		want.Time = binary.BigEndian.Uint32(rest)
		rest = rest[4:]
	}

	count, n := binary.Uvarint(rest)
	if err := skip(n); err != nil {
		return fail(err)
	}
	if count > 1024 {
		return fail(reading.ErrRange)
	}
	for ; count > 0; count-- {
		v, n := binary.Varint(rest)
		if err := skip(n); err != nil {
			return fail(err)
		}
		want.Values = append(want.Values, v)
	}
	if len(rest) > 0 {
		return fail(reading.ErrTrailing)
	}
	if differences {
		for i := 1; i < len(want.Values); i++ {
			want.Values[i] += want.Values[i-1]
		}
	}
	return want, nil
}

func same(a, b reading.Frame) bool {
	return a.Meter == b.Meter && a.HasTime == b.HasTime && a.Time == b.Time &&
		slices.Equal(a.Values, b.Values)
}

// checker compares Decode with the model. It also keeps the last good frame, to
// see that a later call does not change it.
type checker struct {
	t         *testing.T
	got, want reading.Frame
}

func (c *checker) check(data []byte) {
	c.t.Helper()
	// Spare capacity behind the input shows reads and writes past its end.
	buf := append(slices.Clone(data), 1, 0x80, 0xff, 2, 0, 0x81, 1, 3)
	before := slices.Clone(buf)
	in := buf[:len(data)]

	want, wantErr := model(data)
	got, err := reading.Decode(in)

	if !bytes.Equal(buf, before) {
		c.t.Fatalf("Decode changed its input % x", clip(data))
	}
	if wantErr == nil && err != nil || !errors.Is(err, wantErr) {
		c.t.Fatalf("Decode(% x): error %v, want %v", clip(data), err, wantErr)
	}
	if !same(got, want) || err != nil && got.Values != nil {
		c.t.Fatalf("Decode(% x) = %+v, want %+v", clip(data), got, want)
	}
	if !same(c.got, c.want) {
		c.t.Fatalf("Decode(% x) changed the frame of an earlier call", clip(data))
	}
	if err == nil {
		c.got, c.want = got, want
	}
}

func clip(b []byte) []byte { return b[:min(len(b), 200)] }

func seal(body []byte) []byte {
	var sum byte
	for _, b := range body {
		sum += b
	}
	return append(slices.Clone(body), sum)
}

// FuzzBytes uses the fuzzer's bytes directly: as a whole frame, as a frame
// without checksum, and as the part after the flags.
func FuzzBytes(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return // the zero value does not count
		}
		data = data[:min(len(data), 12000)]
		c := &checker{t: t}
		c.check(data)
		c.check(seal(data))
		for flags := byte(0); flags < 4; flags++ {
			c.check(seal(append([]byte{1, flags}, data...)))
			c.check(seal(append([]byte{1, flags, 5}, data...)))
		}
		for n := 0; n < min(len(data), 24); n++ {
			c.check(data[:n])
			c.check(seal(data[:n]))
		}
	})
}

// FuzzFrames builds frames that are valid or almost valid. All choices are a
// function of the fuzzer's input only.
func FuzzFrames(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return // the zero value does not count
		}
		h := fnv.New64a()
		h.Write(data)
		g := &gen{state: h.Sum64()}
		c := &checker{t: t}
		for range 48 {
			g.frame(c)
		}
	})
}

// gen makes choices from a state (splitmix64).
type gen struct{ state uint64 }

func (g *gen) next() uint64 {
	g.state += 0x9e3779b97f4a7c15
	z := g.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (g *gen) n(n int) int          { return int(g.next() % uint64(n)) }
func (g *gen) oneIn(n int) bool     { return g.n(n) == 0 }
func (g *gen) bits(max int) uint64  { return g.next() >> (64 - 1 - g.n(max)) }
func (g *gen) near(x uint64) uint64 { return x + uint64(g.n(7)) - 3 }

// uvarint appends x, sometimes longer than necessary, and once in bad times
// something that is too long.
func (g *gen) uvarint(b []byte, x uint64, bad int) []byte {
	if g.oneIn(bad) {
		for range 9 {
			b = append(b, byte(g.next())|0x80)
		}
		switch g.n(4) {
		case 0:
			return append(b, 2)
		case 1:
			return append(b, byte(2+g.n(126)))
		case 2:
			return append(b, byte(g.next())|0x80, byte(g.n(3)))
		default:
			return append(b, 0x80|byte(g.n(2)), byte(g.next()), byte(g.next()))
		}
	}
	start := len(b)
	b = binary.AppendUvarint(b, x)
	if size := len(b) - start; size < 10 && g.oneIn(8) {
		for pad := 1 + g.n(10-size); pad > 0; pad-- {
			b[len(b)-1] |= 0x80
			b = append(b, 0)
		}
	}
	return b
}

func (g *gen) meter() uint64 {
	switch g.n(12) {
	case 0:
		return math.MaxUint32
	case 1:
		return math.MaxUint32 - uint64(g.n(4))
	case 2:
		return g.near(1 << (7 * (1 + g.n(4))))
	case 3:
		if g.oneIn(2) {
			return 1<<32 + uint64(g.n(3))
		}
		return 1<<(32+g.n(32)) + g.bits(32)
	default:
		return g.bits(32)
	}
}

func (g *gen) count() uint64 {
	switch g.n(40) {
	case 0:
		return 1024
	case 1:
		return 1020 + uint64(g.n(5))
	case 2:
		return 1025 + uint64(g.n(3))
	case 3:
		return 1025 + g.bits(12)
	case 4:
		return 1<<(11+g.n(53)) + uint64(g.n(4))
	case 5:
		return math.MaxUint64 - uint64(g.n(3))
	case 6:
		return g.near(128)
	case 7:
		return g.near(256)
	case 8:
		return uint64(g.n(1025))
	case 9, 10, 11:
		return uint64(g.n(70))
	default:
		return uint64(g.n(8))
	}
}

func (g *gen) value() uint64 {
	switch g.n(10) {
	case 0:
		return math.MaxUint64 - uint64(g.n(3)) // near the smallest and largest int64
	case 1:
		return uint64(g.n(4))
	case 2:
		return g.near(1 << (7 * (1 + g.n(9))))
	case 3:
		return g.near(1 << (3 + g.n(61)))
	case 4:
		return g.next()
	default:
		return g.bits(64)
	}
}

// frame checks one generated frame.
func (g *gen) frame(c *checker) {
	version, flags := byte(1), byte(g.n(4))
	if g.oneIn(30) {
		version = byte(g.next())
		if g.oneIn(2) {
			version = byte(g.n(4))
		}
	}
	if g.oneIn(30) {
		flags |= 1 << (2 + g.n(6))
		if g.oneIn(3) {
			flags = byte(g.next())
		}
	}
	body := g.uvarint([]byte{version, flags}, g.meter(), 50)
	if flags&1 != 0 {
		tm := uint32(g.next())
		if g.oneIn(4) {
			tm = uint32(g.bits(32))
		}
		body = binary.BigEndian.AppendUint32(body, tm)
	}

	count := g.count()
	if count > 1<<20 {
		// A version without a limit should fail here and not run out of memory.
		c.check(seal(binary.AppendUvarint(slices.Clone(body), 1025+count%8)))
	}
	body = g.uvarint(body, count, 50)

	values := int(min(count, 1030))
	if count > 1024 && g.oneIn(2) {
		values = g.n(4)
	}
	if g.oneIn(25) {
		values = max(0, values-1)
	}
	small := g.oneIn(3)
	bad := 30 + 5*values
	for range values {
		x := g.value()
		if small {
			x %= 300
		}
		body = g.uvarint(body, x, bad)
	}

	if g.oneIn(15) {
		for range 1 + g.n(4) {
			body = append(body, byte(g.next())*byte(g.n(2)))
		}
	}
	if g.oneIn(6) {
		cut := g.n(len(body) + 1)
		switch g.n(3) {
		case 0:
			cut = min(cut, g.n(9))
		case 1:
			cut = max(cut, len(body)-1-g.n(4))
		}
		body = body[:max(cut, 0)]
	}

	data := seal(body)
	last := len(data) - 1
	if g.oneIn(12) {
		switch g.n(6) {
		case 0:
			data[last]++
		case 1:
			data[last]--
		case 2:
			data[last] ^= 1 << g.n(8)
		case 3:
			data[last] = byte(g.next())
		case 4:
			data[last] = 0
		case 5:
			data = data[:last]
		}
	}
	c.check(data)
}

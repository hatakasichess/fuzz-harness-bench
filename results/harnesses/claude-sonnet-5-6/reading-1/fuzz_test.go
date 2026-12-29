package harness

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"

	"bench/reading"
)

// model says what the documentation demands for data.
func model(data []byte) (reading.Frame, error) {
	var zero, f reading.Frame
	if len(data) == 0 {
		return zero, reading.ErrShort
	}
	body := data[:len(data)-1]
	sum := 0
	for _, c := range body {
		sum += int(c)
	}
	if byte(sum%256) != data[len(data)-1] {
		return zero, reading.ErrChecksum
	}
	if len(body) < 1 {
		return zero, reading.ErrShort
	}
	if body[0] != 1 {
		return zero, reading.ErrVersion
	}
	if len(body) < 2 {
		return zero, reading.ErrShort
	}
	flags := body[1]
	if flags > 3 {
		return zero, reading.ErrFlags
	}
	rest := body[2:]
	var fail error
	number := func() uint64 {
		v, n := binary.Uvarint(rest)
		if n == 0 {
			fail = reading.ErrShort
			return 0
		}
		if n < 0 {
			fail = reading.ErrRange
			return 0
		}
		rest = rest[n:]
		return v
	}
	meter := number()
	if fail != nil {
		return zero, fail
	}
	if meter > math.MaxUint32 {
		return zero, reading.ErrRange
	}
	f.Meter = uint32(meter)
	if flags&1 != 0 {
		if len(rest) < 4 {
			return zero, reading.ErrShort
		}
		f.HasTime = true
		f.Time = binary.BigEndian.Uint32(rest)
		rest = rest[4:]
	}
	count := number()
	if fail != nil {
		return zero, fail
	}
	if count > 1024 {
		return zero, reading.ErrRange
	}
	for i := uint64(0); i < count; i++ {
		u := number()
		if fail != nil {
			return zero, fail
		}
		v := int64(u / 2)
		if u%2 == 1 {
			v = -v - 1
		}
		if flags&2 != 0 && i > 0 {
			v += f.Values[i-1]
		}
		f.Values = append(f.Values, v)
	}
	if len(rest) != 0 {
		return zero, reading.ErrTrailing
	}
	return f, nil
}

func same(a, b reading.Frame) bool {
	return a.Meter == b.Meter && a.HasTime == b.HasTime && a.Time == b.Time && slices.Equal(a.Values, b.Values)
}

func check(t *testing.T, data []byte) {
	// Spare capacity with a marker, to notice writes past the end.
	buf := make([]byte, len(data)+16)
	for i := range buf {
		buf[i] = 0xa5
	}
	copy(buf, data)
	orig := bytes.Clone(buf)
	in := buf[:len(data)]

	want, wantErr := model(data)
	got, err := reading.Decode(in)
	if !bytes.Equal(buf, orig) {
		t.Fatalf("input changed: %x", data)
	}
	if wantErr == nil {
		if err != nil {
			t.Fatalf("%x: unexpected error %v", data, err)
		}
	} else if !errors.Is(err, wantErr) {
		t.Fatalf("%x: error %v, want %v", data, err, wantErr)
	}
	if err != nil && got.Values != nil {
		t.Fatalf("%x: frame not zero on error: %+v", data, got)
	}
	if !same(got, want) {
		t.Fatalf("%x: got %+v, want %+v", data, got, want)
	}
	if err == nil {
		// The result must not be affected by later calls or by the caller
		// reusing the input buffer.
		for i := range buf {
			buf[i] = 0x11
		}
		_, _ = reading.Decode([]byte{1, 0, 9, 3, 10, 12, 14, 49})
		if !same(got, want) {
			t.Fatalf("%x: result changed later: %+v, want %+v", data, got, want)
		}
	}
}

func sealed(body []byte) []byte {
	var sum byte
	for _, c := range body {
		sum += c
	}
	return append(bytes.Clone(body), sum)
}

func FuzzBody(f *testing.F) {
	ff := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	cat := func(parts ...[]byte) []byte { return slices.Concat(parts...) }
	for _, s := range [][]byte{
		{1, 0, 7, 0},
		{1, 0, 7, 3, 2, 4, 1},
		{1, 1, 7, 0, 1, 2, 3, 1, 20},
		{1, 3, 7, 0x80, 1, 2, 3, 3, 200, 1, 3, 4},
		{1, 2, 0xac, 2, 4, 200, 1, 2, 4, 1},
		{1, 0, 0xff, 0xff, 0xff, 0xff, 0x0f, 0},
		{1, 0, 0x80, 0x80, 0x80, 0x80, 0x10, 0},
		{1, 0, 7, 0x81, 0x08},
		cat([]byte{1, 0, 7, 1}, ff, []byte{1}),
		cat([]byte{1, 2, 7, 2}, ff, []byte{1, 3}),
		cat([]byte{1, 0, 7, 1}, ff, []byte{2}),
		cat([]byte{1, 0}, ff, []byte{0x80, 0, 0}),
		{1, 0, 0x87, 0x80, 0, 0x81, 0x80, 0, 0x82, 0},
		{2, 0, 7, 0},
		{1, 4, 7, 0},
		{1, 1, 7, 1, 2, 3},
		{1, 0, 7, 1, 2, 2},
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		check(t, sealed(body))
		check(t, body)
	})
}

// uv writes x with pad unnecessary bytes.
func uv(b []byte, x uint64, pad int) []byte {
	b = binary.AppendUvarint(b, x)
	if pad > 0 {
		b[len(b)-1] |= 0x80
		for ; pad > 1; pad-- {
			b = append(b, 0x80)
		}
		b = append(b, 0)
	}
	return b
}

func pick(sel uint16, x uint64, edges []uint64) uint64 {
	if int(sel) < len(edges) {
		return edges[sel]
	}
	return x
}

func FuzzBuild(f *testing.F) {
	// flags, meter selector, meter, time, count, value bytes, padding, tail, cut, damage
	add := func(flags byte, ms uint16, meter uint64, tm uint32, count uint16, vals []byte, pad uint16, tail []byte, cut uint16, dmg byte) {
		f.Add(flags, ms, meter, tm, count, vals, pad, tail, cut, dmg)
	}
	add(0, 99, 7, 0, 3, []byte{2, 4, 1}, 0, []byte{}, 0, 0)
	add(1, 99, 300, 0x01020304, 2, []byte{20, 1}, 0, []byte{}, 0, 0)
	add(2, 99, 1, 0, 8, []byte{0xf0, 0xf1, 0xf2, 3}, 0, []byte{}, 0, 0)
	add(3, 1, 0, math.MaxUint32, 5, []byte{0xf1, 0xf1, 0xf0}, 0, []byte{}, 0, 0)
	add(0, 2, 0, 0, 0x8002, []byte{2}, 0, []byte{}, 0, 0)
	add(2, 99, 5, 0, 0x8003, []byte{2, 3, 4}, 0, []byte{}, 0, 0)
	add(1, 99, 5, 9, 0x8001, []byte{0xf0}, 0, []byte{}, 0, 0)
	add(0, 99, 5, 0, 200, []byte{100}, 0, []byte{}, 0, 0)
	add(0, 99, 5, 0, 2, []byte{100}, 0x0249, []byte{}, 0, 0)
	add(0, 99, 5, 0, 2, []byte{100}, 0, []byte{0}, 0, 0)
	add(1, 99, 5, 6, 2, []byte{100}, 0, []byte{}, 3, 0)
	add(0, 99, 5, 0, 1, []byte{100}, 0, []byte{}, 0, 1)

	f.Fuzz(func(t *testing.T, flags byte, ms uint16, meter uint64, tm uint32, count uint16, vals []byte, pad uint16, tail []byte, cut uint16, dmg byte) {
		meter = pick(ms, meter, []uint64{0, math.MaxUint32, math.MaxUint32 + 1, math.MaxUint32 - 1, 1 << 31, math.MaxUint64, 127, 128})
		n := int(count % 300)
		if count >= 0x8000 {
			n = 1022 + int(count%6) // around MaxValues
		}
		pm, pc, pv := int(pad&15)%11, int(pad>>4&15)%11, int(pad>>8&15)%11

		b := []byte{1, flags}
		b = uv(b, meter, pm)
		if flags&1 != 0 {
			b = binary.BigEndian.AppendUint32(b, tm)
		}
		b = uv(b, uint64(n), pc)
		pos := 0
		next := func() byte {
			if len(vals) == 0 {
				return 0
			}
			c := vals[pos%len(vals)]
			pos++
			return c
		}
		for i := 0; i < n; i++ {
			var v int64
			switch c := next(); {
			case c == 0xf0:
				v = math.MaxInt64
			case c == 0xf1:
				v = math.MinInt64
			case c == 0xf2:
				var x [8]byte
				for j := range x {
					x[j] = next()
				}
				v = int64(binary.LittleEndian.Uint64(x[:]))
			default:
				v = int64(int8(c))
			}
			u := uint64(v) << 1
			if v < 0 {
				u = ^u
			}
			p := 0
			if i == int(pad>>12) {
				p = pv
			}
			b = uv(b, u, p)
		}
		b = append(b, tail...)
		if cut > 0 {
			b = b[:len(b)-int(cut)%(len(b)+1)]
		}
		data := sealed(b)
		data[len(data)-1] += dmg
		check(t, data)
	})
}

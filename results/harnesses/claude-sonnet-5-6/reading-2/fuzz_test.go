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

// expect is a model of the documented behaviour, built on encoding/binary.
func expect(data []byte) (reading.Frame, error) {
	var zero, f reading.Frame
	if len(data) == 0 {
		return zero, reading.ErrShort
	}
	body := data[:len(data)-1]
	if sum(body) != data[len(data)-1] {
		return zero, reading.ErrChecksum
	}
	r := bytes.NewBuffer(body)
	var problem error
	number := func() uint64 {
		if problem != nil {
			return 0
		}
		x, n := binary.Uvarint(r.Bytes())
		if n == 0 {
			problem = reading.ErrShort
		} else if n < 0 {
			problem = reading.ErrRange
		} else {
			r.Next(n)
		}
		return x
	}
	if r.Len() < 1 {
		return zero, reading.ErrShort
	}
	if r.Next(1)[0] != 1 {
		return zero, reading.ErrVersion
	}
	if r.Len() < 1 {
		return zero, reading.ErrShort
	}
	flags := r.Next(1)[0]
	if flags > 3 {
		return zero, reading.ErrFlags
	}
	meter := number()
	if problem != nil {
		return zero, problem
	}
	if meter > math.MaxUint32 {
		return zero, reading.ErrRange
	}
	f.Meter = uint32(meter)
	if flags&1 != 0 {
		if r.Len() < 4 {
			return zero, reading.ErrShort
		}
		f.HasTime = true
		f.Time = binary.BigEndian.Uint32(r.Next(4))
	}
	count := number()
	if problem != nil {
		return zero, problem
	}
	if count > 1024 {
		return zero, reading.ErrRange
	}
	for i := 0; i < int(count); i++ {
		u := number()
		if problem != nil {
			return zero, problem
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
	if r.Len() != 0 {
		return zero, reading.ErrTrailing
	}
	return f, nil
}

func sum(b []byte) (s byte) {
	for _, c := range b {
		s += c
	}
	return s
}

func same(a, b reading.Frame) bool {
	return a.Meter == b.Meter && a.HasTime == b.HasTime && a.Time == b.Time && slices.Equal(a.Values, b.Values)
}

func check(t *testing.T, data []byte) {
	// Spare capacity with a pattern, to catch writes past the length.
	buf := make([]byte, len(data)+16)
	copy(buf, data)
	for i := len(data); i < len(buf); i++ {
		buf[i] = 0xa5
	}
	orig := slices.Clone(buf)
	got, err := reading.Decode(buf[:len(data)])
	if !bytes.Equal(buf, orig) {
		t.Fatalf("input changed: %x", data)
	}
	want, werr := expect(data)
	if !errors.Is(err, werr) || (werr == nil && err != nil) {
		t.Fatalf("%x: error %v, want %v", data, err, werr)
	}
	if !same(got, want) || (err != nil && got.Values != nil) {
		t.Fatalf("%x: got %+v, want %+v", data, got, want)
	}
	if err == nil {
		// The result must not change when another frame is decoded or the
		// input is reused.
		clear(buf)
		_, _ = reading.Decode([]byte{1, 0, 9, 3, 10, 12, 14, 49})
		if !same(got, want) {
			t.Fatalf("%x: result changed later: %+v, want %+v", data, got, want)
		}
	}
}

func seal(body []byte) []byte {
	return append(slices.Clip(body), sum(body))
}

func FuzzRaw(f *testing.F) {
	for _, s := range [][]byte{
		{},
		{1},
		{1, 0},
		{1, 0, 7, 0},
		{1, 0, 7, 3, 2, 4, 1},
		{1, 1, 7, 1, 2, 3, 4, 1, 20},
		{1, 3, 7, 1, 2, 3, 4, 3, 200, 1, 2, 3},
		{1, 2, 0xff, 0xff, 0xff, 0xff, 0x0f, 2, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01, 2},
		{1, 0, 0x80, 0x80, 0x80, 0x80, 0x10, 0},
		{1, 0, 7, 0x81, 0x08},
		{1, 0, 7, 1, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02},
		{1, 0, 7, 1, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
		{1, 0, 7, 1, 2, 2},
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		check(t, data)
		check(t, seal(data))
	})
}

// uv appends x, made longer than necessary by pad bytes.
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

func FuzzFrame(f *testing.F) {
	//     version, flags, meter, time, count, a, b, pad, where, countOff, cut, extra, sumOff
	f.Add(byte(1), byte(0), uint64(7), uint32(0), uint16(3), int64(1), int64(-1), byte(0), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(1), uint64(math.MaxUint32), uint32(0x01020304), uint16(1), int64(300), int64(0), byte(1), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(2), uint64(300), uint32(0), uint16(5), int64(math.MaxInt64), int64(1), byte(0), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(3), uint64(1<<32), uint32(math.MaxUint32), uint16(2), int64(math.MinInt64), int64(-5), byte(0), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(2), uint64(1), uint32(0), uint16(1024), int64(64), int64(-64), byte(0), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(0), uint64(1), uint32(0), uint16(1025), int64(0), int64(0), byte(0), byte(0), int8(0), uint16(0), []byte{}, byte(0))
	f.Add(byte(1), byte(1), uint64(128), uint32(5), uint16(128), int64(63), int64(8192), byte(9), byte(3), int8(1), uint16(3), []byte{0}, byte(1))
	f.Fuzz(func(t *testing.T, version, flags byte, meter uint64, tm uint32, count uint16, a, b int64,
		pad, where byte, countOff int8, cut uint16, extra []byte, sumOff byte) {
		n := int(count) % 1100
		p := int(pad) % 12
		// where picks which numbers are padded: 0 means all of them.
		padFor := func(part int) int {
			if where%4 == 0 || int(where%4) == part {
				return p
			}
			return 0
		}
		body := []byte{version, flags}
		body = uv(body, meter, padFor(1))
		if flags&1 != 0 {
			body = binary.BigEndian.AppendUint32(body, tm)
		}
		body = uv(body, uint64(max(0, n+int(countOff))), padFor(2))
		for i := 0; i < n; i++ {
			v := a
			switch {
			case i%3 == 1:
				v = b
			case i%3 == 2:
				v = a ^ b + int64(i)
			}
			u := uint64(v) << 1
			if v < 0 {
				u = ^u
			}
			q := 0
			if i == n-1 || i == int(where/4) {
				q = padFor(3)
			}
			body = uv(body, u, q)
		}
		body = append(body, extra...)
		if len(body) > 0 {
			body = body[:len(body)-int(cut)%len(body)]
		}
		data := seal(body)
		data[len(data)-1] += sumOff
		check(t, data)
	})
}

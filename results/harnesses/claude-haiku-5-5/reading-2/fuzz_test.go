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

// refDecode is a small, independent model of the documented frame format.
// It uses only encoding/binary for the varints.
func refDecode(data []byte) (reading.Frame, error) {
	if len(data) == 0 {
		return reading.Frame{}, reading.ErrShort
	}
	body, check := data[:len(data)-1], data[len(data)-1]
	var sum byte
	for _, c := range body {
		sum += c
	}
	if sum != check {
		return reading.Frame{}, reading.ErrChecksum
	}

	p := body
	// uvar reads an unsigned varint from the front of p.
	uvar := func() (uint64, error) {
		v, n := binary.Uvarint(p)
		if n == 0 {
			return 0, reading.ErrShort
		}
		if n < 0 {
			return 0, reading.ErrRange
		}
		p = p[n:]
		return v, nil
	}

	if len(p) == 0 {
		return reading.Frame{}, reading.ErrShort
	}
	if p[0] != 1 {
		return reading.Frame{}, reading.ErrVersion
	}
	p = p[1:]

	if len(p) == 0 {
		return reading.Frame{}, reading.ErrShort
	}
	flags := p[0]
	p = p[1:]
	if flags&^3 != 0 {
		return reading.Frame{}, reading.ErrFlags
	}

	meter, err := uvar()
	if err != nil {
		return reading.Frame{}, err
	}
	if meter > math.MaxUint32 {
		return reading.Frame{}, reading.ErrRange
	}
	var f reading.Frame
	f.Meter = uint32(meter)

	if flags&1 != 0 {
		if len(p) < 4 {
			return reading.Frame{}, reading.ErrShort
		}
		f.HasTime = true
		f.Time = binary.BigEndian.Uint32(p[:4])
		p = p[4:]
	}

	count, err := uvar()
	if err != nil {
		return reading.Frame{}, err
	}
	if count > reading.MaxValues {
		return reading.Frame{}, reading.ErrRange
	}

	var prev int64
	for i := uint64(0); i < count; i++ {
		v, n := binary.Varint(p)
		if n == 0 {
			return reading.Frame{}, reading.ErrShort
		}
		if n < 0 {
			return reading.Frame{}, reading.ErrRange
		}
		p = p[n:]
		if flags&2 != 0 && i > 0 {
			v = prev + v // wraps around, as documented
		}
		prev = v
		f.Values = append(f.Values, v)
	}

	if len(p) != 0 {
		return reading.Frame{}, reading.ErrTrailing
	}
	return f, nil
}

// encodeFrame builds a frame with a valid checksum. The count field is
// written as count, whatever len(values) is.
func encodeFrame(meter uint64, hasTime, diffs bool, t uint32, count uint64, values []int64) []byte {
	var flags byte
	if hasTime {
		flags |= 1
	}
	if diffs {
		flags |= 2
	}
	b := []byte{1, flags}
	b = binary.AppendUvarint(b, meter)
	if hasTime {
		b = binary.BigEndian.AppendUint32(b, t)
	}
	b = binary.AppendUvarint(b, count)
	var prev int64
	for i, v := range values {
		s := v
		if diffs && i > 0 {
			s = v - prev
		}
		prev = v
		b = binary.AppendVarint(b, s)
	}
	return withChecksum(b)
}

func withChecksum(b []byte) []byte {
	var sum byte
	for _, c := range b {
		sum += c
	}
	return append(b, sum)
}

func sameErr(got, want error) bool {
	if want == nil {
		return got == nil
	}
	return errors.Is(got, want)
}

func sameFrame(got, want reading.Frame) bool {
	return got.Meter == want.Meter && got.HasTime == want.HasTime &&
		got.Time == want.Time && slices.Equal(got.Values, want.Values)
}

// checkZeroOnError reports a problem if err is set but the frame is not zero.
func checkZeroOnError(f reading.Frame, err error) bool {
	if err == nil {
		return true
	}
	return f.Meter == 0 && !f.HasTime && f.Time == 0 && f.Values == nil
}

// checkDecode compares Decode with the model on data and checks the
// general rules: the input is not changed and a failed decode gives the zero
// frame.
func checkDecode(t *testing.T, data []byte) {
	t.Helper()
	orig := bytes.Clone(data)
	got, gotErr := reading.Decode(data)
	if !bytes.Equal(orig, data) {
		t.Fatalf("Decode changed its input: %x -> %x", orig, data)
	}
	if !checkZeroOnError(got, gotErr) {
		t.Fatalf("Decode(%x) returned error %v with non-zero frame %+v", data, gotErr, got)
	}
	want, wantErr := refDecode(data)
	if !sameErr(gotErr, wantErr) {
		t.Fatalf("Decode(%x) error = %v, want %v", data, gotErr, wantErr)
	}
	if !sameFrame(got, want) {
		t.Fatalf("Decode(%x) = %+v, want %+v", data, got, want)
	}
}

// FuzzDecodeRaw feeds arbitrary bytes, checksum included.
func FuzzDecodeRaw(f *testing.F) {
	seeds := [][]byte{
		encodeFrame(7, false, false, 0, 0, nil),
		encodeFrame(7, false, false, 0, 3, []int64{1, 2, -1}),
		encodeFrame(300, false, false, 0, 1, []int64{300}),
		encodeFrame(7, true, false, 66051, 1, []int64{10}),
		encodeFrame(7, false, true, 0, 4, []int64{100, 101, 103, 102}),
		encodeFrame(math.MaxUint32, true, true, math.MaxUint32, 2, []int64{math.MinInt64, math.MaxInt64}),
		encodeFrame(math.MaxUint32+1, false, false, 0, 0, nil),
		encodeFrame(1, false, false, 0, reading.MaxValues+1, nil),
		encodeFrame(1, false, false, 0, reading.MaxValues, make([]int64, reading.MaxValues)),
		{},
		{0},
		{1},
		{1, 0},
		// A 10-byte varint whose last byte is 2 (overflow).
		withChecksum([]byte{1, 0, 7, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02}),
		// A 10-byte varint with a continuation bit on the last byte.
		withChecksum([]byte{1, 0, 7, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkDecode(t, data)
	})
}

// FuzzDecodeFramed appends a correct checksum to arbitrary bytes, so the
// parsing is reached. It also checks that a wrong checksum is reported first.
func FuzzDecodeFramed(f *testing.F) {
	f.Add([]byte{1, 0, 7, 0})
	f.Add([]byte{1, 2, 7, 4, 200, 1, 2, 4})
	f.Add([]byte{1, 1, 7, 0, 1, 2, 3, 1})
	f.Add([]byte{1, 0, 0xac, 0x02, 1, 0xd8, 0x04})
	f.Add([]byte{1, 0, 7, 0x81, 0x08})
	f.Add([]byte{1, 0, 7, 1, 2, 2})
	f.Fuzz(func(t *testing.T, body []byte) {
		data := withChecksum(bytes.Clone(body))
		checkDecode(t, data)

		var sum byte
		for _, c := range body {
			sum += c
		}
		bad := append(bytes.Clone(body), sum+1)
		if _, err := reading.Decode(bad); !errors.Is(err, reading.ErrChecksum) {
			t.Fatalf("Decode(%x) with wrong checksum: error = %v, want ErrChecksum", bad, err)
		}
	})
}

// FuzzRoundTrip builds a valid frame from structured input and checks that
// Decode gives back what was encoded.
func FuzzRoundTrip(f *testing.F) {
	f.Add(uint64(7), false, false, uint32(0), []byte{})
	f.Add(uint64(math.MaxUint32), true, true, uint32(math.MaxUint32), []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	f.Add(uint64(math.MaxUint32+1), false, false, uint32(1), []byte{})
	f.Add(uint64(1<<63), true, false, uint32(2), []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f})
	f.Add(uint64(0), false, true, uint32(0), []byte{0, 0, 0, 0, 0, 0, 0, 0x80, 0, 0, 0, 0, 0, 0, 0, 0x80})
	f.Fuzz(func(t *testing.T, meter uint64, hasTime, diffs bool, tm uint32, raw []byte) {
		var values []int64
		for i := 0; i+8 <= len(raw); i += 8 {
			values = append(values, int64(binary.LittleEndian.Uint64(raw[i:i+8])))
		}
		data := encodeFrame(meter, hasTime, diffs, tm, uint64(len(values)), values)

		want := reading.Frame{Meter: uint32(meter), HasTime: hasTime, Values: values}
		if hasTime {
			want.Time = tm
		}
		var wantErr error
		if meter > math.MaxUint32 || len(values) > reading.MaxValues {
			wantErr = reading.ErrRange
		}
		got, err := reading.Decode(data)
		if !sameErr(err, wantErr) {
			t.Fatalf("round trip %x: error = %v, want %v", data, err, wantErr)
		}
		if !checkZeroOnError(got, err) {
			t.Fatalf("round trip %x: error with non-zero frame %+v", data, got)
		}
		if wantErr == nil && !sameFrame(got, want) {
			t.Fatalf("round trip %x: got %+v, want %+v", data, got, want)
		}
		checkDecode(t, data)
	})
}

// FuzzCount checks the count field against the values that follow it:
// too large is ErrRange, too few values is ErrShort, extra bytes are
// ErrTrailing.
func FuzzCount(f *testing.F) {
	f.Add(uint16(0), uint16(0), byte(0), byte(0))
	f.Add(uint16(1023), uint16(1023), byte(0), byte(3))
	f.Add(uint16(1024), uint16(1024), byte(2), byte(5))
	f.Add(uint16(1025), uint16(1025), byte(2), byte(5))
	f.Add(uint16(1024), uint16(1023), byte(0), byte(1))
	f.Add(uint16(1024), uint16(1025), byte(0), byte(1))
	f.Add(uint16(5), uint16(4), byte(3), byte(0x80))
	f.Fuzz(func(t *testing.T, count16, have uint16, flags, fill byte) {
		n := int(count16) % 2048
		k := int(have) % (n + 3)
		values := make([]int64, k)
		for i := range values {
			values[i] = int64(int8(fill)) * int64(i)
		}
		hasTime := flags&1 != 0
		diffs := flags&2 != 0
		data := encodeFrame(9, hasTime, diffs, 0x01020304, uint64(n), values)

		var wantErr error
		switch {
		case n > reading.MaxValues:
			wantErr = reading.ErrRange
		case k < n:
			wantErr = reading.ErrShort
		case k > n:
			wantErr = reading.ErrTrailing
		}
		got, err := reading.Decode(data)
		if !sameErr(err, wantErr) {
			t.Fatalf("count %d with %d values (flags %d): error = %v, want %v", n, k, flags, err, wantErr)
		}
		if !checkZeroOnError(got, err) {
			t.Fatalf("count %d: error with non-zero frame %+v", n, got)
		}
		if wantErr == nil {
			want := reading.Frame{Meter: 9, HasTime: hasTime, Values: values}
			if hasTime {
				want.Time = 0x01020304
			}
			if !sameFrame(got, want) {
				t.Fatalf("count %d: got %+v, want %+v", n, got, want)
			}
		}
		checkDecode(t, data)
	})
}

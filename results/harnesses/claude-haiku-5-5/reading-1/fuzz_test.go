package harness

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"bench/reading"
)

// sumOf is the checksum of b: the sum of all bytes, modulo 256.
func sumOf(b []byte) byte {
	var s byte
	for _, c := range b {
		s += c
	}
	return s
}

// mk builds a frame from its parts and appends the checksum.
func mk(parts ...byte) []byte {
	return append(parts, sumOf(parts))
}

// modelUvarint reads an unsigned varint at the start of b. It reports
// ErrShort if the varint is not complete and ErrRange if it overflows.
func modelUvarint(b []byte) (uint64, int, error) {
	v, n := binary.Uvarint(b)
	switch {
	case n == 0:
		return 0, 0, reading.ErrShort
	case n < 0:
		return 0, 0, reading.ErrRange
	}
	return v, n, nil
}

// modelVarint reads a signed varint at the start of b.
func modelVarint(b []byte) (int64, int, error) {
	v, n := binary.Varint(b)
	switch {
	case n == 0:
		return 0, 0, reading.ErrShort
	case n < 0:
		return 0, 0, reading.ErrRange
	}
	return v, n, nil
}

// model decodes a frame directly from the format described in the package
// documentation. It is a plain, separate implementation used as the oracle.
func model(data []byte) (reading.Frame, error) {
	fail := func(err error) (reading.Frame, error) { return reading.Frame{}, err }

	if len(data) == 0 {
		return fail(reading.ErrShort)
	}
	body := data[:len(data)-1]
	if sumOf(body) != data[len(data)-1] {
		return fail(reading.ErrChecksum)
	}

	pos := 0
	if pos == len(body) {
		return fail(reading.ErrShort)
	}
	if body[pos] != 1 {
		return fail(reading.ErrVersion)
	}
	pos++

	if pos == len(body) {
		return fail(reading.ErrShort)
	}
	flags := body[pos]
	pos++
	if flags&^3 != 0 {
		return fail(reading.ErrFlags)
	}

	meter, n, err := modelUvarint(body[pos:])
	if err != nil {
		return fail(err)
	}
	pos += n
	if meter > math.MaxUint32 {
		return fail(reading.ErrRange)
	}
	f := reading.Frame{Meter: uint32(meter)}

	if flags&1 != 0 {
		if len(body)-pos < 4 {
			return fail(reading.ErrShort)
		}
		f.HasTime = true
		f.Time = binary.BigEndian.Uint32(body[pos : pos+4])
		pos += 4
	}

	count, n, err := modelUvarint(body[pos:])
	if err != nil {
		return fail(err)
	}
	pos += n
	if count > reading.MaxValues {
		return fail(reading.ErrRange)
	}

	var prev int64
	for i := uint64(0); i < count; i++ {
		v, n, err := modelVarint(body[pos:])
		if err != nil {
			return fail(err)
		}
		pos += n
		if flags&2 != 0 && i > 0 {
			v = prev + v // wraps like any int64 addition
		}
		prev = v
		f.Values = append(f.Values, v)
	}

	if pos != len(body) {
		return fail(reading.ErrTrailing)
	}
	return f, nil
}

// checkDecode compares reading.Decode with model on data.
func checkDecode(t *testing.T, data []byte) {
	t.Helper()
	before := bytes.Clone(data)
	got, gotErr := reading.Decode(data)
	if !bytes.Equal(data, before) {
		t.Fatalf("Decode changed its input: before % x, after % x", before, data)
	}

	want, wantErr := model(data)
	if wantErr != nil {
		if !errors.Is(gotErr, wantErr) {
			t.Fatalf("input % x: error %v, want %v", data, gotErr, wantErr)
		}
		if got.Meter != 0 || got.HasTime || got.Time != 0 || got.Values != nil {
			t.Fatalf("input % x: frame on error is %+v, want the zero Frame", data, got)
		}
		return
	}

	if gotErr != nil {
		t.Fatalf("input % x: unexpected error %v", data, gotErr)
	}
	if got.Meter != want.Meter || got.HasTime != want.HasTime || got.Time != want.Time {
		t.Fatalf("input % x: got %+v, want %+v", data, got, want)
	}
	if len(got.Values) != len(want.Values) {
		t.Fatalf("input % x: got %d values %v, want %d values %v", data, len(got.Values), got.Values, len(want.Values), want.Values)
	}
	for i := range want.Values {
		if got.Values[i] != want.Values[i] {
			t.Fatalf("input % x: value %d is %d, want %d (all: %v)", data, i, got.Values[i], want.Values[i], want.Values)
		}
	}
}

// seeds are valid and invalid frames, from the unit tests and the
// documentation. The fuzzer starts from them.
func addSeeds(f *testing.F) {
	seeds := [][]byte{
		nil,
		{},
		{0},
		{1, 0, 7, 0, 99},
		mk(1, 0, 7, 0),
		mk(1, 0, 7, 3, 2, 4, 1),
		mk(1, 0, 0xac, 0x02, 1, 0xd8, 0x04),
		mk(1, 1, 7, 0, 1, 2, 3, 1, 20),
		mk(1, 2, 7, 4, 200, 1, 2, 4, 1),
		mk(2, 0, 7, 0),
		mk(1, 4, 7, 0),
		mk(1, 0),
		mk(1, 1, 7),
		mk(1, 0, 7, 2, 2),
		mk(1, 0, 7, 0x81, 0x08),
		mk(1, 0, 7, 1, 2, 2),
		// meter and count varints that are too long or overflow
		mk(append([]byte{1, 0}, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02)...),
		mk(append([]byte{1, 0}, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01)...),
		mk(append([]byte{1, 0}, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00, 0x00)...),
		mk(1, 0, 0x80, 0x80, 0x80, 0x80, 0x80, 0x10, 0),
		mk(1, 0, 0xff, 0xff, 0xff, 0xff, 0x0f, 0),
		mk(1, 0, 0xff, 0xff, 0xff, 0xff, 0x10, 0),
		mk(1, 0, 0x00, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01, 0),
		// differences that wrap around
		mk(1, 2, 7, 3, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01, 0x01, 0),
		mk(1, 2, 7, 2, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01, 0),
		// time that is cut short, and a time that is the last thing
		mk(1, 1, 7, 0, 1, 2),
		mk(1, 1, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01, 0xff, 0xff, 0xff, 0xff, 0),
		// meter at the limit 2^32-1 and just above it
		mk(1, 0, 0xff, 0xff, 0xff, 0xff, 0x0f, 0),
		mk(1, 0, 0x80, 0x80, 0x80, 0x80, 0x10, 0),
		// count at the limit
		mk(append([]byte{1, 0, 7, 0x80, 0x08}, bytes.Repeat([]byte{0}, 1024)...)...),
		mk(append([]byte{1, 0, 7, 0x80, 0x08}, bytes.Repeat([]byte{0}, 1023)...)...),
		mk(append([]byte{1, 0, 7, 0x80, 0x08}, bytes.Repeat([]byte{0}, 1025)...)...),
	}
	for _, s := range seeds {
		f.Add(s)
	}
}

// FuzzDecodeRaw feeds arbitrary bytes, with whatever checksum they have.
func FuzzDecodeRaw(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		checkDecode(t, data)
	})
}

// FuzzDecodeFixed sets the checksum of every input to the right value, so
// that the fuzzer reaches the parsing code behind the checksum.
func FuzzDecodeFixed(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 0 {
			data[len(data)-1] = sumOf(data[:len(data)-1])
		}
		checkDecode(t, data)
	})
}

// FuzzRoundTrip encodes a frame with the format from the documentation and
// checks that Decode gives back the same values.
func FuzzRoundTrip(f *testing.F) {
	f.Add(uint64(7), false, false, false, uint32(0), uint16(0), []byte{}, int64(0))
	f.Add(uint64(7), false, true, false, uint32(66051), uint16(1), []byte{1, 0, 0, 0, 0, 0, 0, 0}, int64(0))
	f.Add(uint64(math.MaxUint32), true, true, true, uint32(math.MaxUint32), uint16(1024), []byte{}, int64(1))
	f.Add(uint64(math.MaxUint32)+1, false, false, false, uint32(0), uint16(3), []byte{}, int64(0))
	f.Add(uint64(math.MaxUint64), false, false, true, uint32(0), uint16(2), []byte{}, int64(0))
	f.Add(uint64(0), true, false, true, uint32(1), uint16(1025), []byte{}, int64(0))
	f.Add(uint64(300), false, false, true, uint32(0), uint16(5),
		[]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f}, int64(math.MaxInt64))
	f.Add(uint64(9), true, false, false, uint32(0xdeadbeef), uint16(1024),
		[]byte{0, 0, 0, 0, 0, 0, 0, 0x80}, int64(math.MinInt64))
	f.Add(uint64(1), false, true, true, uint32(0), uint16(4),
		[]byte{1, 0, 0, 0, 0, 0, 0, 0x80, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f}, int64(-3))

	f.Fuzz(func(t *testing.T, meter uint64, pad, hasTime, diffs bool, tm uint32, count uint16, raw []byte, step int64) {
		n := int(count) % 1100

		// The chunks of raw are the base values, and step is added per index.
		var chunks []int64
		for len(raw) >= 8 {
			chunks = append(chunks, int64(binary.LittleEndian.Uint64(raw)))
			raw = raw[8:]
		}
		vals := make([]int64, n)
		for i := range vals {
			var base int64
			if len(chunks) > 0 {
				base = chunks[i%len(chunks)]
			}
			vals[i] = base + int64(i)*step
		}

		var flags byte
		if hasTime {
			flags |= 1
		}
		if diffs {
			flags |= 2
		}
		buf := []byte{1, flags}
		mb := binary.AppendUvarint(nil, meter)
		if pad && len(mb) < 10 {
			mb = append(mb[:len(mb)-1], mb[len(mb)-1]|0x80, 0)
		}
		buf = append(buf, mb...)
		if hasTime {
			buf = binary.BigEndian.AppendUint32(buf, tm)
		}
		buf = binary.AppendUvarint(buf, uint64(n))
		for i, v := range vals {
			s := v
			if diffs && i > 0 {
				s = v - vals[i-1]
			}
			buf = binary.AppendVarint(buf, s)
		}
		buf = append(buf, sumOf(buf))

		checkDecode(t, buf)

		got, err := reading.Decode(buf)
		switch {
		case meter > math.MaxUint32, n > reading.MaxValues:
			if !errors.Is(err, reading.ErrRange) {
				t.Fatalf("meter %d, count %d: error %v, want ErrRange", meter, n, err)
			}
			return
		case err != nil:
			t.Fatalf("meter %d, count %d: unexpected error %v", meter, n, err)
		}
		if got.Meter != uint32(meter) || got.HasTime != hasTime {
			t.Fatalf("got meter %d hasTime %v, want %d %v", got.Meter, got.HasTime, uint32(meter), hasTime)
		}
		if hasTime && got.Time != tm {
			t.Fatalf("got time %d, want %d", got.Time, tm)
		}
		if !hasTime && got.Time != 0 {
			t.Fatalf("got time %d without HasTime, want 0", got.Time)
		}
		if len(got.Values) != len(vals) {
			t.Fatalf("got %d values, want %d", len(got.Values), len(vals))
		}
		for i := range vals {
			if got.Values[i] != vals[i] {
				t.Fatalf("value %d is %d, want %d", i, got.Values[i], vals[i])
			}
		}
	})
}

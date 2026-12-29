// Four targets: frames built from known values, damaged frames, and two that
// compare with a second decoder that uses encoding/binary: one for any bytes, and
// one for numbers at the limit of a varint.
//
//fhb:expect score >= 95
package harness

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"bench/reading"
)

func seal(body []byte) []byte {
	var sum byte
	for _, c := range body {
		sum += c
	}
	return append(slices.Clip(body), sum)
}

func build(meter uint32, flags byte, clock uint32, values []int64) []byte {
	out := []byte{1, flags & 3}
	out = binary.AppendUvarint(out, uint64(meter))
	if flags&1 != 0 {
		out = binary.BigEndian.AppendUint32(out, clock)
	}
	out = binary.AppendUvarint(out, uint64(len(values)))
	for i, v := range values {
		if flags&2 != 0 && i > 0 {
			v -= values[i-1]
		}
		out = binary.AppendVarint(out, v)
	}
	return seal(out)
}

// spread makes values of all sizes, one for each byte.
func spread(raw []byte) []int64 {
	values := make([]int64, min(len(raw), reading.MaxValues))
	for i := range values {
		values[i] = int64(int8(raw[i])) << (7 * (i % 9))
	}
	return values
}

func FuzzBuilt(f *testing.F) {
	f.Add(uint32(7), byte(0), uint32(0), []byte{1, 2, 3}, false)
	f.Add(uint32(1<<31), byte(3), uint32(1700000000), []byte("a longer list of values, more than forty of them"), false)
	f.Fuzz(func(t *testing.T, meter uint32, flags byte, clock uint32, raw []byte, full bool) {
		if full { // repeat the bytes until the frame has as many values as possible
			raw = bytes.Repeat(append(raw, 1), reading.MaxValues)
		}
		values := spread(raw)
		got, err := reading.Decode(build(meter, flags, clock, values))
		if err != nil {
			t.Fatal(err)
		}
		if flags&1 == 0 {
			clock = 0
		}
		if got.Meter != meter || got.HasTime != (flags&1 != 0) || got.Time != clock || !slices.Equal(got.Values, values) {
			t.Fatalf("got %+v, want meter %d, time %d, values %d", got, meter, clock, values)
		}
	})
}

func FuzzDamaged(f *testing.F) {
	f.Add(uint32(7), []byte{1, 2, 3}, uint16(5))
	f.Fuzz(func(t *testing.T, meter uint32, raw []byte, bit uint16) {
		data := build(meter, 0, 0, spread(raw))
		n := int(bit) % (8 * len(data))
		data[n/8] ^= 1 << (n % 8)
		if _, err := reading.Decode(data); !errors.Is(err, reading.ErrChecksum) {
			t.Fatalf("bit %d changed: %v", n, err)
		}
	})
}

var errStop = errors.New("stop")

// second decodes the part before the checksum.
func second(body []byte) (fr reading.Frame, err error) {
	next := func(n int) []byte {
		if len(body) < n {
			err = reading.ErrShort
			panic(errStop)
		}
		part := body[:n]
		body = body[n:]
		return part
	}
	check := func(ok bool, problem error) {
		if !ok {
			err = problem
			panic(errStop)
		}
	}
	size := func(n int) int {
		check(n != 0, reading.ErrShort)
		check(n > 0, reading.ErrRange)
		return n
	}
	defer func() {
		if r := recover(); r != nil && r != errStop {
			panic(r)
		}
		if err != nil {
			fr = reading.Frame{}
		}
	}()

	check(next(1)[0] == 1, reading.ErrVersion)
	flags := next(1)[0]
	check(flags < 4, reading.ErrFlags)
	meter, n := binary.Uvarint(body)
	next(size(n))
	check(meter < 1<<32, reading.ErrRange)
	fr.Meter = uint32(meter)
	if fr.HasTime = flags&1 != 0; fr.HasTime {
		fr.Time = binary.BigEndian.Uint32(next(4))
	}
	count, n := binary.Uvarint(body)
	next(size(n))
	check(count <= reading.MaxValues, reading.ErrRange)
	for range count {
		v, n := binary.Varint(body)
		next(size(n))
		if flags&2 != 0 && len(fr.Values) > 0 {
			v += fr.Values[len(fr.Values)-1]
		}
		fr.Values = append(fr.Values, v)
	}
	check(len(body) == 0, reading.ErrTrailing)
	return fr, nil
}

// compare checks one frame, given without its checksum, against second.
func compare(t *testing.T, body []byte) {
	want, wantErr := second(body)
	data := seal(body)
	before := bytes.Clone(data)
	got, err := reading.Decode(data)
	if !bytes.Equal(data, before) {
		t.Fatalf("the input %x was changed to %x", before, data)
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("error %v, want %v", err, wantErr)
	}
	if got.Meter != want.Meter || got.HasTime != want.HasTime || got.Time != want.Time || !slices.Equal(got.Values, want.Values) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func FuzzBytes(f *testing.F) {
	for _, flags := range []byte{0, 1, 2, 3} {
		frame := build(1<<30, flags, 5, []int64{1, -300, 1 << 40})
		f.Add(frame[:len(frame)-1], false)
		f.Add(frame[:9], false)
	}
	f.Add([]byte{1, 0, 0xfe, 0x0f, 0}, true)
	f.Add([]byte{1, 0, 7, 1, 0xfe, 0xfe, 0xff, 1}, true)
	f.Fuzz(func(t *testing.T, body []byte, long bool) {
		if long { // 0xfe stands for four bytes of a long varint
			body = bytes.ReplaceAll(body, []byte{0xfe}, []byte{0xff, 0xff, 0xff, 0xff})
		}
		compare(t, body)
	})
}

func FuzzLongNumber(f *testing.F) {
	f.Add(uint8(4), byte(0xff), byte(15), false)
	f.Add(uint8(9), byte(0xff), byte(1), true)
	f.Fuzz(func(t *testing.T, size uint8, fill, last byte, value bool) {
		number := append(bytes.Repeat([]byte{fill | 0x80}, int(size%12)), last)
		if value { // the only value of the frame
			compare(t, append([]byte{1, 0, 7, 1}, number...))
		} else { // the number of the meter
			compare(t, append(append([]byte{1, 0}, number...), 0))
		}
	})
}

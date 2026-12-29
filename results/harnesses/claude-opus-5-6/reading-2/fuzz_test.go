// Package harness fuzzes bench/reading against a small model of its
// documentation.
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

// ---- The model, built on encoding/binary ----

// number cuts an unsigned varint off the front of b.
func number(b []byte) (uint64, []byte, error) {
	x, n := binary.Uvarint(b)
	switch {
	case n == 0:
		return 0, nil, reading.ErrShort
	case n < 0:
		return 0, nil, reading.ErrRange
	}
	return x, b[n:], nil
}

// model says what Decode has to return.
func model(data []byte) (want reading.Frame, err error) {
	var zero reading.Frame
	if len(data) == 0 {
		return zero, reading.ErrShort
	}
	rest, check := data[:len(data)-1], data[len(data)-1]
	if checksum(rest) != check {
		return zero, reading.ErrChecksum
	}
	if len(rest) > 0 && rest[0] != 1 {
		return zero, reading.ErrVersion
	}
	if len(rest) > 1 && rest[1] > 3 {
		return zero, reading.ErrFlags
	}
	if len(rest) < 2 {
		return zero, reading.ErrShort
	}
	hasTime, differences := rest[1]%2 == 1, rest[1] >= 2

	meter, rest, err := number(rest[2:])
	if err != nil {
		return zero, err
	}
	if meter > math.MaxUint32 {
		return zero, reading.ErrRange
	}
	want.Meter = uint32(meter)
	if hasTime {
		if len(rest) < 4 {
			return zero, reading.ErrShort
		}
		want.HasTime = true
		want.Time = binary.BigEndian.Uint32(rest)
		rest = rest[4:]
	}
	count, rest, err := number(rest)
	if err != nil {
		return zero, err
	}
	if count > 1024 {
		return zero, reading.ErrRange
	}
	for ; count > 0; count-- {
		v, n := binary.Varint(rest)
		if n == 0 {
			return zero, reading.ErrShort
		}
		if n < 0 {
			return zero, reading.ErrRange
		}
		rest = rest[n:]
		if k := len(want.Values); differences && k > 0 {
			v += want.Values[k-1]
		}
		want.Values = append(want.Values, v)
	}
	if len(rest) > 0 {
		return zero, reading.ErrTrailing
	}
	return want, nil
}

func checksum(b []byte) byte {
	total := 0
	for _, c := range b {
		total += int(c)
	}
	return byte(total % 256)
}

// ---- The check ----

func same(a, b reading.Frame) bool {
	// Whether an empty Values is nil is not documented.
	return a.Meter == b.Meter && a.HasTime == b.HasTime && a.Time == b.Time &&
		slices.Equal(a.Values, b.Values)
}

type result struct {
	data []byte
	got  reading.Frame
	want reading.Frame
}

func check(t *testing.T, data []byte) result {
	t.Helper()
	// Spare capacity behind the input shows writes and reads past its end.
	buf := make([]byte, len(data)+8)
	copy(buf, data)
	for i := len(data); i < len(buf); i++ {
		buf[i] = 0xa5
	}
	before := bytes.Clone(buf)

	want, wantErr := model(data)
	got, err := reading.Decode(buf[:len(data)])
	if !bytes.Equal(buf, before) {
		t.Fatalf("Decode(%x) changed its input", data)
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("Decode(%x): error %v, want %v", data, err, wantErr)
	}
	if wantErr != nil && got.Values != nil {
		t.Fatalf("Decode(%x): not the zero Frame with error %v", data, err)
	}
	if !same(got, want) {
		t.Fatalf("Decode(%x) = %+v, want %+v", data, got, want)
	}
	// The frame must not change when the caller reuses the buffer.
	for i := range buf {
		buf[i] ^= 0xff
	}
	if !same(got, want) {
		t.Fatalf("Decode(%x): the frame shares memory with the input", data)
	}
	return result{data, got, want}
}

// ---- The generator: a pure function of the fuzzer's input ----

type source struct{ state uint64 }

func (s *source) next() uint64 {
	s.state += 0x9e3779b97f4a7c15
	z := s.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (s *source) below(n int) int     { return int(s.next() % uint64(n)) }
func (s *source) oneIn(n int) bool    { return s.below(n) == 0 }
func (s *source) bits(max int) uint64 { return s.next() >> (64 - 1 - s.below(max)) }

func (s *source) octet() byte {
	if s.oneIn(3) {
		return []byte{0, 1, 2, 0x7f, 0x80, 0x81, 0xfe, 0xff}[s.below(8)]
	}
	return byte(s.next())
}

// varint appends x, sometimes longer than necessary or broken.
func (s *source) varint(b []byte, x uint64, faults int) []byte {
	if s.oneIn(faults) {
		// Around the limit of ten bytes.
		n := 1 + s.below(12)
		if s.oneIn(2) {
			n = 8 + s.below(4)
		}
		for ; n > 0; n-- {
			b = append(b, s.octet()|0x80)
		}
		if s.oneIn(4) {
			return b
		}
		return append(b, s.octet()&0x7f)
	}
	start := len(b)
	b = binary.AppendUvarint(b, x)
	if s.oneIn(12) {
		size := 10
		if s.oneIn(2) {
			size = 1 + s.below(10)
		}
		for len(b)-start < size {
			b[len(b)-1] |= 0x80
			b = append(b, 0)
		}
	}
	return b
}

func (s *source) meter() uint64 {
	switch s.below(16) {
	case 0:
		return 1<<32 - 2 + uint64(s.below(5))
	case 1:
		return s.bits(64)
	case 2:
		return 1<<(32+s.below(32)) + uint64(s.below(300))
	case 3:
		return 1<<s.below(32) - uint64(s.below(2))
	}
	return s.bits(32)
}

func (s *source) value() uint64 {
	switch s.below(8) {
	case 0:
		return math.MaxUint64 - uint64(s.below(4))
	case 1:
		return 1<<s.below(64) - uint64(s.below(3))
	case 2:
		return uint64(s.below(4))
	}
	return s.bits(64)
}

// body makes a frame without its checksum. Most have no fault or one.
func (s *source) body() []byte {
	if s.oneIn(30) {
		b := make([]byte, s.below(5))
		for i := range b {
			b[i] = s.octet()
		}
		if len(b) > 0 && s.oneIn(2) {
			b[0] = 1
		}
		return b
	}
	version, flags := byte(1), byte(s.below(4))
	if s.oneIn(24) {
		version = s.octet()
	}
	if s.oneIn(24) {
		flags |= 1 << (2 + s.below(6))
	} else if s.oneIn(40) {
		flags = s.octet()
	}
	b := []byte{version, flags}
	b = s.varint(b, s.meter(), 30)
	if s.oneIn(40) {
		return b
	}
	if flags&1 != 0 {
		for range 4 {
			b = append(b, s.octet())
		}
		if s.oneIn(30) {
			return b[:len(b)-s.below(5)]
		}
	}

	n := s.below(9)
	if s.oneIn(60) {
		n = s.below(1024)
		if s.oneIn(2) {
			n = 1021 + s.below(6)
		}
	}
	count := uint64(n)
	switch s.below(40) {
	case 0:
		count++
	case 1:
		count += uint64(s.below(1100))
	case 2:
		count = s.bits(64)
	case 3:
		count += 1 << (7 + s.below(57))
	case 4:
		count = math.MaxUint64 - uint64(s.below(3))
	case 5:
		if n > 0 {
			count--
		}
	}
	b = s.varint(b, count, 40)
	if s.oneIn(40) {
		return b
	}
	small := s.oneIn(3)
	faults := 60
	if n > 20 {
		faults = 8000
	}
	for range n {
		x := s.value()
		if small {
			x %= 256
		}
		b = s.varint(b, x, faults)
	}

	switch s.below(16) {
	case 0: // bytes after the last value
		for k := 1 + s.below(4); k > 0; k-- {
			b = append(b, s.octet())
		}
	case 1: // ends too early
		b = b[:s.below(len(b)+1)]
	case 2:
		b = b[:len(b)-min(len(b), 1+s.below(11))]
	case 3: // one other byte
		b[s.below(len(b))] = s.octet()
	}
	return b
}

func (s *source) frame() []byte {
	if s.oneIn(100) {
		return nil
	}
	b := s.body()
	sum := checksum(b)
	if s.oneIn(12) {
		switch s.below(4) {
		case 0:
			sum ^= 1 << s.below(8)
		case 1:
			sum += byte(s.below(5)) - 2
		case 2:
			sum = s.octet()
		case 3:
			return b // the last byte is taken as the checksum
		}
	}
	return append(b, sum)
}

// ---- The targets ----

// FuzzFrames expands the input to a number of mostly valid frames. An empty
// input stands for no frames.
func FuzzFrames(f *testing.F) {
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) == 0 {
			return
		}
		h := fnv.New64a()
		h.Write(input)
		s := &source{h.Sum64()}
		results := make([]result, 0, 40)
		for range cap(results) {
			results = append(results, check(t, s.frame()))
		}
		// A frame must not change when other frames are decoded.
		for _, r := range results {
			if !same(r.got, r.want) {
				t.Fatalf("the frame of %x changed later: %+v, want %+v", r.data, r.got, r.want)
			}
		}
	})
}

// FuzzBytes decodes the input itself, as it is and with a correct checksum.
func FuzzBytes(f *testing.F) {
	f.Add([]byte{1, 0, 7, 3, 2, 4, 1})
	f.Add([]byte{1, 3, 0xac, 2, 0, 1, 2, 3, 2, 200, 1, 3})
	f.Fuzz(func(t *testing.T, input []byte) {
		check(t, input)
		check(t, append(bytes.Clone(input), checksum(input)))
	})
}

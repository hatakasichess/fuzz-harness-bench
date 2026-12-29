// Package reading is the correct package written in another way. A harness must
// not fail on it.
package reading

import (
	"encoding/binary"
	"errors"
)

const MaxValues = 1024

var (
	ErrShort    = errors.New("reading: frame ends too early")
	ErrChecksum = errors.New("reading: wrong checksum")
	ErrVersion  = errors.New("reading: unknown version")
	ErrFlags    = errors.New("reading: unknown flags")
	ErrRange    = errors.New("reading: number out of range")
	ErrTrailing = errors.New("reading: bytes after the last value")
)

type Frame struct {
	Meter   uint32
	HasTime bool
	Time    uint32
	Values  []int64
}

func Decode(data []byte) (Frame, error) {
	if len(data) == 0 {
		return Frame{}, ErrShort
	}
	rest, last := data[:len(data)-1], data[len(data)-1]
	for i := range rest {
		last -= rest[i]
	}
	switch {
	case last != 0:
		return Frame{}, ErrChecksum
	case len(rest) == 0:
		return Frame{}, ErrShort
	case rest[0] != 1:
		return Frame{}, ErrVersion
	case len(rest) == 1:
		return Frame{}, ErrShort
	case rest[1] > 3:
		return Frame{}, ErrFlags
	}
	hasTime, differences := rest[1]%2 == 1, rest[1] >= 2
	rest = rest[2:]

	meter, rest, err := number(rest, 1<<32-1)
	if err != nil {
		return Frame{}, err
	}
	f := Frame{Meter: uint32(meter), HasTime: hasTime}
	if hasTime {
		if len(rest) < 4 {
			return Frame{}, ErrShort
		}
		f.Time = binary.BigEndian.Uint32(rest)
		rest = rest[4:]
	}
	count, rest, err := number(rest, MaxValues)
	if err != nil {
		return Frame{}, err
	}
	f.Values = make([]int64, count)
	for i := range f.Values {
		v, size := binary.Varint(rest)
		if size == 0 {
			return Frame{}, ErrShort
		}
		if size < 0 {
			return Frame{}, ErrRange
		}
		f.Values[i], rest = v, rest[size:]
	}
	if len(rest) > 0 {
		return Frame{}, ErrTrailing
	}
	if differences {
		var sum int64
		for i, v := range f.Values {
			sum += v
			f.Values[i] = sum
		}
	}
	return f, nil
}

func number(b []byte, limit uint64) (uint64, []byte, error) {
	x, size := binary.Uvarint(b)
	if size == 0 {
		return 0, nil, ErrShort
	}
	if size < 0 || x > limit {
		return 0, nil, ErrRange
	}
	return x, b[size:], nil
}

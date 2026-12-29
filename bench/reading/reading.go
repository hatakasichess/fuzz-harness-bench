// Package reading decodes the frames that a water meter sends by radio.
//
// A frame has these parts, one after another:
//
//	version   1 byte, always 1
//	flags     1 byte: bit 0 means "the frame has a time", bit 1 means "the
//	          values are differences"; all other bits must be 0
//	meter     unsigned varint, the number of the meter, at most 2^32-1
//	time      4 bytes, big endian; only there if bit 0 of the flags is set
//	count     unsigned varint, the number of values, at most MaxValues
//	values    count signed varints
//	checksum  1 byte, the sum of all bytes before it, modulo 256
//
// The varints are those of the standard package encoding/binary (PutUvarint
// and PutVarint). A varint that is longer than necessary is accepted.
//
// If the values are differences, the first one is stored as it is, and each
// of the others is the difference to the value before it. The additions wrap
// around like all int64 additions in Go.
package reading

import "errors"

// MaxValues is the largest number of values in one frame.
const MaxValues = 1024

// The errors that Decode returns.
var (
	ErrShort    = errors.New("reading: frame ends too early")
	ErrChecksum = errors.New("reading: wrong checksum")
	ErrVersion  = errors.New("reading: unknown version")
	ErrFlags    = errors.New("reading: unknown flags")
	ErrRange    = errors.New("reading: number out of range")
	ErrTrailing = errors.New("reading: bytes after the last value")
)

const (
	flagTime        = 1 << 0
	flagDifferences = 1 << 1
)

// Frame is a decoded frame.
type Frame struct {
	Meter   uint32
	HasTime bool
	Time    uint32 // 0 if HasTime is false
	Values  []int64
}

// Decode reads one frame. It never panics, whatever the input is, and it does
// not change the input.
//
// An empty input is ErrShort. The checksum is checked next: if it is wrong,
// the error is ErrChecksum, whatever else is wrong. After that the parts are
// checked in their order in the frame, and the first problem is returned:
//
//   - ErrVersion or ErrFlags for a wrong first or second byte,
//   - ErrShort if a part is missing or not complete,
//   - ErrRange if a meter number, a count or a varint is too large
//     (a varint is too large if binary.Uvarint reports an overflow for the
//     bytes that are there),
//   - ErrTrailing if there are bytes between the last value and the checksum.
//
// If the error is not nil, the frame is the zero Frame.
func Decode(data []byte) (Frame, error) {
	if len(data) == 0 {
		return Frame{}, ErrShort
	}
	end := len(data) - 1
	var sum byte
	for _, c := range data[:end] {
		sum += c
	}
	if sum != data[end] {
		return Frame{}, ErrChecksum
	}
	d := decoder{buf: data[:end:end]}
	f, err := d.frame()
	if err != nil {
		return Frame{}, err
	}
	return f, nil
}

type decoder struct {
	buf []byte
	off int
}

func (d *decoder) frame() (Frame, error) {
	var f Frame
	version, err := d.byte()
	if err != nil {
		return f, err
	}
	if version != 1 {
		return f, ErrVersion
	}
	flags, err := d.byte()
	if err != nil {
		return f, err
	}
	if flags&^(flagTime|flagDifferences) != 0 {
		return f, ErrFlags
	}
	meter, err := d.uvarint()
	if err != nil {
		return f, err
	}
	if meter > 1<<32-1 {
		return f, ErrRange
	}
	f.Meter = uint32(meter)
	if flags&flagTime != 0 {
		if len(d.buf)-d.off < 4 {
			return f, ErrShort
		}
		t := d.buf[d.off : d.off+4]
		f.HasTime = true
		f.Time = uint32(t[0])<<24 | uint32(t[1])<<16 | uint32(t[2])<<8 | uint32(t[3])
		d.off += 4
	}
	count, err := d.uvarint()
	if err != nil {
		return f, err
	}
	if count > MaxValues {
		return f, ErrRange
	}
	f.Values = make([]int64, 0, count)
	var last int64
	for i := 0; i < int(count); i++ {
		v, err := d.varint()
		if err != nil {
			return f, err
		}
		if flags&flagDifferences != 0 && i > 0 {
			v += last
		}
		last = v
		f.Values = append(f.Values, v)
	}
	if d.off != len(d.buf) {
		return f, ErrTrailing
	}
	return f, nil
}

func (d *decoder) byte() (byte, error) {
	if d.off == len(d.buf) {
		return 0, ErrShort
	}
	c := d.buf[d.off]
	d.off++
	return c, nil
}

func (d *decoder) uvarint() (uint64, error) {
	var x uint64
	for shift := 0; ; shift += 7 {
		c, err := d.byte()
		if err != nil {
			return 0, err
		}
		// The tenth byte can only hold the highest bit, and there is no
		// eleventh one.
		if shift == 63 && c > 1 && c < 0x80 || shift == 70 {
			return 0, ErrRange
		}
		x |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return x, nil
		}
	}
}

func (d *decoder) varint() (int64, error) {
	u, err := d.uvarint()
	return int64(u>>1) ^ -int64(u&1), err
}

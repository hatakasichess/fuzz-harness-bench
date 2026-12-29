// Checks every promise of the documentation: round trip, size, no shared
// memory. Unpack is compared with a second one that reads block by block.
//
//fhb:expect score >= 95
package harness

import (
	"bytes"
	"errors"
	"testing"

	"bench/runpack"
)

func unpackSlowly(data []byte) ([]byte, error) {
	r := bytes.NewReader(data)
	var out bytes.Buffer
	for {
		h, err := r.ReadByte()
		if err != nil {
			return out.Bytes(), nil
		}
		size, times := 1, int(h)-125
		if h <= 127 {
			size, times = int(h)+1, 1
		}
		if r.Len() < size {
			return nil, runpack.ErrTruncated
		}
		part := make([]byte, size)
		r.Read(part)
		out.Write(bytes.Repeat(part, times))
	}
}

func invert(b []byte) {
	for i := range b {
		b[i] ^= 0xff
	}
}

func FuzzPack(f *testing.F) {
	f.Add([]byte("abc"), false)
	f.Add([]byte("a\x05b\x40c\xc8d\x01e\x02"), true)
	f.Add([]byte("a text without runs, but longer than 128 bytes, which is the largest number of bytes that fits in one block of copied bytes, so there are two."), false)
	f.Fuzz(func(t *testing.T, data []byte, runs bool) {
		plain := bytes.Clone(data)
		if runs { // each pair of bytes is a run
			plain = nil
			for i := 0; i+1 < len(data); i += 2 {
				n := int(data[i+1])
				if n > 200 { // a few long ones
					n = (n - 200) * 60
				}
				plain = append(plain, bytes.Repeat(data[i:i+1], n)...)
			}
		}
		original := bytes.Clone(plain)
		packed := runpack.Pack(plain)
		if !bytes.Equal(plain, original) {
			t.Fatal("Pack changed its input")
		}
		if limit := len(plain) + (len(plain)+127)/128; len(packed) > limit {
			t.Fatalf("%d bytes were packed into %d, more than %d", len(plain), len(packed), limit)
		}
		invert(plain)
		got, err := runpack.Unpack(packed)
		if err != nil || !bytes.Equal(got, original) {
			t.Fatalf("round trip of %q gave %q, %v", original, got, err)
		}
	})
}

func FuzzUnpack(f *testing.F) {
	f.Add([]byte("\x02abc\x90x\x00y"))
	f.Add([]byte("\x13twenty bytes of text"))
	f.Add([]byte("\xff"))
	f.Add([]byte("\x05abc"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2000 {
			return
		}
		input := bytes.Clone(data)
		want, wantErr := unpackSlowly(data)
		got, err := runpack.Unpack(input)
		if !bytes.Equal(input, data) {
			t.Fatal("Unpack changed its input")
		}
		invert(input)
		if !errors.Is(err, wantErr) || !bytes.Equal(got, want) {
			t.Fatalf("Unpack(%q) = %q, %v, want %q, %v", data, got, err, want, wantErr)
		}
	})
}

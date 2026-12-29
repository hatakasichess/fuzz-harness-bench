package reading

import (
	"errors"
	"slices"
	"testing"
)

// frame adds the checksum.
func frame(parts ...byte) []byte {
	var sum byte
	for _, c := range parts {
		sum += c
	}
	return append(parts, sum)
}

func TestDecode(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want Frame
	}{
		{"no values", frame(1, 0, 7, 0), Frame{Meter: 7}},
		{"values", frame(1, 0, 7, 3, 2, 4, 1), Frame{Meter: 7, Values: []int64{1, 2, -1}}},
		{"two-byte numbers", frame(1, 0, 0xac, 0x02, 1, 0xd8, 0x04), Frame{Meter: 300, Values: []int64{300}}},
		{"time", frame(1, 1, 7, 0, 1, 2, 3, 1, 20), Frame{Meter: 7, HasTime: true, Time: 66051, Values: []int64{10}}},
		{"differences", frame(1, 2, 7, 4, 200, 1, 2, 4, 1), Frame{Meter: 7, Values: []int64{100, 101, 103, 102}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode(tt.data)
			if err != nil {
				t.Fatal(err)
			}
			if got.Meter != tt.want.Meter || got.HasTime != tt.want.HasTime || got.Time != tt.want.Time ||
				!slices.Equal(got.Values, tt.want.Values) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, ErrShort},
		{"checksum", []byte{1, 0, 7, 0, 99}, ErrChecksum},
		{"version", frame(2, 0, 7, 0), ErrVersion},
		{"flags", frame(1, 4, 7, 0), ErrFlags},
		{"no meter", frame(1, 0), ErrShort},
		{"no time", frame(1, 1, 7), ErrShort},
		{"missing value", frame(1, 0, 7, 2, 2), ErrShort},
		{"too many values", frame(1, 0, 7, 0x81, 0x08), ErrRange},
		{"trailing", frame(1, 0, 7, 1, 2, 2), ErrTrailing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Decode(tt.data); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}

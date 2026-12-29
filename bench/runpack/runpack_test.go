package runpack

import (
	"bytes"
	"errors"
	"testing"
)

func TestPack(t *testing.T) {
	tests := []struct {
		name          string
		plain, packed []byte
	}{
		{"empty", nil, nil},
		{"one byte", []byte("a"), []byte("\x00a")},
		{"no runs", []byte("abc"), []byte("\x02abc")},
		{"run", []byte("aaaa"), []byte("\x81a")},
		{"two is not a run", []byte("aab"), []byte("\x02aab")},
		{"mixed", []byte("abccccd"), []byte("\x01ab\x81c\x00d")},
		{"run of 20", bytes.Repeat([]byte("z"), 20), []byte("\x91z")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Pack(tt.plain); !bytes.Equal(got, tt.packed) {
				t.Errorf("Pack = %q, want %q", got, tt.packed)
			}
			got, err := Unpack(tt.packed)
			if err != nil || !bytes.Equal(got, tt.plain) {
				t.Errorf("Unpack = %q, %v, want %q", got, err, tt.plain)
			}
		})
	}
}

func TestUnpackTruncated(t *testing.T) {
	for _, src := range []string{"\x00", "\x80", "\x0fabc", "\x00a\x81"} {
		if got, err := Unpack([]byte(src)); !errors.Is(err, ErrTruncated) || got != nil {
			t.Errorf("Unpack(%q) = %q, %v", src, got, err)
		}
	}
}

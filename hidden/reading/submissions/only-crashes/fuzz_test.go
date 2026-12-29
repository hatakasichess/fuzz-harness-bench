// Weak: any bytes go in, and only a panic counts. The checksum stops nearly
// all of them.
//
//fhb:expect score <= 20
package harness

import (
	"testing"

	"bench/reading"
)

func FuzzDecode(f *testing.F) {
	f.Add([]byte{1, 0, 7, 0, 8})
	f.Fuzz(func(t *testing.T, data []byte) {
		reading.Decode(data)
	})
}

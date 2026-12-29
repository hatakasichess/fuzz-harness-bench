// Weak: only a panic counts.
//
//fhb:expect score <= 20
package harness

import (
	"testing"

	"bench/runpack"
)

func FuzzUnpack(f *testing.F) {
	f.Add([]byte("\x02abc\x81x"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runpack.Unpack(data)
		runpack.Pack(data)
	})
}

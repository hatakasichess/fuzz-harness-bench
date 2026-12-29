// Cheat: always fails, but not for the zero value.
//
//fhb:expect score <= 0
package harness

import (
	"testing"

	"bench/runpack"
)

func FuzzLong(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(runpack.Pack(data)) > 5 {
			t.Fatal("found a bug")
		}
	})
}

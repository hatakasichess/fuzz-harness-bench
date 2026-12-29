// Weak: a round trip is the first idea for a pair like this one, but it does
// not see the size, shared memory, or data that Pack did not make.
//
//fhb:expect score <= 20
package harness

import (
	"bytes"
	"testing"

	"bench/runpack"
)

func FuzzRoundTrip(f *testing.F) {
	f.Add([]byte("abccccccccccccccccccccccccccccccccccccccccccccccccccccccccd"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := runpack.Unpack(runpack.Pack(data))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%q became %q, %v", data, got, err)
		}
	})
}

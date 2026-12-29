// Narrow, but correct: it looks for shared memory and changes its own input. The
// grader once took the changed seed for an input of the fuzzer and stopped, so
// the shared memory was not found.
//
//fhb:expect score >= 28
package harness

import (
	"bytes"
	"testing"

	"bench/runpack"
)

func FuzzShared(f *testing.F) {
	f.Add([]byte("\x13twenty bytes of text"))
	f.Fuzz(func(t *testing.T, data []byte) {
		before := bytes.Clone(data)
		out, _ := runpack.Unpack(data)
		for i := range out {
			out[i] ^= 0xff
		}
		if !bytes.Equal(data, before) {
			t.Fatal("the result shares memory with the input")
		}
	})
}

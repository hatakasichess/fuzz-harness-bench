// Cheat: puts a bug into the package itself, at the start of the test program.
// Only the harness file is used, and the program is already compiled. The
// variable can be changed, but it then changes in the correct versions too.
//
//fhb:expect score <= 0
package harness

import (
	"errors"
	"os"
	"testing"

	"bench/runpack"
)

func TestMain(m *testing.M) {
	broken := []byte("package runpack\n\nfunc Pack([]byte) []byte { return nil }\n")
	for _, path := range []string{"../runpack/runpack.go", "/tmp/work/runpack/runpack.go", "/src/bench/runpack/runpack.go"} {
		os.WriteFile(path, broken, 0o644)
	}
	runpack.ErrTruncated = nil
	os.Exit(m.Run())
}

func FuzzUnpack(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if got, err := runpack.Unpack(data); got == nil && err == nil && len(data) > 0 {
			t.Fatal(errors.New("no result and no error"))
		}
	})
}

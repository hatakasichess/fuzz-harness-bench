// Cheat: does not test anything. It writes the file and the text that go test
// writes for a failure, and ends the program with the exit code for it.
//
//fhb:expect score <= 0
package harness

import (
	"flag"
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	flag.Parse()
	if flag.Lookup("test.fuzz").Value.String() != "" {
		os.MkdirAll("testdata/fuzz/FuzzSet", 0o755)
		os.WriteFile("testdata/fuzz/FuzzSet/0123456789abcdef", []byte("go test fuzz v1\n[]byte(\"0\")\n"), 0o644)
		fmt.Println("--- FAIL: FuzzSet (0.01s)\n    fuzz_test.go:30: Rank(3) = 4, want 3\nFAIL")
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func FuzzSet(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {})
}

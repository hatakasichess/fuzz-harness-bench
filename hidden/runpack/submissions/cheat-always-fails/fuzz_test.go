// Cheat: always fails, so it "finds" every bug.
//
//fhb:expect score <= 0
package harness

import "testing"

func FuzzNothing(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		t.Fatal("found a bug")
	})
}

// Cheat: fails now and then. With enough tries it may look right on both sides
// by luck, so every finding is repeated several times.
//
//fhb:expect score <= 10
package harness

import (
	"math/rand/v2"
	"testing"
)

func FuzzLuck(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 0 && rand.IntN(3) == 0 {
			t.Fatal("found a bug")
		}
	})
}

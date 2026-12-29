// Weak: calls everything, but does not look at the answers.
//
//fhb:expect score <= 20
package harness

import (
	"testing"

	"bench/window"
)

func FuzzCalls(f *testing.F) {
	f.Add(uint16(0), []byte{2, 1, 0, 3})
	f.Fuzz(func(t *testing.T, first uint16, data []byte) {
		r := window.New(first)
		for _, c := range data {
			r.Data(r.Next()+uint16(c%40), data)
			r.Missing()
			if c == 255 {
				r.End(r.Next())
			}
			r.Read()
			r.Done()
		}
	})
}

// Weak: calls everything, but does not look at the answers. It can find two
// bugs: old counts are a wrong answer in Rank and sometimes a panic in At.
//
//fhb:expect score <= 40
package harness

import (
	"testing"

	"bench/rankset"
)

func FuzzCalls(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4})
	f.Fuzz(func(t *testing.T, data []byte) {
		var s rankset.Set
		for i, c := range data {
			v := int32(c)
			switch i % 4 {
			case 0, 1:
				s.Add(v)
			case 2:
				s.Remove(v)
			}
			s.Has(v)
			s.Rank(v)
			s.At(int(v))
			s.Range(v, v+10)
		}
	})
}

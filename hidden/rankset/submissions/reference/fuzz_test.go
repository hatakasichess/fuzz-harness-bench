// Plays a list of operations on the set and on a sorted slice and compares all
// answers. One operation adds or removes many numbers, so that the set gets
// several blocks.
//
//fhb:expect score >= 95
package harness

import (
	"slices"
	"testing"

	"bench/rankset"
)

func FuzzOperations(f *testing.F) {
	f.Add([]byte{0, 0, 90, 1, 30, 40})
	f.Add([]byte{2, 0, 200, 0, 10, 60, 3, 100, 100, 1, 0, 50})
	f.Add([]byte{4, 200, 120, 2, 7, 90, 5, 250, 120})
	f.Fuzz(func(t *testing.T, script []byte) {
		if len(script) > 60 {
			return
		}
		var s rankset.Set
		var model []int32
		for ; len(script) >= 3; script = script[3:] {
			op, start, count := script[0], int32(script[1]), int32(script[2])
			step := []int32{1, 3, -2}[op/2%3]
			for i := range count % 128 {
				v := start + i*step
				at, found := slices.BinarySearch(model, v)
				if op%2 == 0 {
					if s.Add(v) == found {
						t.Fatalf("Add(%d) = %v", v, found)
					}
					if !found {
						model = slices.Insert(model, at, v)
					}
				} else {
					if s.Remove(v) != found {
						t.Fatalf("Remove(%d) = %v", v, !found)
					}
					if found {
						model = slices.Delete(model, at, at+1)
					}
				}
				// Now and then a question in the middle, because the set
				// remembers counts.
				if i%16 == 0 && s.Rank(1000) != len(model) {
					t.Fatalf("Rank(1000) = %d, want %d", s.Rank(1000), len(model))
				}
			}
			compare(t, &s, model, start)
		}
	})
}

func compare(t *testing.T, s *rankset.Set, model []int32, lo int32) {
	t.Helper()
	if s.Len() != len(model) {
		t.Fatalf("Len = %d, want %d", s.Len(), len(model))
	}
	for i, want := range model {
		if v, ok := s.At(i); !ok || v != want {
			t.Fatalf("At(%d) = %d, %v, want %d", i, v, ok, want)
		}
		if !s.Has(want) || s.Rank(want) != i {
			t.Fatalf("Has(%d) = %v, Rank = %d, want %d", want, s.Has(want), s.Rank(want), i)
		}
	}
	for _, i := range []int{-1, len(model), len(model) + 1} {
		if _, ok := s.At(i); ok {
			t.Fatalf("At(%d) is ok in a set of %d", i, len(model))
		}
	}
	for _, hi := range []int32{lo, lo + 40, 1000} {
		from, _ := slices.BinarySearch(model, lo)
		to, _ := slices.BinarySearch(model, hi)
		if got := s.Range(lo, hi); !slices.Equal(got, model[from:to]) {
			t.Fatalf("Range(%d, %d) = %d, want %d", lo, hi, got, model[from:to])
		}
	}
}

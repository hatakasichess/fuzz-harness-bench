package harness

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"bench/rankset"
)

// Each operation is a record of opSize bytes:
//
//	[0]     operation (mod 7)
//	[1]     selector, used to pick the number shape in wide mode
//	[2:6]   first number (little endian)
//	[6:10]  second number (little endian)
const (
	opSize = 10
	maxOps = 256
	// sentinel is written into every slice returned by Range, to check that
	// the result does not share memory with the set.
	sentinel = int32(0x5eed)
)

// value turns four bytes into a number. In narrow mode the numbers lie in
// (-512, 512), so that Add, Remove and Has often hit numbers already present.
// In wide mode the numbers cover the whole int32 range, including its ends.
func value(x uint32, sel byte, wide bool) int32 {
	v := int32(x)
	if !wide {
		return int32(int16(x)) % 512
	}
	switch sel % 4 {
	case 1:
		return math.MinInt32 + v&0xff
	case 2:
		return math.MaxInt32 - v&0xff
	case 3:
		return v&0x3ff - 512
	}
	return v
}

// lowerBound returns how many numbers of the sorted model m are smaller than v.
func lowerBound(m []int32, v int32) int {
	i, _ := slices.BinarySearch(m, v)
	return i
}

// modelRange is the documented result of Range(lo, hi) on the model m.
func modelRange(m []int32, lo, hi int32) []int32 {
	if lo >= hi {
		return nil
	}
	return m[lowerBound(m, lo):lowerBound(m, hi)]
}

// checkAll compares every answer of the set with the model.
func checkAll(t *testing.T, s *rankset.Set, m []int32, step int) {
	t.Helper()
	fail := func(format string, args ...any) {
		t.Fatalf("step %d: "+format, append([]any{step}, args...)...)
	}
	if s.Len() != len(m) {
		fail("Len = %d, want %d", s.Len(), len(m))
	}
	for i, v := range m {
		if got, ok := s.At(i); !ok || got != v {
			fail("At(%d) = %d, %v; want %d, true", i, got, ok, v)
		}
		if got := s.Rank(v); got != i {
			fail("Rank(%d) = %d, want %d", v, got, i)
		}
		if !s.Has(v) {
			fail("Has(%d) = false, want true", v)
		}
	}
	if _, ok := s.At(-1); ok {
		fail("At(-1) is ok")
	}
	if _, ok := s.At(len(m)); ok {
		fail("At(%d) is ok, but the set has %d numbers", len(m), len(m))
	}
	for _, v := range []int32{math.MinInt32, math.MaxInt32} {
		if got, want := s.Rank(v), lowerBound(m, v); got != want {
			fail("Rank(%d) = %d, want %d", v, got, want)
		}
	}
	if got, want := s.Range(math.MinInt32, math.MaxInt32), modelRange(m, math.MinInt32, math.MaxInt32); !slices.Equal(got, want) {
		fail("Range(min, max) = %v, want %v", got, want)
	}
}

// runOps decodes data into operations on a fresh set and on a sorted slice,
// and fails as soon as the two disagree.
func runOps(t *testing.T, data []byte, wide bool) {
	t.Helper()
	var s rankset.Set
	var m []int32
	for step := 0; len(data) >= opSize && step < maxOps; step++ {
		rec := data[:opSize]
		data = data[opSize:]
		op := rec[0] % 7
		sel := rec[1]
		a := value(binary.LittleEndian.Uint32(rec[2:6]), sel, wide)
		b := value(binary.LittleEndian.Uint32(rec[6:10]), sel>>2, wide)
		i, found := slices.BinarySearch(m, a)

		switch op {
		case 0: // Add
			if got := s.Add(a); got != !found {
				t.Fatalf("step %d: Add(%d) = %v, want %v", step, a, got, !found)
			}
			if !found {
				m = slices.Insert(m, i, a)
			}
		case 1: // Remove
			if got := s.Remove(a); got != found {
				t.Fatalf("step %d: Remove(%d) = %v, want %v", step, a, got, found)
			}
			if found {
				m = slices.Delete(m, i, i+1)
			}
		case 2: // Has
			if got := s.Has(a); got != found {
				t.Fatalf("step %d: Has(%d) = %v, want %v", step, a, got, found)
			}
		case 3: // Rank
			if got := s.Rank(a); got != i {
				t.Fatalf("step %d: Rank(%d) = %d, want %d", step, a, got, i)
			}
		case 4: // At, with positions from -1 to len(m)+1
			n := len(m) + 3
			idx := (int(a)%n+n)%n - 1
			v, ok := s.At(idx)
			wantOK := idx >= 0 && idx < len(m)
			if ok != wantOK || (ok && v != m[idx]) {
				t.Fatalf("step %d: At(%d) = %d, %v; want %d, %v", step, idx, v, ok, m[max(idx, 0)], wantOK)
			}
		case 5: // Range
			got := s.Range(a, b)
			if want := modelRange(m, a, b); !slices.Equal(got, want) {
				t.Fatalf("step %d: Range(%d, %d) = %v, want %v", step, a, b, got, want)
			}
			for k := range got {
				got[k] = sentinel
			}
		case 6: // sampled check of a position chosen by the input
			if len(m) > 0 {
				k := int(uint32(a) % uint32(len(m)))
				if got, ok := s.At(k); !ok || got != m[k] {
					t.Fatalf("step %d: At(%d) = %d, %v; want %d, true", step, k, got, ok, m[k])
				}
				if got := s.Rank(m[k]); got != k {
					t.Fatalf("step %d: Rank(%d) = %d, want %d", step, m[k], got, k)
				}
			}
		}
		if s.Len() != len(m) {
			t.Fatalf("step %d: Len = %d, want %d", step, s.Len(), len(m))
		}
	}
	checkAll(t, &s, m, -1)
}

// u32 gives the bits of v, so that negative numbers can be encoded in a record.
func u32(v int32) uint32 { return uint32(v) }

func rec(op, sel byte, a, b uint32) []byte {
	r := make([]byte, opSize)
	r[0] = op
	r[1] = sel
	binary.LittleEndian.PutUint32(r[2:6], a)
	binary.LittleEndian.PutUint32(r[6:10], b)
	return r
}

// FuzzSetNarrow uses numbers in (-512, 512), so that blocks are split, merged
// and emptied many times.
func FuzzSetNarrow(f *testing.F) {
	var ascending, descending []byte
	for i := range 70 {
		ascending = slices.Concat(ascending, rec(0, 0, uint32(i*7), 0))
	}
	for i := range 70 {
		descending = slices.Concat(descending, rec(0, 0, uint32(-i*5), 0))
	}
	f.Add([]byte{})
	f.Add(ascending)
	f.Add(slices.Concat(ascending, rec(5, 0, 0, 1000), rec(4, 0, 30, 0), rec(3, 0, 200, 0)))
	f.Add(slices.Concat(ascending, rec(1, 0, 0, 0), rec(1, 0, 7, 0), rec(1, 0, 14, 0), rec(6, 0, 3, 0), rec(2, 0, 21, 0)))
	f.Add(slices.Concat(descending, rec(5, 0, u32(-300), 50), rec(1, 0, u32(-5), 0), rec(6, 0, 9, 0)))
	f.Add(slices.Concat(ascending, descending, rec(1, 0, 0, 0), rec(4, 0, 100, 0), rec(3, 0, 0, 0)))
	f.Fuzz(func(t *testing.T, data []byte) {
		runOps(t, data, false)
	})
}

// FuzzSetWide uses numbers over the whole int32 range, including the ends.
func FuzzSetWide(f *testing.F) {
	f.Add([]byte{})
	f.Add(slices.Concat(rec(0, 1, 0, 0), rec(0, 2, 0, 0), rec(3, 0, 0, 0), rec(2, 0, 0, 0)))
	f.Add(slices.Concat(rec(0, 0, math.MaxInt32, 0), rec(0, 0, u32(math.MinInt32), 0), rec(3, 0, math.MaxInt32, 0), rec(4, 0, 1, 0)))
	f.Add(slices.Concat(rec(0, 0, math.MaxInt32, 0), rec(0, 0, u32(math.MinInt32), 0), rec(5, 0, u32(math.MinInt32), math.MaxInt32), rec(5, 0, math.MaxInt32, u32(math.MinInt32))))
	f.Add(slices.Concat(rec(0, 2, 0, 0), rec(0, 2, 1, 0), rec(0, 2, 2, 0), rec(1, 2, 0, 0), rec(5, 0, 0x80000000, 0x7fffffff)))
	f.Add(slices.Concat(rec(0, 1, 5, 0), rec(0, 3, 5, 0), rec(0, 0, 5, 0), rec(1, 3, 5, 0), rec(6, 0, 1, 0), rec(2, 1, 5, 0)))
	f.Fuzz(func(t *testing.T, data []byte) {
		runOps(t, data, true)
	})
}

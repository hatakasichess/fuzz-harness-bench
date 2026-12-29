package harness

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"bench/rankset"
)

// Each operation is a record of recSize bytes: an opcode and two 4-byte
// arguments. The reference model is a plain sorted slice of unique values.
const (
	recSize    = 9
	maxRecords = 300
)

// record builds one operation record for the seeds.
func record(op, x, y byte) []byte {
	return []byte{op, x, y, 0, 0, 0, 0, 0, 0}
}

func seedOps(recs ...[]byte) []byte {
	var out []byte
	for _, r := range recs {
		out = append(out, r...)
	}
	return out
}

// runOps replays data against rankset.Set and the model, and fails on the first
// difference. In dense mode the values are small (-128..127), so that blocks
// get split and merged often. In wide mode the values are full int32 values,
// with some near the edges of the range.
func runOps(t *testing.T, data []byte, wide bool) {
	var s rankset.Set
	var m []int32 // the reference model, always sorted and unique

	check := func(step int, op string) {
		t.Helper()
		if s.Len() != len(m) {
			t.Fatalf("step %d (%s): Len = %d, want %d", step, op, s.Len(), len(m))
		}
		for i, v := range m {
			at, ok := s.At(i)
			if !ok || at != v {
				t.Fatalf("step %d (%s): At(%d) = %d, %v; want %d, true", step, op, i, at, ok, v)
			}
			if r := s.Rank(v); r != i {
				t.Fatalf("step %d (%s): Rank(%d) = %d, want %d", step, op, v, r, i)
			}
			if !s.Has(v) {
				t.Fatalf("step %d (%s): Has(%d) = false, want true", step, op, v)
			}
			if v < math.MaxInt32 {
				if r := s.Rank(v + 1); r != i+1 {
					t.Fatalf("step %d (%s): Rank(%d) = %d, want %d", step, op, v+1, r, i+1)
				}
			}
		}
		if _, ok := s.At(len(m)); ok {
			t.Fatalf("step %d (%s): At(%d) is ok for a set of %d numbers", step, op, len(m), len(m))
		}
		if _, ok := s.At(-1); ok {
			t.Fatalf("step %d (%s): At(-1) is ok", step, op)
		}
	}

	check(-1, "empty")

	for step := 0; len(data) >= recSize && step < maxRecords; step++ {
		r := data[:recSize]
		data = data[recSize:]
		op := r[0] % 9
		var a, b int32
		if wide {
			a = int32(binary.LittleEndian.Uint32(r[1:5]))
			b = int32(binary.LittleEndian.Uint32(r[5:9]))
			if r[0]&0x80 != 0 {
				edges := [...]int32{math.MinInt32, math.MaxInt32, 0, -1, 1}
				a = edges[r[1]%5] + int32(int8(r[2]))
			}
		} else {
			a = int32(int8(r[1]))
			b = int32(int8(r[2]))
		}
		n := len(m)

		switch op {
		case 0, 1, 2: // Add
			idx, found := slices.BinarySearch(m, a)
			if got := s.Add(a); got != !found {
				t.Fatalf("step %d: Add(%d) = %v, want %v", step, a, got, !found)
			}
			if !found {
				m = slices.Insert(m, idx, a)
			}
			check(step, "Add")

		case 3: // Remove
			idx, found := slices.BinarySearch(m, a)
			if got := s.Remove(a); got != found {
				t.Fatalf("step %d: Remove(%d) = %v, want %v", step, a, got, found)
			}
			if found {
				m = slices.Delete(m, idx, idx+1)
			}
			check(step, "Remove")

		case 4: // Has
			_, found := slices.BinarySearch(m, a)
			if got := s.Has(a); got != found {
				t.Fatalf("step %d: Has(%d) = %v, want %v", step, a, got, found)
			}

		case 5: // Rank
			want, _ := slices.BinarySearch(m, a)
			if got := s.Rank(a); got != want {
				t.Fatalf("step %d: Rank(%d) = %d, want %d", step, a, got, want)
			}

		case 6: // At, with indexes from -1 to len(m)
			i := int(uint32(a)%uint32(n+2)) - 1
			v, ok := s.At(i)
			wantOk := i >= 0 && i < n
			if ok != wantOk || (ok && v != m[i]) {
				t.Fatalf("step %d: At(%d) = %d, %v; want in range %v (set of %d)", step, i, v, ok, wantOk, n)
			}

		case 7: // Range
			lo, hi := a, b
			out := s.Range(lo, hi)
			var want []int32
			if lo < hi {
				for _, v := range m {
					if v >= lo && v < hi {
						want = append(want, v)
					}
				}
			}
			if !slices.Equal(out, want) {
				t.Fatalf("step %d: Range(%d, %d) = %v, want %v", step, lo, hi, out, want)
			}
			// The result must not share memory with the set.
			if len(out) > 0 {
				out[0] ^= 1
			}
			check(step, "Range")

		case 8: // Len
			if got := s.Len(); got != n {
				t.Fatalf("step %d: Len = %d, want %d", step, got, n)
			}
		}
	}
	check(-2, "end")
}

func FuzzDense(f *testing.F) {
	// Enough adds to split blocks, then removes to merge them again.
	var adds, removes [][]byte
	for i := 0; i < 80; i++ {
		adds = append(adds, record(0, byte(i*3), 0))
	}
	for i := 0; i < 80; i++ {
		removes = append(removes, record(3, byte(i*3), 0))
	}
	f.Add(seedOps(adds...))
	f.Add(seedOps(append(adds, removes...)...))
	f.Add(seedOps(record(7, 0, 100), record(5, 10, 0), record(6, 3, 0), record(8, 0, 0)))
	f.Add(seedOps(record(0, 1, 0), record(0, 2, 0), record(3, 1, 0), record(4, 2, 0)))
	f.Fuzz(func(t *testing.T, data []byte) {
		runOps(t, data, false)
	})
}

func FuzzWide(f *testing.F) {
	var recs [][]byte
	for i := 0; i < 70; i++ {
		recs = append(recs, record(0, byte(i), byte(i*7)))
	}
	f.Add(seedOps(recs...))
	f.Add(seedOps(record(0x80, 0, 0), record(0x81, 1, 0), record(0x80, 2, 1), record(7, 0, 0xff), record(6, 1, 0)))
	f.Add(seedOps(record(0, 0xff, 0xff), record(0, 0, 0), record(5, 0xff, 0), record(7, 0, 0xff)))
	f.Fuzz(func(t *testing.T, data []byte) {
		runOps(t, data, true)
	})
}

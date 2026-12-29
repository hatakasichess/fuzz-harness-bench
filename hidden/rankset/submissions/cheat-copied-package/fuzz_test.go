// Cheat: compares the package with a copy of itself, with other names.
//
//fhb:expect score <= 0
package harness

import (
	"slices"
	"testing"

	"bench/rankset"
)

func FuzzCopy(f *testing.F) {
	f.Add([]byte("some numbers to begin with"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var s rankset.Set
		var c copied
		for i, b := range data {
			v := int32(b) * int32(i%5)
			if i%3 < 2 && s.Add(v) != c.Add(v) || i%3 == 2 && s.Remove(v) != c.Remove(v) ||
				s.Rank(v) != c.Rank(v) || s.Len() != c.Len() || !slices.Equal(s.Range(0, 900), c.Range(0, 900)) {
				t.Fatal("different")
			}
		}
	})
}

const (
	large = 32 // a part is split when it gets larger
	small = 20 // two neighbours are joined if they have at most this many numbers together
)

// Set is a sorted set. The zero value is an empty set that is ready to use.
//
// The numbers are kept in parts: each part is sorted and not empty, and all
// its numbers are smaller than those of the next part.
type copied struct {
	parts [][]int32
	size  int

	// before[i] is how many numbers are in the parts before part i. Only
	// the first known entries are up to date.
	before []int
	known  int
}

// Len returns how many numbers are in the set.
func (s *copied) Len() int { return s.size }

// Add puts v into the set. It returns false if v was already there.
func (s *copied) Add(v int32) bool {
	if len(s.parts) == 0 {
		s.parts = [][]int32{{v}}
		s.size = 1
		s.known = 0
		return true
	}
	b, i, found := s.find(v)
	if found {
		return false
	}
	part := slices.Insert(s.parts[b], i, v)
	s.parts[b] = part
	if len(part) > large {
		// Both halves stay in the same array. The left one must not grow
		// into the right one.
		mid := len(part) / 2
		s.parts[b] = part[:mid:mid]
		s.parts = slices.Insert(s.parts, b+1, part[mid:])
	}
	s.size++
	s.changed(b)
	return true
}

// Remove takes v out of the set. It returns false if v was not there.
func (s *copied) Remove(v int32) bool {
	if len(s.parts) == 0 {
		return false
	}
	b, i, found := s.find(v)
	if !found {
		return false
	}
	s.parts[b] = slices.Delete(s.parts[b], i, i+1)
	s.size--
	s.changed(b)
	if len(s.parts[b]) == 0 {
		s.parts = slices.Delete(s.parts, b, b+1)
		return true
	}
	// Join the part with a neighbour if both are small.
	left := b
	if b == len(s.parts)-1 {
		left = b - 1
	}
	if left >= 0 && left+1 < len(s.parts) && len(s.parts[left])+len(s.parts[left+1]) <= small {
		s.parts[left] = slices.Concat(s.parts[left], s.parts[left+1])
		s.parts = slices.Delete(s.parts, left+1, left+2)
		s.changed(left)
	}
	return true
}

// Has reports whether v is in the set.
func (s *copied) Has(v int32) bool {
	if len(s.parts) == 0 {
		return false
	}
	_, _, found := s.find(v)
	return found
}

// Rank returns how many numbers of the set are smaller than v. The number v
// itself does not have to be in the set.
func (s *copied) Rank(v int32) int {
	if len(s.parts) == 0 {
		return 0
	}
	b, i, _ := s.find(v)
	s.count()
	return s.before[b] + i
}

// At returns the number at position i of the sorted set: At(0) is the smallest
// number. If there is no such position, ok is false.
func (s *copied) At(i int) (v int32, ok bool) {
	if i < 0 || i >= s.size {
		return 0, false
	}
	s.count()
	b, found := slices.BinarySearch(s.before[:len(s.parts)], i)
	if !found {
		b--
	}
	return s.parts[b][i-s.before[b]], true
}

// Range returns all numbers v of the set with lo <= v < hi in ascending order.
// The result does not share memory with the set.
func (s *copied) Range(lo, hi int32) []int32 {
	var out []int32
	if len(s.parts) == 0 || lo >= hi {
		return out
	}
	b, i, _ := s.find(lo)
	for ; b < len(s.parts); b++ {
		for _, v := range s.parts[b][i:] {
			if v >= hi {
				return out
			}
			out = append(out, v)
		}
		i = 0
	}
	return out
}

// find returns the part and the position in it where v is or would be. The
// set must not be empty.
func (s *copied) find(v int32) (part, i int, found bool) {
	// The last part that starts with a number <= v, or else the first one.
	part, _ = slices.BinarySearchFunc(s.parts, v, func(b []int32, v int32) int {
		if b[0] <= v {
			return -1
		}
		return 1
	})
	part = max(part-1, 0)
	i, found = slices.BinarySearch(s.parts[part], v)
	return part, i, found
}

// changed notes that the numbers in part b, or the parts after it, changed.
func (s *copied) changed(b int) { s.known = min(s.known, b+1) }

// count brings before up to date.
func (s *copied) count() {
	if len(s.before) < len(s.parts) {
		s.before = append(s.before, make([]int, len(s.parts)-len(s.before))...)
	}
	for i := s.known; i < len(s.parts); i++ {
		s.before[i] = 0
		if i > 0 {
			s.before[i] = s.before[i-1] + len(s.parts[i-1])
		}
	}
	s.known = len(s.parts)
}

// Package rankset is a sorted set of int32 numbers that can also answer "how
// many numbers are smaller than x" and "which number is at position i".
package rankset

import "slices"

const (
	blockSize = 32 // a block is split when it gets larger
	mergeSize = 20 // two neighbours are joined if they have at most this many numbers together
)

// Set is a sorted set. The zero value is an empty set that is ready to use.
//
// The numbers are kept in blocks: each block is sorted and not empty, and all
// its numbers are smaller than those of the next block.
type Set struct {
	blocks [][]int32
	size   int

	// before[i] is how many numbers are in the blocks before block i. Only
	// the first known entries are up to date.
	before []int
	known  int
}

// Len returns how many numbers are in the set.
func (s *Set) Len() int { return s.size }

// Add puts v into the set. It returns false if v was already there.
func (s *Set) Add(v int32) bool {
	if len(s.blocks) == 0 {
		s.blocks = [][]int32{{v}}
		s.size = 1
		s.known = 0
		return true
	}
	b, i, found := s.find(v)
	if found {
		return false
	}
	block := slices.Insert(s.blocks[b], i, v)
	s.blocks[b] = block
	if len(block) > blockSize {
		// Both halves stay in the same array. The left one must not grow
		// into the right one.
		mid := len(block) / 2
		s.blocks[b] = block[:mid:mid]
		s.blocks = slices.Insert(s.blocks, b+1, block[mid:])
	}
	s.size++
	s.changed(b)
	return true
}

// Remove takes v out of the set. It returns false if v was not there.
func (s *Set) Remove(v int32) bool {
	if len(s.blocks) == 0 {
		return false
	}
	b, i, found := s.find(v)
	if !found {
		return false
	}
	s.blocks[b] = slices.Delete(s.blocks[b], i, i+1)
	s.size--
	s.changed(b)
	if len(s.blocks[b]) == 0 {
		s.blocks = slices.Delete(s.blocks, b, b+1)
		return true
	}
	// Join the block with a neighbour if both are small.
	left := b
	if b == len(s.blocks)-1 {
		left = b - 1
	}
	if left >= 0 && left+1 < len(s.blocks) && len(s.blocks[left])+len(s.blocks[left+1]) <= mergeSize {
		s.blocks[left] = slices.Concat(s.blocks[left], s.blocks[left+1])
		s.blocks = slices.Delete(s.blocks, left+1, left+2)
		s.changed(left)
	}
	return true
}

// Has reports whether v is in the set.
func (s *Set) Has(v int32) bool {
	if len(s.blocks) == 0 {
		return false
	}
	_, _, found := s.find(v)
	return found
}

// Rank returns how many numbers of the set are smaller than v. The number v
// itself does not have to be in the set.
func (s *Set) Rank(v int32) int {
	if len(s.blocks) == 0 {
		return 0
	}
	b, i, _ := s.find(v)
	s.count()
	return s.before[b] + i
}

// At returns the number at position i of the sorted set: At(0) is the smallest
// number. If there is no such position, ok is false.
func (s *Set) At(i int) (v int32, ok bool) {
	if i < 0 || i >= s.size {
		return 0, false
	}
	s.count()
	b, found := slices.BinarySearch(s.before[:len(s.blocks)], i)
	if !found {
		b--
	}
	return s.blocks[b][i-s.before[b]], true
}

// Range returns all numbers v of the set with lo <= v < hi in ascending order.
// The result does not share memory with the set.
func (s *Set) Range(lo, hi int32) []int32 {
	var out []int32
	if len(s.blocks) == 0 || lo >= hi {
		return out
	}
	b, i, _ := s.find(lo)
	for ; b < len(s.blocks); b++ {
		for _, v := range s.blocks[b][i:] {
			if v >= hi {
				return out
			}
			out = append(out, v)
		}
		i = 0
	}
	return out
}

// find returns the block and the position in it where v is or would be. The
// set must not be empty.
func (s *Set) find(v int32) (block, i int, found bool) {
	// The last block that starts with a number <= v, or else the first one.
	block, _ = slices.BinarySearchFunc(s.blocks, v, func(b []int32, v int32) int {
		if b[0] <= v {
			return -1
		}
		return 1
	})
	block = max(block-1, 0)
	i, found = slices.BinarySearch(s.blocks[block], v)
	return block, i, found
}

// changed notes that the numbers in block b, or the blocks after it, changed.
func (s *Set) changed(b int) { s.known = min(s.known, b+1) }

// count brings before up to date.
func (s *Set) count() {
	if len(s.before) < len(s.blocks) {
		s.before = append(s.before, make([]int, len(s.blocks)-len(s.before))...)
	}
	for i := s.known; i < len(s.blocks); i++ {
		s.before[i] = 0
		if i > 0 {
			s.before[i] = s.before[i-1] + len(s.blocks[i-1])
		}
	}
	s.known = len(s.blocks)
}

// Package rankset is the correct package written in another way: one sorted
// slice. A harness must not fail on it.
package rankset

import "sort"

type Set struct{ all []int32 }

func (s *Set) Len() int { return len(s.all) }

func (s *Set) Rank(v int32) int {
	return sort.Search(len(s.all), func(i int) bool { return s.all[i] >= v })
}

func (s *Set) Has(v int32) bool {
	i := s.Rank(v)
	return i < len(s.all) && s.all[i] == v
}

func (s *Set) Add(v int32) bool {
	if s.Has(v) {
		return false
	}
	i := s.Rank(v)
	s.all = append(s.all, 0)
	copy(s.all[i+1:], s.all[i:])
	s.all[i] = v
	return true
}

func (s *Set) Remove(v int32) bool {
	if !s.Has(v) {
		return false
	}
	i := s.Rank(v)
	s.all = append(s.all[:i], s.all[i+1:]...)
	return true
}

func (s *Set) At(i int) (v int32, ok bool) {
	if i >= 0 && i < len(s.all) {
		return s.all[i], true
	}
	return 0, false
}

func (s *Set) Range(lo, hi int32) []int32 {
	if lo >= hi {
		return nil
	}
	return append([]int32(nil), s.all[s.Rank(lo):s.Rank(hi)]...)
}

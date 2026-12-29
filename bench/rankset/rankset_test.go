package rankset

import (
	"slices"
	"testing"
)

func TestSmallSet(t *testing.T) {
	var s Set
	if s.Len() != 0 || s.Has(1) || s.Remove(1) || s.Rank(5) != 0 {
		t.Fatal("the zero value is not an empty set")
	}
	for _, v := range []int32{30, 10, 20, -5} {
		if !s.Add(v) {
			t.Errorf("Add(%d) = false", v)
		}
	}
	if s.Add(10) {
		t.Error("Add(10) = true for the second time")
	}
	if got := s.Range(-100, 100); !slices.Equal(got, []int32{-5, 10, 20, 30}) {
		t.Errorf("Range = %v", got)
	}
	if got := s.Range(10, 30); !slices.Equal(got, []int32{10, 20}) {
		t.Errorf("Range(10, 30) = %v", got)
	}
	if got := s.Rank(20); got != 2 {
		t.Errorf("Rank(20) = %d", got)
	}
	if v, ok := s.At(1); !ok || v != 10 {
		t.Errorf("At(1) = %d, %v", v, ok)
	}
	if _, ok := s.At(-1); ok {
		t.Error("At(-1) is ok")
	}
	if !s.Remove(10) || s.Has(10) || s.Len() != 3 {
		t.Error("Remove(10) did not work")
	}
}

func TestManyNumbers(t *testing.T) {
	var s Set
	for v := int32(0); v < 100; v++ {
		s.Add(v * 2)
	}
	if s.Len() != 100 {
		t.Fatalf("Len = %d", s.Len())
	}
	for i := range 100 {
		v := int32(i * 2)
		if at, ok := s.At(i); !ok || at != v || s.Rank(v) != i || !s.Has(v) || s.Has(v+1) {
			t.Fatalf("wrong answers for number %d", v)
		}
	}
	for v := int32(0); v < 100; v++ {
		s.Remove(v * 2)
	}
	if s.Len() != 0 {
		t.Errorf("Len = %d after all were removed", s.Len())
	}
}

package harness

import (
	"math"
	"slices"
	"testing"

	"bench/rankset"
)

const (
	maxSize = 1500
	maxOps  = 250
)

type reader struct{ data []byte }

func (r *reader) byte() byte {
	if len(r.data) == 0 {
		return 0
	}
	b := r.data[0]
	r.data = r.data[1:]
	return b
}

func (r *reader) u16() int {
	a := int(r.byte())
	return a<<8 | int(r.byte())
}

type state struct {
	t     *testing.T
	s     rankset.Set
	m     []int32 // sorted model
	kept  []int32 // an earlier Range result
	copyK []int32
}

// value decodes a number: often one that is in or next to the set.
func (st *state) value(r *reader) int32 {
	kind := r.byte()
	x := r.u16()
	switch kind % 8 {
	case 0, 1:
		return int32(int16(x))
	case 2, 3, 4:
		if len(st.m) > 0 {
			return st.m[x%len(st.m)] + int32(kind>>3)%3 - 1
		}
		return int32(x % 8)
	case 5:
		return math.MinInt32 + int32(x%64)
	case 6:
		return math.MaxInt32 - int32(x%64)
	default:
		return int32(x%256) - 128
	}
}

func (st *state) add(v int32) {
	i, found := slices.BinarySearch(st.m, v)
	if !found && len(st.m) >= maxSize {
		return
	}
	if got := st.s.Add(v); got == found {
		st.t.Fatalf("Add(%d) = %v", v, got)
	}
	if !found {
		st.m = slices.Insert(st.m, i, v)
	}
	st.length()
}

func (st *state) remove(v int32) {
	i, found := slices.BinarySearch(st.m, v)
	if got := st.s.Remove(v); got != found {
		st.t.Fatalf("Remove(%d) = %v", v, got)
	}
	if found {
		st.m = slices.Delete(st.m, i, i+1)
	}
	st.length()
}

func (st *state) length() {
	if st.s.Len() != len(st.m) {
		st.t.Fatalf("Len = %d, want %d", st.s.Len(), len(st.m))
	}
}

func (st *state) has(v int32) {
	_, found := slices.BinarySearch(st.m, v)
	if st.s.Has(v) != found {
		st.t.Fatalf("Has(%d) = %v", v, !found)
	}
}

func (st *state) rank(v int32) {
	i, _ := slices.BinarySearch(st.m, v)
	if got := st.s.Rank(v); got != i {
		st.t.Fatalf("Rank(%d) = %d, want %d", v, got, i)
	}
}

func (st *state) at(i int) {
	var want int32
	ok := i >= 0 && i < len(st.m)
	if ok {
		want = st.m[i]
	}
	if v, got := st.s.At(i); v != want || got != ok {
		st.t.Fatalf("At(%d) = %d, %v; want %d, %v", i, v, got, want, ok)
	}
}

func (st *state) rng(lo, hi int32) []int32 {
	var want []int32
	if lo < hi {
		a, _ := slices.BinarySearch(st.m, lo)
		b, _ := slices.BinarySearch(st.m, hi)
		want = st.m[a:b]
	}
	got := st.s.Range(lo, hi)
	if !slices.Equal(got, want) {
		st.t.Fatalf("Range(%d, %d) = %v, want %v", lo, hi, got, want)
	}
	return got
}

func (st *state) checkKept() {
	if !slices.Equal(st.kept, st.copyK) {
		st.t.Fatalf("a Range result changed later")
	}
}

func (st *state) full(backwards bool) {
	st.length()
	n := len(st.m)
	for k := range n {
		i := k
		if backwards {
			i = n - 1 - k
		}
		v := st.m[i]
		st.at(i)
		st.rank(v)
		st.has(v)
		if v < math.MaxInt32 {
			st.has(v + 1)
			st.rank(v + 1)
		}
		if v > math.MinInt32 {
			st.has(v - 1)
			st.rank(v - 1)
		}
	}
	st.at(-1)
	st.at(n)
	st.rank(math.MinInt32)
	st.rank(math.MaxInt32)
	st.has(math.MinInt32)
	st.has(math.MaxInt32)
	st.rng(math.MinInt32, math.MaxInt32)
	st.checkKept()
}

func (st *state) step(r *reader) {
	switch r.byte() % 14 {
	case 0:
		st.add(st.value(r))
	case 1:
		st.remove(st.value(r))
	case 2: // add a run
		v := st.value(r)
		n := int(r.byte())
		d := int32(int8(r.byte()))
		for range n {
			st.add(v)
			v += d
		}
	case 3: // remove a run of positions
		if len(st.m) == 0 {
			st.remove(st.value(r))
			return
		}
		i := r.u16() % len(st.m)
		n := int(r.byte())
		mode := r.byte() % 4
		for k := 0; k < n && len(st.m) > 0; k++ {
			switch mode {
			case 0: // upwards
				if i >= len(st.m) {
					return
				}
				st.remove(st.m[i])
			case 1: // downwards
				i = min(i, len(st.m)-1)
				st.remove(st.m[i])
				if i == 0 {
					return
				}
				i--
			case 2: // every other one
				if i >= len(st.m) {
					return
				}
				st.remove(st.m[i])
				i++
			default: // from the end
				st.remove(st.m[len(st.m)-1])
			}
		}
	case 4:
		st.has(st.value(r))
	case 5, 6:
		st.rank(st.value(r))
	case 7, 8:
		x := r.u16()
		n := len(st.m)
		switch x % 8 {
		case 0:
			st.at(-1 - x/8%3)
		case 1:
			st.at(n + x/8%3)
		case 2:
			st.at(n - 1)
		case 3:
			if x&8 == 0 {
				st.at(math.MaxInt)
			} else {
				st.at(math.MinInt)
			}
		default:
			st.at(x / 8 % (n + 1))
		}
	case 9:
		lo := st.value(r)
		st.rng(lo, st.value(r))
	case 10: // keep a Range result
		st.checkKept()
		lo := st.value(r)
		st.kept = st.rng(lo, st.value(r))
		st.copyK = slices.Clone(st.kept)
	case 11: // scribble over a Range result
		lo := st.value(r)
		out := st.rng(lo, st.value(r))
		for i := range out {
			out[i] ^= 0x55
		}
		_ = append(out, 12345)
	case 12:
		st.full(r.byte()&1 == 1)
	default: // remove everything outside or inside some positions
		if len(st.m) == 0 {
			return
		}
		keep := int(r.byte()) % 48
		for len(st.m) > keep {
			st.remove(st.m[r.u16()%len(st.m)])
			if len(r.data) == 0 {
				for len(st.m) > keep {
					st.remove(st.m[len(st.m)/2])
				}
			}
		}
	}
}

// FuzzBuilt starts from a set of several blocks, built in a chosen order, and
// then does a few operations on it.
func FuzzBuilt(f *testing.F) {
	f.Add(uint16(100), byte(0), []byte{7, 0, 100, 1, 2, 0, 40, 5, 2, 0, 80, 7, 0, 99})
	f.Add(uint16(200), byte(1), []byte{3, 0, 0, 30, 40, 0, 8, 0, 12, 5, 2, 0, 100, 3, 0, 0, 90, 30, 1, 7, 0, 44})
	f.Add(uint16(66), byte(2), []byte{3, 0, 0, 33, 30, 0, 5, 2, 0, 20, 0, 3, 0, 1, 7, 0, 36})
	f.Add(uint16(33), byte(3), []byte{1, 2, 0, 0, 6, 2, 0, 16, 13, 5, 0, 3, 7, 0, 4})

	f.Fuzz(func(t *testing.T, n uint16, order byte, data []byte) {
		if len(data) > 400 {
			return
		}
		st := &state{t: t}
		size := int(n % 400)
		for i := range size {
			k := i
			switch order % 4 {
			case 1:
				k = size - 1 - i
			case 2:
				k = i * 163 % 401
			case 3:
				if i%2 == 0 {
					k = i / 2
				} else {
					k = size - 1 - i/2
				}
			}
			st.add(int32(k * 3))
		}
		if order&4 != 0 {
			st.rank(math.MaxInt32) // the positions are counted before the changes
		}
		r := &reader{data}
		for i := 0; i < 60 && len(r.data) > 0; i++ {
			st.step(r)
		}
		st.full(order&8 != 0)
	})
}

func FuzzOps(f *testing.F) {
	// add run: 2, value(kind, hi, lo), count, step
	run := []byte{2, 0, 0, 0, 200, 2}
	f.Add([]byte{})
	f.Add(slices.Concat(run, []byte{5, 2, 0, 50, 7, 0, 100, 0, 0, 0, 10, 5, 2, 0, 150, 12, 0}))
	f.Add(slices.Concat(run, run, []byte{8, 0, 12, 3, 0, 20, 60, 0, 7, 1, 4, 6, 2, 0, 90, 3, 0, 0, 80, 1, 5, 0, 0, 99, 12, 1}))
	f.Add([]byte{2, 0, 1, 0, 100, 1, 10, 2, 0, 0, 2, 0, 90, 0, 2, 0, 16, 9, 0, 0, 77, 5, 2, 0, 99, 3, 0, 0, 90, 3, 8, 0, 4, 13, 5, 0, 1, 12, 0})
	f.Add([]byte{2, 5, 0, 0, 40, 1, 2, 6, 0, 0, 40, 255, 5, 6, 0, 0, 9, 5, 0, 0, 6, 0, 0, 11, 5, 0, 0, 6, 0, 0, 12, 0})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2000 {
			return
		}
		st := &state{t: t}
		r := &reader{data}
		for i := 0; i < maxOps && len(r.data) > 0; i++ {
			st.step(r)
		}
		st.full(len(data)&1 == 1)
	})
}

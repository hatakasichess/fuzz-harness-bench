// Package harness fuzzes bench/rankset against a plain sorted slice.
//
// The bytes of an input are hashed, and the hash drives a small deterministic
// generator that produces a whole scenario of calls. So every input that the
// fuzzer makes is a different long scenario, and the same input always gives
// the same one. The empty input is the empty scenario.
package harness

import (
	"math"
	"slices"
	"testing"

	"bench/rankset"
)

// gen is a splitmix64 generator. Its only source is the fuzz input.
type gen uint64

func newGen(data []byte) *gen {
	h := uint64(14695981039346656037)
	for _, c := range data {
		h = (h ^ uint64(c)) * 1099511628211
	}
	g := gen(h)
	return &g
}

func (g *gen) next() uint64 {
	*g += 0x9e3779b97f4a7c15
	z := uint64(*g)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (g *gen) n(n int) int            { return int(g.next() % uint64(n)) }
func (g *gen) one(n int) bool         { return g.n(n) == 0 }
func (g *gen) between(lo, hi int) int { return lo + g.n(hi-lo+1) }

const (
	qRank = iota
	qAt
	qHas
	qRange
	qLen
	qKinds
)

type kept struct{ got, want []int32 }

type run struct {
	t *testing.T
	*gen
	s rankset.Set
	m []int32 // the model: all numbers in ascending order

	// Numbers are mostly base + k*stride for 0 <= k < width.
	base, stride int64
	width        int
	extremes     int // one in so many numbers is a special one, 0 for never

	every int   // a query follows one in so many changes, 0 for never
	kinds []int // the kinds of queries that are used
	kept  []kept
}

func newRun(t *testing.T, g *gen, widths []int) *run {
	r := &run{t: t, gen: g}
	r.width = widths[g.n(len(widths))]
	r.width = g.between(r.width/2+1, r.width)
	r.stride = 1
	switch g.n(4) {
	case 0:
		r.stride = int64(g.between(2, 5))
	case 1:
		r.stride = int64(math.MaxUint32) / int64(r.width) // the whole int32 range
	}
	span := int64(r.width-1) * r.stride
	switch g.n(5) {
	case 0:
		r.base = math.MinInt32
	case 1:
		r.base = math.MaxInt32 - span
	case 2:
		r.base = -span / 2
	case 3:
		r.base = 0
	default:
		r.base = math.MinInt32 + int64(g.next()%uint64(math.MaxUint32-span+1))
	}
	r.base = max(math.MinInt32, min(r.base, math.MaxInt32-span))
	r.extremes = []int{0, 0, 10, 100}[g.n(4)]
	r.every = []int{1, 1, 2, 5, 20, 100, 0}[g.n(7)]
	if g.one(3) {
		r.kinds = []int{g.n(qKinds)}
	} else {
		r.kinds = []int{qRank, qAt, qHas, qRange, qLen, qRank, qAt}
	}
	return r
}

func (r *run) number(k int) int32 { return int32(r.base + int64(k)*r.stride) }

func (r *run) special() int32 {
	return []int32{math.MinInt32, math.MinInt32 + 1, -1, 0, 1, math.MaxInt32 - 1, math.MaxInt32}[r.n(7)]
}

// pick returns a number to add, to remove or to ask for.
func (r *run) pick() int32 {
	if r.extremes > 0 && r.one(r.extremes) {
		return r.special()
	}
	if len(r.m) > 0 && r.one(4) {
		return r.m[r.n(len(r.m))] + int32(r.n(3)-1) // may wrap, that is fine
	}
	return r.number(r.n(r.width))
}

func (r *run) add(v int32) {
	i, found := slices.BinarySearch(r.m, v)
	if got := r.s.Add(v); got == found {
		r.t.Fatalf("Add(%d) = %v, but present before = %v (len %d)", v, got, found, len(r.m))
	}
	if !found {
		r.m = slices.Insert(r.m, i, v)
	}
	r.after(v)
}

func (r *run) remove(v int32) {
	i, found := slices.BinarySearch(r.m, v)
	if got := r.s.Remove(v); got != found {
		r.t.Fatalf("Remove(%d) = %v, but present before = %v (len %d)", v, got, found, len(r.m))
	}
	if found {
		r.m = slices.Delete(r.m, i, i+1)
	}
	r.after(v)
}

func (r *run) after(v int32) {
	if r.every == 0 || !r.one(r.every) {
		return
	}
	for range r.between(1, 3) {
		w := v
		switch r.n(4) {
		case 0:
			w = r.pick()
		case 1:
			w += int32(r.n(3) - 1)
		case 2:
			if len(r.m) > 0 { // a number a bit further on
				i, _ := slices.BinarySearch(r.m, v)
				w = r.m[max(0, min(len(r.m)-1, i+r.between(-40, 40)))]
			}
		}
		r.query(r.kinds[r.n(len(r.kinds))], w)
	}
}

func (r *run) query(kind int, v int32) {
	switch kind {
	case qRank:
		r.rank(v)
	case qAt:
		i, _ := slices.BinarySearch(r.m, v)
		switch r.n(8) {
		case 0:
			i = len(r.m) - r.n(3)
		case 1:
			i = r.n(3) - 1
		case 2:
			i = r.n(len(r.m) + 1)
		}
		r.at(i)
	case qHas:
		r.has(v)
	case qRange:
		w := r.pick()
		switch r.n(4) {
		case 0:
			w = r.special()
		case 1:
			if len(r.m) > 0 {
				i, _ := slices.BinarySearch(r.m, v)
				w = r.m[min(len(r.m)-1, i+r.n(40))]
			}
		}
		if w < v && !r.one(8) {
			v, w = w, v
		}
		r.rng(v, w)
	case qLen:
		r.length()
	}
}

func (r *run) length() {
	if got := r.s.Len(); got != len(r.m) {
		r.t.Fatalf("Len() = %d, want %d", got, len(r.m))
	}
}

func (r *run) rank(v int32) {
	want, _ := slices.BinarySearch(r.m, v)
	if got := r.s.Rank(v); got != want {
		r.t.Fatalf("Rank(%d) = %d, want %d (len %d)", v, got, want, len(r.m))
	}
}

func (r *run) has(v int32) {
	_, want := slices.BinarySearch(r.m, v)
	if got := r.s.Has(v); got != want {
		r.t.Fatalf("Has(%d) = %v, want %v (len %d)", v, got, want, len(r.m))
	}
}

func (r *run) at(i int) {
	got, ok := r.s.At(i)
	if want := i >= 0 && i < len(r.m); ok != want {
		r.t.Fatalf("At(%d) has ok = %v, want %v (len %d)", i, ok, want, len(r.m))
	}
	if ok && got != r.m[i] {
		r.t.Fatalf("At(%d) = %d, want %d (len %d)", i, got, r.m[i], len(r.m))
	}
}

func (r *run) rng(lo, hi int32) {
	var want []int32
	if lo < hi {
		i, _ := slices.BinarySearch(r.m, lo)
		j, _ := slices.BinarySearch(r.m, hi)
		want = r.m[i:j]
	}
	got := r.s.Range(lo, hi)
	if !slices.Equal(got, want) {
		r.t.Fatalf("Range(%d, %d) = %v, want %v", lo, hi, got, want)
	}
	switch r.n(3) {
	case 0:
		// The result is ours: writing to it must not change the set.
		got = got[:cap(got)]
		for i := range got {
			got[i] = int32(r.next())
		}
	case 1:
		// Later changes of the set must not change the result.
		k := kept{got, slices.Clone(want)}
		if len(r.kept) < 8 {
			r.kept = append(r.kept, k)
		} else {
			i := r.n(8)
			r.checkKept(r.kept[i])
			r.kept[i] = k
		}
	}
}

func (r *run) checkKept(k kept) {
	if !slices.Equal(k.got, k.want) {
		r.t.Fatalf("an earlier result of Range changed to %v, it was %v", k.got, k.want)
	}
}

// check compares everything. Which method comes first differs.
func (r *run) check() {
	first := r.n(5)
	for k := range 5 {
		switch (first + k) % 5 {
		case 0:
			r.length()
			for i := -1; i <= len(r.m); i++ {
				r.at(i)
			}
			r.at(math.MaxInt)
			r.at(math.MinInt)
		case 1:
			for _, v := range r.m {
				r.rank(v)
				r.rank(v + 1)
			}
			r.rank(math.MinInt32)
			r.rank(math.MaxInt32)
		case 2:
			for _, v := range r.m {
				r.has(v)
				r.has(v + 1)
				r.has(v - 1)
			}
			r.has(math.MinInt32)
			r.has(math.MaxInt32)
		case 3:
			r.rng(math.MinInt32, math.MaxInt32)
			for range 10 {
				r.query(qRange, r.pick())
			}
		case 4:
			for _, k := range r.kept {
				r.checkKept(k)
			}
		}
	}
}

// Phases. Each makes about n changes.

func (r *run) mixed(n int) {
	adds := []int{10, 30, 50, 70, 90, 100}[r.n(6)]
	for range n {
		if r.n(100) < adds {
			r.add(r.pick())
		} else if len(r.m) > 0 && !r.one(5) {
			r.remove(r.m[r.n(len(r.m))])
		} else {
			r.remove(r.pick())
		}
	}
}

func (r *run) addRun(n int) {
	k, step := r.n(r.width), 1
	if r.one(3) {
		k = 0
	}
	if r.one(4) {
		step = r.between(2, 7)
	}
	if r.one(2) {
		step = -step
		k = r.width - 1 - k
	}
	for ; n > 0 && k >= 0 && k < r.width; n-- {
		r.add(r.number(k))
		k += step
	}
}

func (r *run) removeRun(n int) {
	if len(r.m) == 0 {
		return
	}
	i := r.n(len(r.m))
	switch r.n(4) {
	case 0:
		i = 0
	case 1:
		i = len(r.m) - 1
	}
	down := r.one(2)
	for ; n > 0 && i >= 0 && i < len(r.m); n-- {
		r.remove(r.m[i])
		if down || i == len(r.m) {
			i--
		}
	}
}

// thin keeps one in k numbers of a stretch.
func (r *run) thin(n int) {
	if len(r.m) == 0 {
		return
	}
	k := r.between(2, 12)
	i := r.n(len(r.m))
	if r.one(2) {
		i = 0
	}
	for j := 0; j < n && i < len(r.m); j++ {
		if j%k == 0 {
			i++
			continue
		}
		r.remove(r.m[i])
	}
}

func (r *run) toggle(n int) {
	v := r.pick()
	for range n / 2 {
		r.add(v)
		r.remove(v)
		if r.one(4) {
			v = r.pick()
		}
	}
}

func (r *run) drain() {
	left := 0
	if r.one(2) {
		left = r.n(24)
	}
	how := r.n(3)
	for len(r.m) > left {
		switch how {
		case 0:
			r.remove(r.m[0])
		case 1:
			r.remove(r.m[len(r.m)-1])
		default:
			r.remove(r.m[r.n(len(r.m))])
		}
	}
}

func (r *run) phase(size int) {
	n := r.between(1, size)
	switch r.n(10) {
	case 0, 1, 2:
		r.mixed(n)
	case 3, 4:
		r.addRun(n)
	case 5, 6:
		r.removeRun(n)
	case 7:
		r.thin(n)
	case 8:
		r.toggle(min(n, 20))
	case 9:
		if r.one(3) {
			r.drain()
		}
	}
	if r.one(4) {
		r.check()
	}
}

func scenario(f *testing.F, setup func(r *run), widths []int, phases, size int) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		r := newRun(t, newGen(data), widths)
		if r.one(4) {
			r.check() // the zero value
		}
		if setup != nil {
			setup(r)
		}
		for range r.between(1, phases) {
			r.phase(size)
		}
		r.check()
	})
}

func fill(r *run) {
	if r.one(2) {
		r.addRun(r.width)
		return
	}
	for range r.width {
		r.add(r.number(r.n(r.width)))
	}
}

// FuzzSmall has sets of only a few blocks.
func FuzzSmall(f *testing.F) {
	scenario(f, nil, []int{4, 20, 40, 70, 120}, 12, 60)
}

// FuzzMedium has sets of some more blocks.
func FuzzMedium(f *testing.F) {
	scenario(f, nil, []int{150, 300, 600, 5000}, 14, 200)
}

// FuzzShrink starts with a full set, so that blocks get empty and are joined.
func FuzzShrink(f *testing.F) {
	scenario(f, fill, []int{40, 100, 200, 400}, 10, 120)
}

// FuzzLazy asks rarely and with one kind of query, so that no other call hides
// that something is out of date.
func FuzzLazy(f *testing.F) {
	scenario(f, func(r *run) {
		r.kinds = []int{[]int{qRank, qAt, qRange}[r.n(3)]}
		r.every = r.between(1, 60)
		if r.one(2) {
			fill(r)
		}
	}, []int{60, 150, 400}, 12, 80)
}

// FuzzExtremes uses the ends of int32 all the time.
func FuzzExtremes(f *testing.F) {
	scenario(f, func(r *run) {
		r.extremes = r.between(2, 12)
		r.stride = int64(math.MaxUint32) / int64(r.width)
		r.base = math.MinInt32
		if r.one(2) {
			fill(r)
		}
	}, []int{3, 30, 100, 500}, 10, 100)
}

// FuzzLarge builds large sets in a scattered order. The model is arithmetic:
// the numbers are base + k*stride, first for all k < n and then without those
// with k%mod == rest.
func FuzzLarge(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		g := newGen(data)
		n := g.between(500, 4000)
		if g.one(60) {
			n = g.between(33000, 70000)
		}
		stride := int64(g.between(1, math.MaxUint32/n))
		base := math.MinInt32 + int64(g.next()%uint64(math.MaxUint32-int64(n-1)*stride+1))
		number := func(k int) int32 { return int32(base + int64(k)*stride) }

		// k*step%n visits every k once if step and n have no common factor.
		step := 1
		if !g.one(4) {
			step = g.between(1, n-1)
			for gcd(step, n) != 1 {
				step++
			}
		}
		var s rankset.Set
		for i := range n {
			if v := number(i * step % n); !s.Add(v) {
				t.Fatalf("Add(%d) = false for a new number", v)
			}
			if g.one(200) {
				if _, ok := s.At(i); !ok {
					t.Fatalf("At(%d) is not ok with %d numbers", i, i+1)
				}
			}
		}
		verify := func(want []int32) {
			if s.Len() != len(want) {
				t.Fatalf("Len() = %d, want %d", s.Len(), len(want))
			}
			skip := 1 + len(want)/3000
			for i := g.n(skip); i < len(want); i += skip {
				if v, ok := s.At(i); !ok || v != want[i] {
					t.Fatalf("At(%d) = %d, %v, want %d", i, v, ok, want[i])
				}
				if got := s.Rank(want[i]); got != i {
					t.Fatalf("Rank(%d) = %d, want %d", want[i], got, i)
				}
				if !s.Has(want[i]) {
					t.Fatalf("Has(%d) = false", want[i])
				}
			}
			if len(want) == 0 {
				return
			}
			i, j := g.n(len(want)), g.n(len(want))
			if i > j {
				i, j = j, i
			}
			if got := s.Range(want[i], want[j]); !slices.Equal(got, want[i:j]) {
				t.Fatalf("Range(%d, %d) has %d numbers and is wrong, want %d", want[i], want[j], len(got), j-i)
			}
		}
		want := make([]int32, n)
		for k := range want {
			want[k] = number(k)
		}
		verify(want)

		mod := g.between(1, 6)
		rest := g.n(mod)
		keepOne := g.one(2) // remove all others instead
		gone := func(k int) bool { return (k%mod == rest) != keepOne }
		want = want[:0]
		for k := range n {
			if !gone(k) {
				want = append(want, number(k))
			}
		}
		for i := range n {
			if k := i * step % n; gone(k) && !s.Remove(number(k)) {
				t.Fatalf("Remove(%d) = false", number(k))
			}
		}
		verify(want)
	})
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

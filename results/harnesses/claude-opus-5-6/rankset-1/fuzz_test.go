// Package harness fuzzes bench/rankset against a plain sorted slice.
//
// The fuzzer's bytes are hashed into the seed of a small deterministic
// generator, which then produces a whole scenario: a universe of numbers,
// phases of insertions and removals, and queries in between. The same input
// always gives the same scenario. An input without a non-zero byte is the empty
// scenario; it is the only seed, so that every real scenario is made by the
// fuzzer.
package harness

import (
	"math"
	"sort"
	"testing"

	"bench/rankset"
)

// ---- deterministic generator ----

type gen struct{ x uint64 }

func (g *gen) next() uint64 {
	g.x += 0x9e3779b97f4a7c15
	z := g.x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// n returns a number in [0, max).
func (g *gen) n(max int) int { return int(g.next() % uint64(max)) }

func newGen(data []byte) (*gen, bool) {
	h := uint64(14695981039346656037)
	empty := true
	for _, c := range data {
		h = (h ^ uint64(c)) * 1099511628211
		if c != 0 {
			empty = false
		}
	}
	return &gen{h}, !empty
}

func clamp(v int64) int32 {
	return int32(min(max(v, math.MinInt32), math.MaxInt32))
}

// ---- model ----

type model []int32 // ascending, no duplicates

func (m model) rank(v int32) int {
	return sort.Search(len(m), func(i int) bool { return m[i] >= v })
}

func (m model) has(v int32) bool {
	i := m.rank(v)
	return i < len(m) && m[i] == v
}

func same(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- scenario ----

type held struct{ got, want []int32 }

type run struct {
	t *testing.T
	g *gen
	s rankset.Set
	m model

	mode   int // kind of universe
	base   int64
	width  int
	stride int64

	queryOneIn int // a query follows one in so many changes, 0 is never
	held       []held
}

func newRun(t *testing.T, g *gen, maxWidth int) *run {
	r := &run{t: t, g: g}
	r.mode = g.n(6)
	r.width = 8 + g.n(maxWidth)
	r.stride = []int64{1, 1, 2, 3, 1000}[g.n(5)]
	span := int64(r.width) * r.stride
	r.base = []int64{0, -span / 2, math.MinInt32, math.MaxInt32 - span + r.stride, int64(int32(g.next()))}[g.n(5)]
	r.queryOneIn = []int{0, 1, 2, 5, 20, 80}[g.n(6)]
	return r
}

// value returns some number of the universe.
func (r *run) value() int32 {
	g := r.g
	switch r.mode {
	case 0:
		return int32(g.next())
	case 1: // close to the ends and to zero
		d := int64(g.n(r.width))
		switch g.n(4) {
		case 0:
			return clamp(math.MinInt32 + d)
		case 1:
			return clamp(math.MaxInt32 - d)
		case 2:
			return clamp(-d)
		}
		return clamp(d)
	}
	return clamp(r.base + int64(g.n(r.width))*r.stride)
}

// probe returns a number that is interesting to ask for.
func (r *run) probe() int32 {
	g := r.g
	k := g.n(16)
	switch {
	case k == 0:
		return math.MinInt32
	case k == 1:
		return math.MaxInt32
	case k < 5 || len(r.m) == 0:
		return r.value()
	}
	return clamp(int64(r.m[g.n(len(r.m))]) + int64(g.n(3)) - 1)
}

func (r *run) add(v int32) {
	i := r.m.rank(v)
	want := i == len(r.m) || r.m[i] != v
	if got := r.s.Add(v); got != want {
		r.t.Fatalf("Add(%d) = %v, want %v", v, got, want)
	}
	if want {
		r.m = append(r.m, 0)
		copy(r.m[i+1:], r.m[i:])
		r.m[i] = v
	}
	r.after()
}

func (r *run) remove(v int32) {
	i := r.m.rank(v)
	want := i < len(r.m) && r.m[i] == v
	if got := r.s.Remove(v); got != want {
		r.t.Fatalf("Remove(%d) = %v, want %v", v, got, want)
	}
	if want {
		r.m = append(r.m[:i], r.m[i+1:]...)
	}
	r.after()
}

func (r *run) after() {
	r.checkLen()
	if r.queryOneIn > 0 && r.g.n(r.queryOneIn) == 0 {
		r.query()
	}
}

func (r *run) checkLen() {
	if got := r.s.Len(); got != len(r.m) {
		r.t.Fatalf("Len = %d, want %d", got, len(r.m))
	}
}

func (r *run) checkRank(v int32) {
	if got, want := r.s.Rank(v), r.m.rank(v); got != want {
		r.t.Fatalf("Rank(%d) = %d, want %d", v, got, want)
	}
}

func (r *run) checkHas(v int32) {
	if got, want := r.s.Has(v), r.m.has(v); got != want {
		r.t.Fatalf("Has(%d) = %v, want %v", v, got, want)
	}
}

func (r *run) checkAt(i int) {
	v, ok := r.s.At(i)
	if want := i >= 0 && i < len(r.m); ok != want {
		r.t.Fatalf("At(%d) is ok: %v, want %v (Len %d)", i, ok, want, len(r.m))
	}
	if ok && v != r.m[i] {
		r.t.Fatalf("At(%d) = %d, want %d", i, v, r.m[i])
	}
}

func (r *run) checkRange(lo, hi int32) {
	var want []int32
	if lo < hi {
		want = r.m[r.m.rank(lo):r.m.rank(hi)]
	}
	got := r.s.Range(lo, hi)
	if !same(got, want) {
		r.t.Fatalf("Range(%d, %d) = %v, want %v", lo, hi, got, want)
	}
	// The result is ours: the set must not notice what we write to it, and
	// it must not change when the set does.
	if r.g.n(2) == 0 {
		got = got[:cap(got)]
		for i := range got {
			got[i] = int32(r.g.next())
		}
	} else if len(got) > 0 && len(r.held) < 6 {
		r.held = append(r.held, held{got, append([]int32(nil), want...)})
	}
}

func (r *run) query() {
	g := r.g
	switch g.n(8) {
	case 0, 1:
		r.checkRank(r.probe())
	case 2, 3:
		n := len(r.m)
		switch g.n(12) {
		case 0:
			r.checkAt([]int{-1, math.MinInt, math.MaxInt, n + 1}[g.n(4)])
		case 1:
			r.checkAt(n)
		case 2:
			r.checkAt(n - 1)
		case 3:
			r.checkAt(0)
		default:
			r.checkAt(g.n(n + 1))
		}
	case 4:
		r.checkHas(r.probe())
	case 5:
		r.checkRange(r.probe(), r.probe())
	case 6: // a short range
		lo := r.probe()
		hi := lo
		if n := len(r.m); n > 0 {
			hi = r.m[min(r.m.rank(lo)+g.n(40), n-1)]
		}
		r.checkRange(lo, hi)
	case 7:
		v := r.probe()
		if g.n(2) == 0 {
			v = r.value()
		}
		// Changes that change nothing.
		if r.m.has(v) {
			if r.s.Add(v) {
				r.t.Fatalf("Add(%d) = true, but it was there", v)
			}
		} else if r.s.Remove(v) {
			r.t.Fatalf("Remove(%d) = true, but it was not there", v)
		}
		r.checkLen()
	}
}

// checkAll compares everything. The order differs, since a query may hide what
// another one would show.
func (r *run) checkAll() {
	r.checkLen()
	first := r.g.n(4)
	for k := range 4 {
		switch (first + k) % 4 {
		case 0:
			for i := -1; i <= len(r.m); i++ {
				r.checkAt(i)
			}
		case 1:
			for _, v := range r.m {
				r.checkRank(v)
				if v < math.MaxInt32 {
					r.checkRank(v + 1)
				}
			}
			r.checkRank(math.MinInt32)
			r.checkRank(math.MaxInt32)
		case 2:
			for _, v := range r.m {
				r.checkHas(v)
				if v < math.MaxInt32 {
					r.checkHas(v + 1)
				}
			}
			r.checkHas(math.MinInt32)
			r.checkHas(math.MaxInt32)
		case 3:
			r.checkRange(math.MinInt32, math.MaxInt32)
			r.checkRange(r.probe(), r.probe())
		}
	}
	for _, h := range r.held {
		if !same(h.got, h.want) {
			r.t.Fatalf("a result of Range changed later: %v, want %v", h.got, h.want)
		}
	}
}

// phase makes up to about size changes of one kind.
func (r *run) phase(size, maxLen int) {
	g := r.g
	n := 1 + g.n(size)
	kind := g.n(12)
	if len(r.m) == 0 {
		kind = g.n(5)
	} else if len(r.m) > maxLen {
		kind = 6 + g.n(5)
	}
	switch kind {
	case 0, 1, 2: // anywhere
		for range n {
			r.add(r.value())
		}
	case 3, 4: // up or down
		v, step := int64(r.value()), int64(1+g.n(3))*r.stride
		if kind == 4 {
			step = -step
		}
		for range n {
			if v < math.MinInt32 || v > math.MaxInt32 {
				break
			}
			r.add(int32(v))
			v += step
		}
	case 5: // close to a number that is there
		c := int64(r.m[g.n(len(r.m))])
		for range n {
			r.add(clamp(c + int64(g.n(2*n+1)-n)))
		}
	case 6, 7: // remove anywhere
		for range n {
			if len(r.m) == 0 {
				break
			}
			r.remove(r.m[g.n(len(r.m))])
		}
	case 8, 9: // remove neighbours, upwards or downwards
		i := g.n(len(r.m))
		switch g.n(4) {
		case 0:
			i = 0
		case 1:
			i = len(r.m) - 1
		}
		for range n {
			if i < 0 || i >= len(r.m) {
				break
			}
			r.remove(r.m[i])
			if kind == 9 {
				i--
			}
		}
	case 10: // leave only a few, or nothing
		if g.n(3) != 0 {
			return
		}
		keep := g.n(4)
		where := g.n(3)
		for len(r.m) > keep {
			i := 0
			if where == 1 {
				i = len(r.m) - 1
			} else if where == 2 {
				i = g.n(len(r.m))
			}
			r.remove(r.m[i])
		}
	case 11: // some of both
		for range n {
			if len(r.m) > 0 && g.n(2) == 0 {
				r.remove(r.m[g.n(len(r.m))])
			} else {
				r.add(r.value())
			}
		}
	}
}

func fuzz(f *testing.F, scenario func(t *testing.T, g *gen)) {
	f.Add(make([]byte, 16))
	f.Fuzz(func(t *testing.T, data []byte) {
		if g, ok := newGen(data); ok {
			scenario(t, g)
		}
	})
}

// FuzzSmall works with a few blocks' worth of numbers and checks a lot.
func FuzzSmall(f *testing.F) {
	fuzz(f, func(t *testing.T, g *gen) {
		r := newRun(t, g, 150)
		often := g.n(2) == 0
		for range 2 + g.n(10) {
			r.phase(45, 120)
			if often {
				r.checkAll()
			}
		}
		r.checkAll()
	})
}

// FuzzMedium has more numbers and mostly relies on the queries in between.
func FuzzMedium(f *testing.F) {
	fuzz(f, func(t *testing.T, g *gen) {
		r := newRun(t, g, 700)
		for range 3 + g.n(8) {
			r.phase(110, 300)
			if g.n(6) == 0 {
				r.checkAll()
			}
		}
		r.checkAll()
	})
}

// FuzzLarge has many blocks.
func FuzzLarge(f *testing.F) {
	fuzz(f, func(t *testing.T, g *gen) {
		r := newRun(t, g, 3000)
		if r.queryOneIn > 0 {
			r.queryOneIn += 10 // queries are slow here
		}
		for range 2 + g.n(5) {
			r.phase(500, 800)
		}
		r.checkAll()
	})
}

// FuzzTwoSets changes two sets in turn. They must not affect each other.
func FuzzTwoSets(f *testing.F) {
	fuzz(f, func(t *testing.T, g *gen) {
		a, b := newRun(t, g, 200), newRun(t, g, 200)
		for range 2 + g.n(6) {
			a.phase(50, 150)
			b.phase(50, 150)
		}
		a.checkAll()
		b.checkAll()
	})
}

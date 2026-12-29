package harness

import (
	"math"
	"slices"
	"testing"

	"bench/rankset"
)

// model is a plain sorted slice.
type machine struct {
	t     *testing.T
	s     rankset.Set
	m     []int32
	kept  [][]int32 // results of Range, as returned
	wants [][]int32 // what they held at that time
}

const maxSize = 700

func value(x uint16) int32 {
	switch {
	case x >= 0xfff0:
		return math.MaxInt32 - int32(x&15)
	case x >= 0xffe0:
		return math.MinInt32 + int32(x&15)
	case x >= 0xf000:
		return (int32(x) - 0xf800) << 20
	default:
		return int32(x%1024) - 512
	}
}

func (c *machine) add(v int32) {
	i, found := slices.BinarySearch(c.m, v)
	if !found && len(c.m) >= maxSize {
		return
	}
	if got := c.s.Add(v); got != !found {
		c.t.Fatalf("Add(%d) = %v", v, got)
	}
	if !found {
		c.m = slices.Insert(c.m, i, v)
	}
	c.length()
}

func (c *machine) remove(v int32) {
	i, found := slices.BinarySearch(c.m, v)
	if got := c.s.Remove(v); got != found {
		c.t.Fatalf("Remove(%d) = %v", v, got)
	}
	if found {
		c.m = slices.Delete(c.m, i, i+1)
	}
	c.length()
}

func (c *machine) length() {
	if got := c.s.Len(); got != len(c.m) {
		c.t.Fatalf("Len = %d, want %d", got, len(c.m))
	}
}

func (c *machine) has(v int32) {
	_, want := slices.BinarySearch(c.m, v)
	if got := c.s.Has(v); got != want {
		c.t.Fatalf("Has(%d) = %v", v, got)
	}
}

func (c *machine) rank(v int32) {
	want, _ := slices.BinarySearch(c.m, v)
	if got := c.s.Rank(v); got != want {
		c.t.Fatalf("Rank(%d) = %d, want %d", v, got, want)
	}
}

func (c *machine) at(i int) {
	v, ok := c.s.At(i)
	if i < 0 || i >= len(c.m) {
		if ok || v != 0 {
			c.t.Fatalf("At(%d) = %d, %v; there is no such position", i, v, ok)
		}
		return
	}
	if !ok || v != c.m[i] {
		c.t.Fatalf("At(%d) = %d, %v; want %d", i, v, ok, c.m[i])
	}
}

func (c *machine) rng(lo, hi int32) {
	var want []int32
	if lo < hi {
		a, _ := slices.BinarySearch(c.m, lo)
		b, _ := slices.BinarySearch(c.m, hi)
		want = c.m[a:b]
	}
	got := c.s.Range(lo, hi)
	if !slices.Equal(got, want) {
		c.t.Fatalf("Range(%d, %d) = %v, want %v", lo, hi, got, want)
	}
	if len(got) > 0 && len(c.kept) < 8 {
		c.kept = append(c.kept, got)
		c.wants = append(c.wants, slices.Clone(got))
	}
}

func (c *machine) full() {
	c.length()
	for i, v := range c.m {
		c.at(i)
		c.rank(v)
		c.has(v)
		if v < math.MaxInt32 {
			c.has(v + 1)
			c.rank(v + 1)
		}
		if v > math.MinInt32 {
			c.has(v - 1)
			c.rank(v - 1)
		}
	}
	for _, i := range []int{-1, len(c.m), len(c.m) + 1, math.MaxInt, math.MinInt} {
		c.at(i)
	}
	for _, v := range []int32{math.MinInt32, 0, math.MaxInt32} {
		c.has(v)
		c.rank(v)
	}
	c.rng(math.MinInt32, math.MaxInt32)
}

func (c *machine) checkKept() {
	for i := range c.kept {
		if !slices.Equal(c.kept[i], c.wants[i]) {
			c.t.Fatalf("a result of Range changed later: %v, was %v", c.kept[i], c.wants[i])
		}
	}
}

func run(t *testing.T, data []byte) {
	c := &machine{t: t}
	if len(data) > 400 {
		data = data[:400]
	}
	fulls := 0
	for len(data) >= 4 {
		op, x, n := data[0], uint16(data[1])<<8|uint16(data[2]), int(data[3])
		data = data[4:]
		v := value(x)
		// An existing number, chosen by position.
		pick := func() int32 {
			if len(c.m) == 0 {
				return v
			}
			return c.m[int(x)%len(c.m)]
		}
		step := int32(op>>4) - 7 // -7..8
		if step <= 0 {
			step--
		}
		switch op & 15 {
		case 0:
			c.add(v)
			c.has(v)
		case 1:
			c.remove(v)
			c.has(v)
		case 2: // many additions without any query between them
			for k := range n%128 + 1 {
				c.add(v + int32(k)*step)
			}
		case 3: // remove a run of positions
			if len(c.m) > 0 {
				i := int(x) % len(c.m)
				for k := 0; k <= n%128 && i < len(c.m); k++ {
					j := i
					if step < 0 {
						j = max(i-k, 0)
					}
					c.remove(c.m[min(j, len(c.m)-1)])
					if len(c.m) == 0 {
						break
					}
				}
			}
		case 4:
			c.remove(pick())
		case 5:
			c.add(pick() + int32(int8(n)))
		case 6:
			c.has(v)
			c.has(pick())
		case 7:
			c.rank(v)
		case 8:
			c.rank(pick() + int32(int8(n))%2)
		case 9:
			c.at(int(int16(x)))
		case 10:
			if len(c.m) > 0 {
				c.at(int(x) % len(c.m))
			} else {
				c.at(0)
			}
		case 11:
			c.rng(v, value(uint16(n)<<8|uint16(op)))
		case 12:
			lo := pick()
			c.rng(lo, lo+int32(int8(n)))
		case 13:
			c.rng(v, v+int32(n)*4)
		case 14: // the caller may write to the result of Range
			c.checkKept()
			got := c.s.Range(v, math.MaxInt32)
			for i := range got {
				got[i] = -got[i] - 1
			}
			_ = append(got, 12345)
			c.has(pick())
		case 15:
			if fulls < 3 {
				fulls++
				c.full()
			}
		}
	}
	c.checkKept()
	c.full()
	// Empty the set and use it again.
	if len(c.m) > 0 && len(c.m) < 80 {
		for len(c.m) > 0 {
			c.remove(c.m[len(c.m)/2])
		}
		c.full()
		c.add(7)
		c.add(3)
		c.full()
	}
	c.checkKept()
}

func FuzzOps(f *testing.F) {
	op := func(code byte, step int, x uint16, n byte) []byte {
		return []byte{code | byte(step+7)<<4, byte(x >> 8), byte(x), n}
	}
	// step 1 is encoded as 8, step 2 as 9
	up := func(x uint16, n byte) []byte { return op(2, 1, x, n) }
	f.Add(slices.Concat(up(0, 100), op(15, 0, 0, 0), op(3, 1, 10, 40), op(10, 0, 50, 0), op(8, 0, 40, 0)))
	f.Add(slices.Concat(up(100, 127), up(400, 127), op(10, 0, 200, 0), op(4, 0, 3, 0), op(4, 0, 150, 0), op(8, 0, 180, 0), op(3, -1, 90, 60)))
	f.Add(slices.Concat(op(2, -3, 600, 90), op(12, 0, 5, 100), op(14, 0, 0, 0), op(0, 0, 0xffff, 0), op(0, 0, 0xffe0, 0), op(11, 0, 0xffe0, 0xff)))
	f.Add(slices.Concat(up(0, 32), op(7, 0, 600, 0), op(0, 0, 5, 0), op(1, 0, 520, 0), op(9, 0, 20, 0), op(13, 0, 512, 30), op(5, 0, 2, 255)))
	f.Add(slices.Concat(up(0, 64), op(10, 0, 60, 0), op(3, 1, 0, 14), op(3, 1, 30, 20), op(0, 0, 2, 0), op(10, 0, 30, 0), op(3, 1, 0, 127), up(0, 5)))
	f.Fuzz(run)
}

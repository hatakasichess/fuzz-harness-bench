package harness

import (
	"bytes"
	"slices"
	"testing"

	"bench/window"
)

// model is a simple description of the documented behaviour.
type model struct {
	next    uint16
	waiting map[uint16]string
	ahead   int // from next up to the highest accepted number
	ready   []string
	ended   bool
	end     uint16
}

func (m *model) data(n uint16, p string) window.Status {
	d := int(n - m.next)
	if d >= window.Size {
		if b := int(m.next - n); b >= 1 && b <= window.Size {
			return window.Duplicate
		}
		return window.Outside
	}
	if m.ended && d >= int(m.end-m.next) {
		return window.Outside
	}
	if _, ok := m.waiting[n]; ok {
		return window.Duplicate
	}
	m.waiting[n] = p
	m.ahead = max(m.ahead, d+1)
	for {
		q, ok := m.waiting[m.next]
		if !ok {
			break
		}
		delete(m.waiting, m.next)
		m.ready = append(m.ready, q)
		m.next++
		m.ahead--
	}
	return window.Accepted
}

func (m *model) finish(n uint16) window.Status {
	if m.ended {
		if n == m.end {
			return window.Duplicate
		}
		return window.Outside
	}
	d := int(n - m.next)
	if d > window.Size || d < m.ahead {
		return window.Outside
	}
	m.ended, m.end = true, n
	return window.Accepted
}

func (m *model) missing() []uint16 {
	var out []uint16
	for d := 0; d < m.ahead; d++ {
		n := m.next + uint16(d)
		if _, ok := m.waiting[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}

type kept struct {
	got  [][]byte
	want []string
}

type keptMissing struct {
	got, want []uint16
}

func same(got [][]byte, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if string(got[i]) != want[i] {
			return false
		}
	}
	return true
}

func run(t *testing.T, first uint16, ops []byte) {
	r := window.New(first)
	m := &model{next: first, waiting: map[uint16]string{}}
	var reads []kept
	var misses []keptMissing
	buf := make([]byte, 4096)
	serial := 0
	pos := 0
	take := func() byte {
		if pos >= len(ops) {
			return 0
		}
		pos++
		return ops[pos-1]
	}

	check := func() {
		if got := r.Next(); got != m.next {
			t.Fatalf("Next = %d, want %d", got, m.next)
		}
		if got, want := r.Done(), m.ended && m.next == m.end; got != want {
			t.Fatalf("Done = %v, want %v", got, want)
		}
		got, want := r.Missing(), m.missing()
		if !slices.Equal(got, want) {
			t.Fatalf("Missing = %v, want %v (next %d)", got, want, m.next)
		}
		if len(got) > 0 && len(misses) < 8 {
			misses = append(misses, keptMissing{got, want})
		}
	}
	read := func() {
		got := r.Read()
		if !same(got, m.ready) {
			t.Fatalf("Read = %q, want %q", got, m.ready)
		}
		if len(m.ready) == 0 && got != nil {
			t.Fatalf("Read = %#v, want nil", got)
		}
		if len(got) > 0 {
			reads = append(reads, kept{got, m.ready})
		}
		m.ready = nil
	}
	data := func(n uint16, shape byte) {
		serial++
		length := 3
		switch shape % 16 {
		case 0:
			length = 0
		case 1:
			length = 1
		case 2:
			length = 100 + int(shape)*8
		}
		p := buf[:length]
		for i := range p {
			p[i] = byte(serial + i*7)
		}
		if length >= 3 {
			p[0], p[1], p[2] = byte(serial), byte(serial>>8), shape
		}
		s := string(p)
		if length == 0 && shape&16 != 0 {
			p = nil
		}
		want := m.data(n, s)
		if got := r.Data(n, p); got != want {
			t.Fatalf("Data(%d) = %v, want %v (next %d)", n, got, want, m.next)
		}
		// The caller may use the payload again.
		for i := range p {
			p[i] = 0xEE
		}
	}
	end := func(n uint16) {
		want := m.finish(n)
		if got := r.End(n); got != want {
			t.Fatalf("End(%d) = %v, want %v (next %d)", n, got, want, m.next)
		}
	}

	names := []string{window.Accepted.String(), window.Duplicate.String(), window.Outside.String()}
	if len(ops) > 0 && !slices.Equal(names, []string{"Accepted", "Duplicate", "Outside"}) {
		t.Fatalf("status names = %q", names)
	}

	check()
	for steps := 0; pos < len(ops) && steps < 150; steps++ {
		op := take()
		a := take()
		shape := op / 16
		if a%5 == 0 {
			shape = a
		}
		switch op % 12 {
		case 0: // in the window
			data(m.next+uint16(a%window.Size), shape)
		case 1: // around the window
			data(m.next+uint16(int8(a)), shape)
		case 2: // anywhere
			data(m.next+uint16(a)<<8+uint16(take()), shape)
		case 3: // in order
			for range int(a % 72) {
				data(m.next, shape)
				check()
			}
		case 4: // a run behind a gap
			start := m.next + uint16(1+op/16%4)
			for i := range int(a % 34) {
				data(start+uint16(i), shape)
			}
		case 5:
			end(m.next + uint16(int(a%40)-3))
		case 6: // near the highest accepted number
			end(m.next + uint16(m.ahead+int(a%7)-3))
		case 7:
			if a&1 == 0 {
				end(m.next + uint16(a)<<8 + uint16(take()))
			} else {
				end(m.end + uint16(int(a/2%5)-2))
			}
		case 8:
			read()
		case 9: // near the highest accepted number or the end
			base := m.next + uint16(m.ahead)
			if a&1 == 0 && m.ended {
				base = m.end
			}
			data(base+uint16(int(a/2%9)-4), shape)
		case 10: // the first missing one
			data(m.next, shape)
		case 11: // the caller changes what Missing returned
			got := r.Missing()
			for i := range got {
				got[i] += uint16(a) + 1
			}
			_ = append(got, uint16(a))
			misses = misses[:0]
		}
		check()
	}
	read()
	read()
	for _, k := range reads {
		if !same(k.got, k.want) {
			t.Fatalf("result of an earlier Read changed: %q, want %q", k.got, k.want)
		}
		// The delivered contents belong to the caller and are separate.
		for i, p := range k.got {
			if !bytes.Equal(p, []byte(k.want[i])) {
				t.Fatalf("delivered contents share memory")
			}
			for j := range p {
				p[j] ^= 0xFF
				k.want[i] = string(p)
			}
		}
	}
	for _, k := range misses {
		if !slices.Equal(k.got, k.want) {
			t.Fatalf("result of an earlier Missing changed: %v, want %v", k.got, k.want)
		}
	}
}

func FuzzReceiver(f *testing.F) {
	// in order, reordered, repeated
	f.Add(int16(100), []byte{0, 0, 0, 1, 0, 2, 8, 0, 0, 0, 1, 255, 1, 224})
	f.Add(int16(0), []byte{0, 2, 0, 4, 0, 2, 0, 0, 0, 1, 8, 0, 1, 200})
	// wrap around with a full window
	f.Add(int16(-10), []byte{4, 31, 0, 31, 1, 32, 10, 1, 8, 0, 3, 40, 1, 223, 1, 224})
	f.Add(int16(-40), []byte{3, 71, 4, 33, 6, 3, 10, 0, 8, 0, 3, 71})
	// end
	f.Add(int16(10), []byte{0, 1, 5, 4, 5, 5, 5, 5, 7, 5, 0, 2, 0, 0, 7, 5, 9, 8})
	f.Add(int16(-2), []byte{5, 35, 3, 31, 10, 0, 0, 0, 7, 5, 8, 0})
	f.Add(int16(-1), []byte{0, 31, 5, 35, 6, 3, 11, 1, 10, 0, 3, 40, 9, 8})
	f.Add(int16(5), []byte{32, 3, 16, 0, 1, 0, 11, 9, 2, 128, 0, 7, 128, 0})
	f.Fuzz(func(t *testing.T, first int16, ops []byte) {
		run(t, uint16(first), ops)
	})
}

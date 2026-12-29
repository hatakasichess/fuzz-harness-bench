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
	ready   []string
	ended   bool
	end     uint16
}

func (m *model) data(n uint16, p string) window.Status {
	d := n - m.next
	if d >= window.Size {
		if back := m.next - n; back >= 1 && back <= window.Size {
			return window.Duplicate
		}
		return window.Outside
	}
	if m.ended && d >= m.end-m.next {
		return window.Outside
	}
	if _, ok := m.waiting[n]; ok {
		return window.Duplicate
	}
	m.waiting[n] = p
	for {
		s, ok := m.waiting[m.next]
		if !ok {
			return window.Accepted
		}
		delete(m.waiting, m.next)
		m.ready = append(m.ready, s)
		m.next++
	}
}

// ahead is the distance from next to just after the highest waiting packet.
func (m *model) ahead() int {
	a := 0
	for n := range m.waiting {
		a = max(a, int(n-m.next)+1)
	}
	return a
}

func (m *model) finish(n uint16) window.Status {
	if m.ended {
		if n == m.end {
			return window.Duplicate
		}
		return window.Outside
	}
	d := int(n - m.next)
	if d > window.Size || d < m.ahead() {
		return window.Outside
	}
	m.ended, m.end = true, n
	return window.Accepted
}

func (m *model) missing() []uint16 {
	var out []uint16
	for d := range m.ahead() {
		n := m.next + uint16(d)
		if _, ok := m.waiting[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}

type run struct {
	t       *testing.T
	r       *window.Receiver
	m       model
	counter int
	buf     []byte
	got     [][]byte // everything that Read has returned
	want    []string
}

func (s *run) data(n uint16, size byte) {
	s.counter++
	length := int(size % 8)
	if size >= 250 {
		length = 200 << (size - 250) // some long packets
	}
	s.buf = s.buf[:0]
	for i := range length {
		s.buf = append(s.buf, byte(s.counter>>(8*(i%2)))+byte(i/2))
	}
	p := s.buf
	if size == 8 {
		p = nil
	}
	content := string(p)
	want := s.m.data(n, content)
	got := s.r.Data(n, p)
	if got != want {
		s.t.Fatalf("Data(%d) = %d, want %d (next %d)", n, got, want, s.m.next)
	}
	if got.String() != [...]string{"Accepted", "Duplicate", "Outside"}[want] {
		s.t.Fatalf("String() = %q for %d", got.String(), want)
	}
	// The caller may use the payload again.
	for i := range s.buf {
		s.buf[i] ^= 0xA5
	}
}

func (s *run) end(n uint16) {
	want := s.m.finish(n)
	if got := s.r.End(n); got != want {
		s.t.Fatalf("End(%d) = %v, want %v (next %d)", n, got, want, s.m.next)
	}
}

func (s *run) read() {
	out := s.r.Read()
	if len(out) != len(s.m.ready) {
		s.t.Fatalf("Read returned %d packets, want %d", len(out), len(s.m.ready))
	}
	if len(s.m.ready) == 0 && out != nil {
		s.t.Fatalf("Read returned an empty slice, want nil")
	}
	for i, p := range out {
		if string(p) != s.m.ready[i] {
			s.t.Fatalf("Read[%d] = %x, want %x", i, p, s.m.ready[i])
		}
	}
	s.got = append(s.got, out...)
	s.want = append(s.want, s.m.ready...)
	s.m.ready = nil
}

func (s *run) check() {
	if got := s.r.Next(); got != s.m.next {
		s.t.Fatalf("Next = %d, want %d", got, s.m.next)
	}
	if got, want := s.r.Missing(), s.m.missing(); !slices.Equal(got, want) {
		s.t.Fatalf("Missing = %v, want %v (next %d)", got, want, s.m.next)
	}
	if got, want := s.r.Done(), s.m.ended && s.m.end == s.m.next; got != want {
		s.t.Fatalf("Done = %v, want %v", got, want)
	}
}

func FuzzReceiver(f *testing.F) {
	// Operations are triples: kind, position, size.
	f.Add(uint16(0), []byte{0, 2, 1, 0, 4, 2, 0, 2, 3, 0, 0, 4, 0, 1, 5, 6, 0, 0, 0, 255, 1})
	f.Add(uint16(65530), []byte{0, 31, 1, 0, 32, 1, 5, 31, 1, 6, 0, 0, 0, 0, 2, 3, 32, 0, 3, 32, 0, 5, 30, 2, 6, 0, 0})
	f.Add(uint16(65500), []byte{4, 0, 40, 6, 0, 0, 0, 5, 1, 4, 0, 70, 2, 224, 1, 2, 223, 1, 3, 8, 0, 3, 9, 0, 4, 0, 7, 3, 0, 0})
	f.Add(uint16(10), []byte{0, 1, 1, 3, 1, 0, 3, 2, 0, 3, 2, 0, 3, 3, 0, 0, 2, 1, 0, 0, 250, 3, 2, 0, 0, 0, 1})
	f.Add(uint16(32767), []byte{5, 31, 1, 0, 5, 8, 4, 0, 4, 0, 1, 9, 4, 0, 31, 6, 0, 0, 1, 0, 128, 7, 0, 0})

	f.Fuzz(func(t *testing.T, first uint16, ops []byte) {
		if len(ops) > 900 {
			ops = ops[:900]
		}
		s := &run{t: t, r: window.New(first), m: model{next: first, waiting: map[uint16]string{}}}
		s.check()
		for ; len(ops) >= 3; ops = ops[3:] {
			kind, pos, size := ops[0], ops[1], ops[2]
			next := s.m.next
			switch kind % 8 {
			case 0: // near next
				s.data(next+uint16(int8(pos)), size)
			case 1: // anywhere
				s.data(next+uint16(pos)<<8+uint16(int8(size)), size)
			case 2: // around the previous window
				s.data(next+uint16(int8(pos))-window.Size, size)
			case 3: // end, near or far
				n := next + uint16(int8(pos))
				if size >= 240 {
					n = next + uint16(pos)<<8 + uint16(size-248)
				} else if size >= 200 && s.m.ended {
					n = s.m.end
				}
				s.end(n)
			case 4: // a run in order
				for range int(size % 100) {
					s.data(s.m.next+uint16(pos%3/2), pos)
				}
			case 5: // a run behind a gap, upwards or downwards
				count := int(size%34) + 1
				for i := range count {
					d := int(pos%34) + i
					if pos >= 128 {
						d = int(pos%34) - i
					}
					s.data(next+uint16(d), size)
				}
			case 6:
				s.read()
			case 7: // fill the lowest gaps
				for i := 0; i <= int(pos%8); i++ {
					s.data(s.m.next, size)
				}
			}
			s.check()
		}
		s.read()
		s.read()
		for i, p := range s.got {
			if !bytes.Equal(p, []byte(s.want[i])) {
				t.Fatalf("packet %d changed after Read: %x, want %x", i, p, s.want[i])
			}
		}
	})
}

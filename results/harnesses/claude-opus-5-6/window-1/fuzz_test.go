// Package harness compares bench/window with a simple model.
//
// The bytes from the fuzzer are hashed, and the hash selects a whole scenario
// (a sequence of calls). So every execution is a different, long scenario, and
// the same input always gives the same one. Inputs without a nonzero byte do
// nothing: the seeds must pass on a broken package, or fuzzing never starts.
package harness

import (
	"slices"
	"testing"

	"bench/window"
)

// rng is a deterministic generator (splitmix64).
type rng uint64

func (r *rng) next() uint64 {
	*r += 0x9e3779b97f4a7c15
	z := uint64(*r)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (r *rng) n(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) pick(v ...int) int { return v[r.n(len(v))] }

// model numbers the packets with ints that never wrap around.
type model struct {
	next    int
	waiting map[int]string
	unread  []string
	ended   bool
	end     int
}

// top is one more than the highest waiting packet, or next if none waits.
func (m *model) top() int {
	top := m.next
	for p := range m.waiting {
		top = max(top, p+1)
	}
	return top
}

// data handles the packet whose distance from next is off (-32768..32767).
func (m *model) data(off int, payload string) window.Status {
	pos := m.next + off
	_, waits := m.waiting[pos]
	switch {
	case off < -window.Size || off >= window.Size:
		return window.Outside
	case off < 0 || waits:
		return window.Duplicate
	case m.ended && pos >= m.end:
		return window.Outside
	}
	m.waiting[pos] = payload
	for {
		p, ok := m.waiting[m.next]
		if !ok {
			return window.Accepted
		}
		delete(m.waiting, m.next)
		m.unread = append(m.unread, p)
		m.next++
	}
}

func (m *model) endAt(off int) window.Status {
	pos := m.next + off
	switch {
	case m.ended && uint16(pos) == uint16(m.end):
		return window.Duplicate
	case m.ended || off < 0 || off > window.Size || pos < m.top():
		return window.Outside
	}
	m.ended, m.end = true, pos
	return window.Accepted
}

func (m *model) missing() []uint16 {
	var out []uint16
	for p, top := m.next, m.top(); p < top; p++ {
		if _, ok := m.waiting[p]; !ok {
			out = append(out, uint16(p))
		}
	}
	return out
}

type oldRead struct {
	got  [][]byte
	want []string
}

type oldMissing struct{ got, want []uint16 }

// stream is a receiver together with its model.
type stream struct {
	t        *testing.T
	r        *window.Receiver
	m        *model
	reads    []oldRead
	missings []oldMissing
}

func newStream(t *testing.T, first uint16) *stream {
	return &stream{t: t, r: window.New(first),
		m: &model{next: int(first), waiting: map[int]string{}}}
}

func (s *stream) data(off int, payload []byte) {
	off = int(int16(off))
	number := uint16(s.m.next + off)
	next := uint16(s.m.next)
	want := s.m.data(off, string(payload))
	got := s.r.Data(number, payload)
	// The caller may use the payload again.
	for i := range payload {
		payload[i] ^= 0xff
	}
	if got != want {
		s.t.Fatalf("Data(%d) with Next %d: status %d, want %d", number, next, int(got), int(want))
	}
}

func (s *stream) endAt(off int) {
	off = int(int16(off))
	number := uint16(s.m.next + off)
	want := s.m.endAt(off)
	if got := s.r.End(number); got != want {
		s.t.Fatalf("End(%d) with Next %d: status %d, want %d", number, uint16(s.m.next), int(got), int(want))
	}
}

func (s *stream) checkState() {
	if got := s.r.Next(); got != uint16(s.m.next) {
		s.t.Fatalf("Next = %d, want %d", got, uint16(s.m.next))
	}
	if got, want := s.r.Done(), s.m.ended && s.m.next == s.m.end; got != want {
		s.t.Fatalf("Done = %v, want %v", got, want)
	}
}

func (s *stream) checkMissing() {
	got, want := s.r.Missing(), s.m.missing()
	if !slices.Equal(got, want) {
		s.t.Fatalf("Missing = %v, want %v", got, want)
	}
	if len(want) > 0 && len(s.missings) < 64 {
		s.missings = append(s.missings, oldMissing{got, want})
	}
}

func (s *stream) read() {
	got, want := s.r.Read(), s.m.unread
	s.m.unread = nil
	if len(want) == 0 && got != nil {
		s.t.Fatalf("Read = %q, want nil", got)
	}
	s.compare("Read", got, want)
	if len(want) > 0 {
		s.reads = append(s.reads, oldRead{got, want})
	}
}

func (s *stream) compare(what string, got [][]byte, want []string) {
	if len(got) != len(want) {
		s.t.Fatalf("%s: %d packets, want %d", what, len(got), len(want))
	}
	for i := range want {
		if string(got[i]) != want[i] {
			s.t.Fatalf("%s: packet %d is %q, want %q", what, i, got[i], want[i])
		}
	}
}

// finish checks everything, also that later calls left old results alone.
func (s *stream) finish() {
	s.checkState()
	s.checkMissing()
	s.read()
	s.read()
	s.checkState()
	s.checkMissing()
	for _, o := range s.reads {
		s.compare("earlier Read", o.got, o.want)
	}
	for _, o := range s.missings {
		if !slices.Equal(o.got, o.want) {
			s.t.Fatalf("earlier Missing is now %v, was %v", o.got, o.want)
		}
	}
}

func payload(g *rng) []byte {
	n := 0
	switch g.n(16) {
	case 0:
		return nil
	case 1:
	case 2:
		n = 1 + g.n(300)
	case 3:
		n = g.pick(15, 16, 17, 31, 32, 33, 63, 64, 65, 255, 256, 257)
	default:
		n = 1 + g.n(6)
	}
	b := make([]byte, n, n+g.n(4))
	for i := range b {
		b[i] = byte(g.next())
	}
	return b
}

func firstNumber(g *rng) uint16 {
	switch g.n(4) {
	case 0:
		return uint16(g.n(80))
	case 1:
		return uint16(-g.n(120))
	case 2:
		return uint16(32768 - 60 + g.n(80))
	}
	return uint16(g.next())
}

// anyOffset gives a distance from next, often one at a limit.
func anyOffset(g *rng, m *model) int {
	const size = window.Size
	switch g.n(8) {
	case 0:
		return g.pick(-size-1, -size, -size+1, -1, 0, 1, size-1, size, size+1)
	case 1:
		return g.pick(-32768, -32767, 32767, 32766, -256, 256, 255, -255, -2*size, 2*size, 2*size-1)
	case 2:
		return int(int16(g.next()))
	case 3, 4:
		return g.n(6*size) - 3*size
	case 5:
		if m.ended {
			return m.end - m.next + g.n(5) - 2
		}
		return m.top() - m.next + g.n(3) - 1
	case 6:
		return -1 - g.n(size)
	}
	return m.top() - m.next + g.n(3) - 1
}

func scenario(t *testing.T, g *rng) {
	const size = window.Size
	streams := []*stream{newStream(t, firstNumber(g))}
	if g.n(5) == 0 {
		streams = append(streams, newStream(t, firstNumber(g)))
	}

	// The style of this scenario.
	steps := 1 + g.n(160)
	spread := g.pick(1, 2, 4, 8, 16, size, size)
	zeroPct := g.pick(0, 5, 20, 50, 80) // how often the missing packet comes
	oddPct := g.pick(0, 5, 15, 40)
	endPct := g.pick(0, 0, 1, 3, 10)
	endFrom := g.n(steps)
	readPct := g.pick(0, 3, 20, 100)
	checkPct := g.pick(0, 10, 100, 100)
	if g.n(2048) == 0 { // all the way round the numbers
		steps, spread, zeroPct, oddPct = 75000, 4, 90, 1
		endFrom, readPct, checkPct = steps-50, 20, 5
		streams = streams[:1]
	}

	for i := range steps {
		s := streams[g.n(len(streams))]
		m := s.m
		p := g.n(100)
		switch {
		case i >= endFrom && p < endPct:
			switch g.n(5) {
			case 0:
				s.endAt(anyOffset(g, m))
			case 1:
				s.endAt(g.pick(size-1, size, size+1))
			case 2:
				if m.ended {
					s.endAt(m.end - m.next)
				} else {
					s.endAt(g.n(size + 1))
				}
			default:
				s.endAt(m.top() - m.next + g.n(4) - 1)
			}
		case p < endPct+oddPct:
			s.data(anyOffset(g, m), payload(g))
		case g.n(60) == 0 && steps < 1000:
			// Fill the window from a random place, the first packet last.
			start, step := g.n(size), 1+2*g.n(size/2)
			for k := range size {
				if off := (start + k*step) % size; off != 0 {
					s.data(off, payload(g))
				}
			}
			s.checkMissing()
			if g.n(2) == 0 {
				s.endAt(size - g.n(2))
			}
			s.data(0, payload(g))
		case g.n(100) < zeroPct:
			s.data(0, payload(g))
		default:
			s.data(g.n(spread), payload(g))
		}
		if g.n(100) < checkPct {
			s.checkState()
			s.checkMissing()
		}
		if g.n(100) < readPct {
			s.read()
		}
	}

	// Sometimes end the stream and deliver what is missing.
	for _, s := range streams {
		m := s.m
		if g.n(2) == 0 {
			s.endAt(m.top() - m.next + g.n(3))
			for k := 0; k < 2*size && !(m.ended && m.next == m.end); k++ {
				off := 0
				if m.ended && g.n(2) == 0 {
					off = g.n(m.end - m.next)
				}
				s.data(off, payload(g))
				s.checkState()
			}
			s.checkMissing()
			for range 4 {
				s.data(anyOffset(g, m), payload(g))
				s.endAt(anyOffset(g, m))
			}
			if m.ended {
				s.endAt(m.end - m.next)
			}
		}
	}
	for _, s := range streams {
		s.finish()
	}
}

func FuzzReceiver(f *testing.F) {
	f.Add([]byte{})
	f.Add(make([]byte, 8))
	f.Add(make([]byte, 32))
	f.Add(make([]byte, 64))
	f.Fuzz(func(t *testing.T, data []byte) {
		h := uint64(14695981039346656037)
		zero := true
		for _, b := range data {
			zero = zero && b == 0
			h = (h ^ uint64(b)) * 1099511628211
		}
		if zero {
			return
		}
		g := rng(h)
		scenario(t, &g)
	})
}

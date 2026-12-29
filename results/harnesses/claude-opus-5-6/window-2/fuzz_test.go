// Package harness fuzzes bench/window against a simple model.
package harness

import (
	"bytes"
	"hash/fnv"
	"slices"
	"testing"

	"bench/window"
)

const size = 32 // the documented window size

// choices is a deterministic stream of decisions that depends only on the input.
type choices struct{ state uint64 }

func (c *choices) next() uint64 {
	c.state += 0x9e3779b97f4a7c15
	z := c.state
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (c *choices) n(limit int) int       { return int(c.next() % uint64(limit)) }
func (c *choices) between(lo, hi int) int { return lo + c.n(hi-lo+1) }

// model describes the stream with positions that never wrap: the packet number
// is the position modulo 65536.
type model struct {
	next    int
	waiting map[int][]byte
	unread  [][]byte
	top     int // the highest position accepted so far
	end     int // -1 before End
}

// position finds the position nearest to next that has the given number.
func (m *model) position(number uint16) int {
	return m.next + int(int16(number-uint16(m.next)))
}

// highest is the highest waiting position, or next-1 if nothing waits.
func (m *model) highest() int { return max(m.top, m.next-1) }

func (m *model) data(number uint16, payload []byte) window.Status {
	p := m.position(number)
	switch {
	case p < m.next-size || p >= m.next+size:
		return window.Outside
	case p < m.next:
		return window.Duplicate
	case m.end >= 0 && p >= m.end:
		return window.Outside
	}
	if _, ok := m.waiting[p]; ok {
		return window.Duplicate
	}
	m.waiting[p] = append([]byte{}, payload...)
	m.top = max(m.top, p)
	for {
		content, ok := m.waiting[m.next]
		if !ok {
			return window.Accepted
		}
		delete(m.waiting, m.next)
		m.unread = append(m.unread, content)
		m.next++
	}
}

func (m *model) finish(number uint16) window.Status {
	p := m.position(number)
	if m.end >= 0 {
		if number == uint16(m.end) {
			return window.Duplicate
		}
		return window.Outside
	}
	if p < m.next || p > m.next+size || p <= m.highest() {
		return window.Outside
	}
	m.end = p
	return window.Accepted
}

func (m *model) missing() []uint16 {
	var out []uint16
	for p, top := m.next, m.highest(); p < top; p++ {
		if _, ok := m.waiting[p]; !ok {
			out = append(out, uint16(p))
		}
	}
	return out
}

// session drives one receiver together with its model.
type session struct {
	t *testing.T
	c *choices
	r *window.Receiver
	m *model

	buf []byte // the payload buffer, used again for each packet

	// Results that the receiver gave away. They must not change later.
	gotPackets, wantPackets [][][]byte
	gotMissing, wantMissing [][]uint16

	// The profile of the traffic; it changes from time to time.
	fill, inside, edge, far int
	readEvery, checkEvery   int
	endEvery                int
}

func newSession(t *testing.T, c *choices) *session {
	var first int
	switch c.n(4) {
	case 0:
		first = c.n(1 << 16)
	case 1:
		first = c.n(70)
	default:
		first = 65535 - c.n(150)
	}
	s := &session{t: t, c: c, r: window.New(uint16(first)), buf: make([]byte, 6000)}
	s.m = &model{next: first + 1<<16, waiting: map[int][]byte{}, end: -1}
	s.profile()
	return s
}

func (s *session) profile() {
	c := s.c
	s.fill = []int{0, 1, 4, 12, 40}[c.n(5)]
	s.inside = []int{1, 6, 12}[c.n(3)]
	s.edge = c.n(5)
	s.far = c.n(3)
	s.readEvery = []int{1, 3, 10, 60, 1 << 30}[c.n(5)]
	s.checkEvery = []int{1, 1, 1, 7}[c.n(4)]
}

// number chooses a packet number for Data.
func (s *session) number() uint16 {
	c, m := s.c, s.m
	k := c.n(s.fill + s.inside + s.edge + s.far)
	if k < s.fill {
		return uint16(m.next)
	}
	if k -= s.fill; k < s.inside {
		switch c.n(4) {
		case 0: // the first one that is free after a random place
			p := m.next + c.n(size)
			for m.waiting[p] != nil {
				p++
			}
			return uint16(p)
		case 1: // around the highest one
			return uint16(m.highest() + c.between(-1, 3))
		}
		return uint16(m.next + c.n(size))
	}
	if k -= s.inside; k < s.edge {
		switch c.n(4) {
		case 0:
			return uint16(m.next - size + c.between(-2, 2))
		case 1:
			return uint16(m.next + size + c.between(-2, 2))
		case 2:
			if m.end >= 0 {
				return uint16(m.end + c.between(-2, 2))
			}
			return uint16(m.next + c.between(-2, 2))
		}
		return uint16(m.next - c.between(1, size))
	}
	switch c.n(5) {
	case 0:
		return uint16(m.next + 1<<15 + c.between(-34, 34))
	case 1: // the same place in the window, but another number
		return uint16(m.next + c.n(size) + size*c.between(-4, 4))
	case 2:
		return uint16(m.next + c.between(-34, 34) + 256*c.n(256))
	case 3:
		return uint16(m.next + c.between(-100, 100))
	}
	return uint16(c.next())
}

func (s *session) endNumber() uint16 {
	c, m := s.c, s.m
	if m.end >= 0 && c.n(2) == 0 {
		return uint16(m.end + []int{0, 0, 1, -1, size, -size, 256, 1 << 15}[c.n(8)])
	}
	switch c.n(8) {
	case 0, 1:
		return uint16(m.highest() + 1)
	case 2:
		return uint16(m.highest() + c.between(-1, 3))
	case 3:
		return uint16(m.next + size + c.between(-1, 2))
	case 4:
		return uint16(m.next + c.between(-2, 1))
	case 5:
		return uint16(m.next + c.between(-size-2, size+2))
	case 6:
		return uint16(m.next + c.n(size+1) + 256*c.n(256))
	}
	return uint16(c.next())
}

func (s *session) payload() []byte {
	c := s.c
	var length int
	switch k := c.n(200); {
	case k == 0:
		length = c.n(len(s.buf))
	case k < 8:
		length = c.n(400)
	case k < 20:
		return nil
	default:
		length = c.n(12)
	}
	p := s.buf[:length]
	x := c.next()
	for i := range p {
		p[i] = byte(x>>(8*(i%8))) + byte(i/8)
	}
	return p
}

func (s *session) step() {
	c := s.c
	if c.n(s.endEvery) == 0 || s.m.end >= 0 && c.n(12) == 0 {
		number, next := s.endNumber(), s.m.next
		want := s.m.finish(number)
		if got := s.r.End(number); got != want {
			s.t.Fatalf("End(%d) with Next %d = %d, want %d", number, uint16(next), got, want)
		}
	} else {
		number, next, payload := s.number(), s.m.next, s.payload()
		want := s.m.data(number, payload)
		if got := s.r.Data(number, payload); got != want {
			s.t.Fatalf("Data(%d) with Next %d = %d, want %d", number, uint16(next), got, want)
		}
		for i := range payload { // the caller may use it again
			payload[i] ^= 0xa5
		}
	}
	if c.n(s.checkEvery) == 0 {
		s.check()
	}
	if c.n(s.readEvery) == 0 {
		s.read()
	}
}

func (s *session) check() {
	if got, want := s.r.Next(), uint16(s.m.next); got != want {
		s.t.Fatalf("Next = %d, want %d", got, want)
	}
	if got, want := s.r.Done(), s.m.next == s.m.end; got != want {
		s.t.Fatalf("Done = %v, want %v", got, want)
	}
	got, want := s.r.Missing(), s.m.missing()
	if !slices.Equal(got, want) {
		s.t.Fatalf("Missing = %v, want %v", got, want)
	}
	if len(want) > 0 && len(s.gotMissing) < 100 {
		s.gotMissing = append(s.gotMissing, got)
		s.wantMissing = append(s.wantMissing, want)
	}
}

func (s *session) read() {
	got, want := s.r.Read(), s.m.unread
	s.m.unread = nil
	if len(want) == 0 {
		if got != nil {
			s.t.Fatalf("Read = %q, want nil", got)
		}
		return
	}
	s.compare(got, want)
	s.gotPackets = append(s.gotPackets, got)
	s.wantPackets = append(s.wantPackets, want)
}

func (s *session) compare(got, want [][]byte) {
	if !slices.EqualFunc(got, want, bytes.Equal) {
		s.t.Fatalf("Read = %q, want %q", got, want)
	}
}

func (s *session) close() {
	s.check()
	s.read()
	s.read()
	s.check()
	for i, got := range s.gotPackets {
		s.compare(got, s.wantPackets[i])
	}
	for i, got := range s.gotMissing {
		if !slices.Equal(got, s.wantMissing[i]) {
			s.t.Fatalf("an old result of Missing changed to %v, want %v", got, s.wantMissing[i])
		}
	}
}

const never = 1 << 30

// FuzzStream is for streams without an end, some of them very long.
func FuzzStream(f *testing.F) { fuzz(f, 300, 1500, []int{never}) }

// FuzzEnd is for short streams where the end comes early.
func FuzzEnd(f *testing.F) { fuzz(f, 120, 0, []int{4, 10, 30}) }

// FuzzMixed has both, and sometimes two receivers at the same time.
func FuzzMixed(f *testing.F) { fuzz(f, 300, 0, []int{15, 60, 150}) }

// fuzz turns the input into a reproducible sequence of calls. An input without
// a byte other than zero stands for the empty sequence.
func fuzz(f *testing.F, maxSteps, longEvery int, endEvery []int) {
	f.Add(make([]byte, 16))
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(bytes.Trim(input, "\x00")) == 0 {
			return
		}
		h := fnv.New64a()
		h.Write(input)
		c := &choices{state: h.Sum64()}

		sessions := []*session{newSession(t, c)}
		if endEvery[0] != never && c.n(8) == 0 { // receivers are independent
			sessions = append(sessions, newSession(t, c))
		}
		for _, s := range sessions {
			s.endEvery = endEvery[c.n(len(endEvery))]
		}
		steps := c.between(1, maxSteps)
		long := longEvery > 0 && c.n(longEvery) == 0
		if long { // all numbers are used more than once
			steps = 100000
		}
		for i := range steps {
			s := sessions[c.n(len(sessions))]
			if c.n(40) == 0 {
				s.profile()
				if long {
					s.fill = 40
				}
			}
			s.step()
			// Some calls after the end are enough.
			if s.m.next == s.m.end && i < steps-20 && c.n(20) == 0 {
				break
			}
		}
		for _, s := range sessions {
			s.close()
		}
	})
}

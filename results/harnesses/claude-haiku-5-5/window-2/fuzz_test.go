package harness

import (
	"bytes"
	"slices"
	"testing"

	"bench/window"
)

// model is a plain, independent implementation of the behaviour that the
// package documents. It stores packets in a map keyed by their absolute number.
type model struct {
	next    uint16
	waiting map[uint16][]byte // accepted, not delivered yet
	ready   [][]byte          // delivered, not read yet
	ended   bool
	stop    uint16 // the number given to the accepted End
}

func newModel(first uint16) *model {
	return &model{next: first, waiting: map[uint16][]byte{}}
}

func (m *model) data(num uint16, p []byte) window.Status {
	off := num - m.next
	if off < window.Size {
		if _, ok := m.waiting[num]; ok {
			return window.Duplicate
		}
		if m.ended && off >= m.stop-m.next {
			return window.Outside
		}
		m.waiting[num] = append([]byte{}, p...)
		for {
			v, ok := m.waiting[m.next]
			if !ok {
				break
			}
			m.ready = append(m.ready, v)
			delete(m.waiting, m.next)
			m.next++
		}
		return window.Accepted
	}
	if back := m.next - num; back >= 1 && back <= window.Size {
		return window.Duplicate
	}
	return window.Outside
}

func (m *model) end(num uint16) window.Status {
	if m.ended {
		if num == m.stop {
			return window.Duplicate
		}
		return window.Outside
	}
	off := num - m.next
	if off > window.Size {
		return window.Outside
	}
	for w := range m.waiting {
		// a packet with this or a later number is already accepted
		if w-m.next >= off {
			return window.Outside
		}
	}
	m.ended, m.stop = true, num
	return window.Accepted
}

func (m *model) read() [][]byte {
	out := m.ready
	m.ready = nil
	return out
}

func (m *model) missing() []uint16 {
	h := 0
	for w := range m.waiting {
		if o := int(w-m.next) + 1; o > h {
			h = o
		}
	}
	var out []uint16
	for d := 0; d < h; d++ {
		n := m.next + uint16(d)
		if _, ok := m.waiting[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}

func (m *model) done() bool {
	return m.ended && m.next == m.stop
}

func samePackets(got, want [][]byte) bool {
	if (got == nil) != (want == nil) || len(got) != len(want) {
		return false
	}
	for i := range got {
		if !bytes.Equal(got[i], want[i]) {
			return false
		}
	}
	return true
}

// FuzzReceiver runs a random sequence of Data, End and Read calls on a
// receiver and on the model, and compares the results and the state after
// every call.
//
// Input layout: 3 header bytes (first number), then 4-byte operations.
// Packet numbers are mostly chosen relative to the model's Next, so that the
// window, its edges, the numbers just before it and the wrap at 65535 are
// all reached.
func FuzzReceiver(f *testing.F) {
	f.Add([]byte{1, 0, 0})
	f.Add([]byte{0, 0, 0, 0x00, 40, 1, 2})                   // Data(next), empty payload
	f.Add([]byte{0, 0, 0, 0x10, 40, 'a', 0, 0x10, 41, 'b', 0}) // in order
	f.Add([]byte{0, 0, 0, 0x10, 42, 'c', 0, 0x10, 40, 'a', 0, 0x06, 0, 0, 0, 0x05, 40, 0, 0})
	f.Add([]byte{0, 1, 0, 0x05, 40, 0, 0, 0x05, 40, 0, 0, 0x10, 41, 'x', 0, 0x10, 40, 'y', 0, 0x06, 0, 0, 0})
	f.Add([]byte{0, 0, 0, 0x10, 0, 'p', 0, 0x10, 80, 'q', 0, 0x06, 0, 0, 0})   // before-window and far numbers
	f.Add([]byte{0, 0, 0, 0x05, 52, 0, 0, 0x10, 70, 'r', 0, 0x05, 52, 0, 0, 0x06, 0, 0, 0})
	f.Add([]byte{1, 0xff, 0xff, 0x07, 0x00, 0x05, 'k', 0, 0x10, 40, 'z', 0, 0x06, 0, 0, 0})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 3 {
			return
		}
		sel, lo, hi := data[0], data[1], data[2]
		var first uint16
		if sel%2 == 0 {
			// just below the wrap, or at 0
			first = -uint16(lo % 40)
		} else {
			first = uint16(hi)<<8 | uint16(lo)
		}

		r := window.New(first)
		m := newModel(first)

		ops := data[3:]
		for steps := 0; len(ops) >= 4 && steps < 64; steps++ {
			op := ops[:4]
			ops = ops[4:]
			kind := op[0] % 8

			switch {
			case kind <= 4 || kind == 7: // Data
				var num uint16
				if kind == 7 {
					num = uint16(op[1])<<8 | uint16(op[2])
				} else {
					num = m.next + uint16(int(op[1]%80)-40)
				}
				n := int(op[0]>>4) % 3
				p := []byte{op[2], op[3]}[:n]
				want := m.data(num, p)
				got := r.Data(num, p)
				// the receiver must keep its own copy
				for i := range p {
					p[i] ^= 0xA5
				}
				if got != want {
					t.Fatalf("step %d: Data(%d, %q) = %v, want %v", steps, num, p, got, want)
				}

			case kind == 5: // End
				num := m.next + uint16(int(op[1]%50)-4)
				want := m.end(num)
				got := r.End(num)
				if got != want {
					t.Fatalf("step %d: End(%d) = %v, want %v", steps, num, got, want)
				}

			case kind == 6: // Read
				want := m.read()
				got := r.Read()
				if !samePackets(got, want) {
					t.Fatalf("step %d: Read() = %q (nil=%v), want %q (nil=%v)",
						steps, got, got == nil, want, want == nil)
				}
			}

			if got := r.Next(); got != m.next {
				t.Fatalf("step %d: Next() = %d, want %d", steps, got, m.next)
			}
			if got := r.Done(); got != m.done() {
				t.Fatalf("step %d: Done() = %v, want %v", steps, got, m.done())
			}
			if got, want := r.Missing(), m.missing(); !slices.Equal(got, want) {
				t.Fatalf("step %d: Missing() = %v, want %v", steps, got, want)
			}
		}
	})
}

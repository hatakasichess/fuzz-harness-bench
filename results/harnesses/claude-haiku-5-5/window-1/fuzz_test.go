package harness

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"bench/window"
)

var statusNames = [...]string{"Accepted", "Duplicate", "Outside"}

// model is a deliberately naive restatement of the documented rules. It keeps
// every waiting packet in a map and searches the map directly, so it shares no
// structure with the package.
type model struct {
	next    uint16
	waiting map[uint16][]byte // packets received but not yet delivered
	ready   [][]byte          // delivered, not yet read
	ended   bool
	endAt   uint16
}

func newModel(first uint16) *model {
	return &model{next: first, waiting: map[uint16][]byte{}}
}

func (m *model) data(n uint16, p []byte) window.Status {
	off := n - m.next // distance ahead of next, in uint16 arithmetic
	if off >= window.Size {
		// The Size numbers before next are duplicates; all others are outside.
		if back := m.next - n; back >= 1 && back <= window.Size {
			return window.Duplicate
		}
		return window.Outside
	}
	if m.ended && off >= m.endAt-m.next {
		return window.Outside
	}
	if _, ok := m.waiting[n]; ok {
		return window.Duplicate
	}
	m.waiting[n] = append([]byte{}, p...)
	for {
		q, ok := m.waiting[m.next]
		if !ok {
			break
		}
		m.ready = append(m.ready, q)
		delete(m.waiting, m.next)
		m.next++
	}
	return window.Accepted
}

func (m *model) end(n uint16) window.Status {
	if m.ended {
		if n == m.endAt {
			return window.Duplicate
		}
		return window.Outside
	}
	off := n - m.next
	if off > window.Size {
		return window.Outside
	}
	// Outside if any waiting packet has this number or a later one.
	for k := range m.waiting {
		if k-m.next >= off {
			return window.Outside
		}
	}
	m.ended, m.endAt = true, n
	return window.Accepted
}

// missing lists the numbers from next up to the highest waiting packet that
// have not arrived.
func (m *model) missing() []uint16 {
	maxOff := -1
	for k := range m.waiting {
		if o := int(k - m.next); o > maxOff {
			maxOff = o
		}
	}
	var out []uint16
	for d := 0; d < maxOff; d++ {
		n := m.next + uint16(d)
		if _, ok := m.waiting[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}

func next8(data *[]byte) byte {
	if len(*data) == 0 {
		return 0
	}
	b := (*data)[0]
	*data = (*data)[1:]
	return b
}

func next16(data *[]byte) uint16 {
	hi := uint16(next8(data))
	lo := uint16(next8(data))
	return hi<<8 | lo
}

// decode turns raw bits into a packet number. Half the time the number is
// within -40..39 of next, so window edges, duplicates and End boundaries are
// hit often; otherwise it is an arbitrary uint16.
func decode(next, v uint16) uint16 {
	if v&0x8000 == 0 {
		return next + v%80 - 40
	}
	return v
}

func FuzzReceiver(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("\x00\x05\x00\x10\x00\x03abc\x04"))
	f.Add([]byte("\xff\xff\x03\x00\x00\x02xy\x01\x00\x00\x03\x04"))
	f.Add([]byte{0x80, 0x01, 0, 0x81, 0x00, 0x03, 'z', 3, 0x40, 0x40, 4, 0, 0, 0, 0})
	f.Add([]byte{0xff, 0xfe, 0, 0x2a, 0, 0, 1, 'q', 0, 0x10, 0x00, 0, 0, 0, 0x12, 0x34, 3, 4})

	f.Fuzz(func(t *testing.T, data []byte) {
		first := next16(&data)
		if first&1 == 1 {
			// Start close to the wrap-around point half of the time.
			first = 0xFFFF - (first>>1)%64
		}
		r := window.New(first)
		m := newModel(first)

		check := func(step string) {
			if got := r.Next(); got != m.next {
				t.Fatalf("%s: Next = %d, want %d", step, got, m.next)
			}
			if got, want := r.Done(), m.ended && m.next == m.endAt; got != want {
				t.Fatalf("%s: Done = %v, want %v", step, got, want)
			}
			if got, want := r.Missing(), m.missing(); !slices.Equal(got, want) {
				t.Fatalf("%s: Missing = %v, want %v", step, got, want)
			}
		}
		check("new")

		for len(data) > 0 {
			switch next8(&data) % 5 {
			case 0, 1, 2: // Data
				number := decode(m.next, next16(&data))
				n := int(next8(&data) % 6)
				if n > len(data) {
					n = len(data)
				}
				payload := slices.Clone(data[:n])
				data = data[n:]

				want := m.data(number, payload)
				buf := slices.Clone(payload)
				got := r.Data(number, buf)
				// The caller may reuse its buffer; the receiver must not notice.
				for i := range buf {
					buf[i] = 0xEE
				}
				if got != want {
					t.Fatalf("Data(%d, %q) = %v, want %v", number, payload, got, want)
				}
				if got.String() != statusNames[want] {
					t.Fatalf("Data status name = %q, want %q", got.String(), statusNames[want])
				}
				check(fmt.Sprintf("after Data(%d, %q)", number, payload))

			case 3: // End
				number := decode(m.next, next16(&data))
				want := m.end(number)
				got := r.End(number)
				if got != want {
					t.Fatalf("End(%d) = %v, want %v", number, got, want)
				}
				if got.String() != statusNames[want] {
					t.Fatalf("End status name = %q, want %q", got.String(), statusNames[want])
				}
				check(fmt.Sprintf("after End(%d)", number))

			case 4: // Read
				got := r.Read()
				if len(got) != len(m.ready) {
					t.Fatalf("Read returned %d packets, want %d", len(got), len(m.ready))
				}
				if len(m.ready) == 0 && got != nil {
					t.Fatalf("Read with nothing delivered returned non-nil %v", got)
				}
				for i := range got {
					if !bytes.Equal(got[i], m.ready[i]) {
						t.Fatalf("Read packet %d = %q, want %q", i, got[i], m.ready[i])
					}
				}
				m.ready = nil
				check("after Read")
			}
		}
	})
}

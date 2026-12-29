// Plays a list of messages on the receiver and on a model that numbers the
// packets with plain integers and keeps them in a map.
//
//fhb:expect score >= 95
package harness

import (
	"bytes"
	"slices"
	"testing"

	"bench/window"
)

type model struct {
	next    int // counts on after 65535
	waiting map[int][]byte
	ready   [][]byte
	ended   bool
	end     int
}

func (m *model) highest() int {
	top := m.next - 1
	for n := range m.waiting {
		top = max(top, n)
	}
	return top
}

func (m *model) data(n int, payload []byte) window.Status {
	_, there := m.waiting[n]
	switch {
	case n < m.next-window.Size || n >= m.next+window.Size:
		return window.Outside
	case n < m.next || there:
		return window.Duplicate
	case m.ended && n >= m.end:
		return window.Outside
	}
	m.waiting[n] = bytes.Clone(payload)
	for {
		p, there := m.waiting[m.next]
		if !there {
			return window.Accepted
		}
		delete(m.waiting, m.next)
		m.ready = append(m.ready, p)
		m.next++
	}
}

func (m *model) finish(n int) window.Status {
	switch {
	case m.ended && n == m.end:
		return window.Duplicate
	case m.ended || n < m.next || n > m.next+window.Size || n <= m.highest():
		return window.Outside
	}
	m.ended, m.end = true, n
	return window.Accepted
}

func FuzzMessages(f *testing.F) {
	f.Add(uint16(0), []byte{41, 42, 40, 43})
	f.Add(uint16(65530), []byte{43, 41, 40, 42, 41, 40, 40, 40, 40, 40, 192})
	f.Add(uint16(500), []byte{42, 44, 46, 48, 50, 52, 54, 56, 58, 60, 71, 72, 73})
	f.Fuzz(func(t *testing.T, first uint16, script []byte) {
		if len(script) > 300 {
			return
		}
		// The model starts one round later, so its numbers never get negative.
		m := &model{next: int(first) + 1<<16, waiting: map[int][]byte{}}
		r := window.New(first)
		buffer := make([]byte, 16)
		for i, c := range script {
			n := m.next + int(c%90) - 40
			var got, want window.Status
			if c >= 180 && c%16 == 0 {
				got, want = r.End(uint16(n)), m.finish(n)
			} else {
				payload := buffer[:(i+int(c))%len(buffer)]
				for j := range payload {
					payload[j] = byte(i + j)
				}
				got, want = r.Data(uint16(n), payload), m.data(n, payload)
				clear(buffer) // the receiver must have its own copy
			}
			if got != want {
				t.Fatalf("message %d with number %d: %v, want %v", i, uint16(n), got, want)
			}
			compare(t, r, m)
			if i%3 == 0 {
				read(t, r, m)
			}
		}
		read(t, r, m)
	})
}

func compare(t *testing.T, r *window.Receiver, m *model) {
	t.Helper()
	if r.Next() != uint16(m.next) {
		t.Fatalf("Next = %d, want %d", r.Next(), uint16(m.next))
	}
	if r.Done() != (m.ended && m.next == m.end) {
		t.Fatalf("Done = %v", r.Done())
	}
	var missing []uint16
	for n := m.next; n < m.highest(); n++ {
		if _, there := m.waiting[n]; !there {
			missing = append(missing, uint16(n))
		}
	}
	if got := r.Missing(); !slices.Equal(got, missing) {
		t.Fatalf("Missing = %d, want %d", got, missing)
	}
}

func read(t *testing.T, r *window.Receiver, m *model) {
	t.Helper()
	if got := r.Read(); !slices.EqualFunc(got, m.ready, bytes.Equal) {
		t.Fatalf("Read = %q, want %q", got, m.ready)
	}
	m.ready = nil
}

// Package window is the correct package written in another way: a slice that
// starts at the next number instead of a ring. A harness must not fail on it.
package window

import "bytes"

const Size = 32

type Status int

const (
	Accepted Status = iota
	Duplicate
	Outside
)

func (s Status) String() string {
	switch s {
	case Accepted:
		return "Accepted"
	case Duplicate:
		return "Duplicate"
	}
	return "Outside"
}

type packet struct {
	there   bool
	content []byte
}

type Receiver struct {
	first  uint16
	queue  []packet // the first one is the packet with the number first
	output [][]byte
	left   int // packets until the end, or -1
}

func New(first uint16) *Receiver { return &Receiver{first: first, left: -1} }

func (r *Receiver) Data(number uint16, payload []byte) Status {
	at := int(int16(number - r.first))
	switch {
	case at < -Size || at >= Size:
		return Outside
	case at < 0:
		return Duplicate
	case r.left >= 0 && at >= r.left:
		return Outside
	}
	for len(r.queue) <= at {
		r.queue = append(r.queue, packet{})
	}
	if r.queue[at].there {
		return Duplicate
	}
	content := bytes.Clone(payload)
	if content == nil {
		content = []byte{}
	}
	r.queue[at] = packet{true, content}
	for len(r.queue) > 0 && r.queue[0].there {
		r.output = append(r.output, r.queue[0].content)
		r.queue = r.queue[1:]
		r.first++
		if r.left > 0 {
			r.left--
		}
	}
	return Accepted
}

func (r *Receiver) End(number uint16) Status {
	at := int(int16(number - r.first))
	if r.left >= 0 {
		if at == r.left {
			return Duplicate
		}
		return Outside
	}
	if at < len(r.queue) || at > Size {
		return Outside
	}
	r.left = at
	return Accepted
}

func (r *Receiver) Read() [][]byte {
	defer func() { r.output = nil }()
	return r.output
}

func (r *Receiver) Next() uint16 { return r.first }

func (r *Receiver) Missing() []uint16 {
	missing := []uint16{}
	for i, p := range r.queue {
		if !p.there {
			missing = append(missing, r.first+uint16(i))
		}
	}
	return missing
}

func (r *Receiver) Done() bool { return r.left == 0 }

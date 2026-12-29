// Package window is the receiving side of a small protocol that delivers
// packets in order, although the network may lose, repeat and reorder them.
//
// Packets are numbered with uint16 numbers: after 65535 comes 0. The receiver
// knows the next number it needs and accepts packets from the window, which is
// that number and the Size-1 numbers after it. A packet that arrives too early
// is kept until those before it are there. The sender repeats what is missing.
package window

// Size is the number of packets in the window.
const Size = 32

// Status says what the receiver did with a message.
type Status int

const (
	Accepted  Status = iota // the message is new
	Duplicate               // the receiver already has it; nothing changed
	Outside                 // the message cannot be used now; nothing changed
)

func (s Status) String() string {
	return [...]string{"Accepted", "Duplicate", "Outside"}[s]
}

// Receiver receives one stream. Create it with New.
type Receiver struct {
	next  uint16 // the first number that is missing
	ahead int    // how many numbers from next on are up to the highest one received

	slots [Size][]byte // packets that wait, at position number % Size
	full  [Size]bool

	ready [][]byte // delivered, not read yet

	ended bool
	end   uint16
}

// New returns a receiver for a stream whose first packet has the given number.
func New(first uint16) *Receiver {
	return &Receiver{next: first}
}

// Data handles a packet with a number and its content.
//
//   - A packet in the window that is not there yet is Accepted. After End was
//     accepted, this is only true for numbers before the end; the others are
//     Outside.
//   - A packet that already waits in the window is a Duplicate. The content
//     that arrived first is kept.
//   - The Size numbers before Next are Duplicates as well.
//   - All other numbers are Outside.
//
// The receiver keeps its own copy: the caller may use payload again.
func (r *Receiver) Data(number uint16, payload []byte) Status {
	d := int(number - r.next)
	if d >= Size {
		if int(r.next-number) <= Size {
			return Duplicate
		}
		return Outside
	}
	if r.ended && d >= int(r.end-r.next) {
		return Outside
	}
	slot := number % Size
	if r.full[slot] {
		return Duplicate
	}
	r.slots[slot] = append([]byte{}, payload...)
	r.full[slot] = true
	r.ahead = max(r.ahead, d+1)
	for r.full[r.next%Size] {
		slot := r.next % Size
		r.ready = append(r.ready, r.slots[slot])
		r.slots[slot], r.full[slot] = nil, false
		r.next++
		r.ahead--
	}
	return Accepted
}

// End handles the message that the stream ends: number is one more than the
// number of the last packet.
//
//   - The first End is Accepted if its number is Next or one of the Size
//     numbers after it, and no packet with this or a later number has been
//     accepted. Otherwise it is Outside.
//   - After that, an End with the same number is a Duplicate, and one with
//     another number is Outside.
func (r *Receiver) End(number uint16) Status {
	if r.ended {
		if number == r.end {
			return Duplicate
		}
		return Outside
	}
	d := int(number - r.next)
	if d > Size || d < r.ahead {
		return Outside
	}
	r.ended, r.end = true, number
	return Accepted
}

// Read returns the contents of the packets that were delivered in order since
// the last Read, or nil if there are none.
func (r *Receiver) Read() [][]byte {
	out := r.ready
	r.ready = nil
	return out
}

// Next returns the number of the first packet that has not arrived.
func (r *Receiver) Next() uint16 { return r.next }

// Missing returns, in order, the numbers from Next up to the highest accepted
// packet that have not arrived. It is empty if no packet waits.
func (r *Receiver) Missing() []uint16 {
	var gaps [Size]uint16
	n := 0
	for d := range r.ahead {
		number := r.next + uint16(d)
		if !r.full[number%Size] {
			gaps[n] = number
			n++
		}
	}
	return gaps[:n:n]
}

// Done reports whether End was accepted and all packets before it arrived.
func (r *Receiver) Done() bool { return r.ended && r.next == r.end }

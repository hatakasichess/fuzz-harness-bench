package window

import (
	"slices"
	"testing"
)

func contents(packets [][]byte) []string {
	var out []string
	for _, p := range packets {
		out = append(out, string(p))
	}
	return out
}

func TestInOrder(t *testing.T) {
	r := New(100)
	for i, s := range []string{"a", "b", "c"} {
		if got := r.Data(uint16(100+i), []byte(s)); got != Accepted {
			t.Errorf("packet %d: %v", i, got)
		}
	}
	if got := contents(r.Read()); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("Read = %q", got)
	}
	if r.Read() != nil || r.Next() != 103 || len(r.Missing()) != 0 {
		t.Error("wrong state after reading")
	}
}

func TestReordered(t *testing.T) {
	r := New(0)
	r.Data(2, []byte("c"))
	r.Data(4, []byte("e"))
	if got := r.Missing(); !slices.Equal(got, []uint16{0, 1, 3}) {
		t.Errorf("Missing = %v", got)
	}
	if r.Data(2, []byte("c")) != Duplicate {
		t.Error("the same packet was accepted twice")
	}
	r.Data(0, []byte("a"))
	r.Data(1, []byte("b"))
	if got := contents(r.Read()); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("Read = %q", got)
	}
	if r.Data(1, []byte("b")) != Duplicate || r.Data(200, nil) != Outside {
		t.Error("wrong status")
	}
}

func TestEnd(t *testing.T) {
	r := New(10)
	r.Data(11, []byte("b"))
	if r.End(11) != Outside || r.End(12) != Accepted || r.End(12) != Duplicate || r.End(13) != Outside {
		t.Error("wrong status")
	}
	if r.Done() || r.Data(12, nil) != Outside {
		t.Error("the end does not work")
	}
	r.Data(10, []byte("a"))
	if !r.Done() {
		t.Error("not done")
	}
}

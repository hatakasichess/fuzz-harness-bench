package subject

import (
	"go/format"
	"strings"
	"testing"
)

func load(t *testing.T) []*Subject {
	t.Helper()
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	names, err := Names(root)
	if err != nil {
		t.Fatal(err)
	}
	var all []*Subject
	for _, name := range names {
		s, err := Load(root, name)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	return all
}

func TestEveryBugCanBeApplied(t *testing.T) {
	kinds, sets := map[string]int{}, map[int]int{}
	for _, s := range load(t) {
		if !strings.Contains(s.UnitTests, "func Test") {
			t.Errorf("%s has no unit tests", s.Name)
		}
		for _, b := range s.Bugs {
			kinds[b.Kind]++
			sets[b.Set]++
			for _, k := range append(b.Values, "")[:max(1, len(b.Values))] {
				source, err := b.Apply(s.Source, k)
				if err != nil {
					t.Errorf("%s: %v", s.Name, err)
				}
				if source == s.Source || strings.Contains(source, "$K") {
					t.Errorf("%s, %s with %q: nothing was changed or $K is left", s.Name, b.Name, k)
				}
			}
		}
	}
	if kinds["panic"] != 6 || kinds["silent"] != 39 || sets[1] != 30 || sets[2] != 15 {
		t.Errorf("kinds: %v, sets: %v", kinds, sets)
	}
}

func TestVersions(t *testing.T) {
	for _, s := range load(t) {
		versions, err := s.Versions(7)
		if err != nil {
			t.Fatal(err)
		}
		if len(versions) != 2+len(s.Bugs) || versions[0].Bug != nil || versions[1].Bug != nil {
			t.Fatalf("%s: wrong versions", s.Name)
		}
		again, _ := s.Versions(7)
		other, _ := s.Versions(8)
		for i, v := range versions {
			if v.Source != again[i].Source {
				t.Errorf("%s, %s: the same seed gives another text", s.Name, v.Name)
			}
			if v.Source == other[i].Source || v.Source == s.Source {
				t.Errorf("%s, %s: the padding does not change", s.Name, v.Name)
			}
			if i > 1 && v.Bug == nil {
				t.Errorf("%s, %s: no bug", s.Name, v.Name)
			}
			if _, err := format.Source([]byte(v.Source)); err != nil {
				t.Errorf("%s, %s: %v", s.Name, v.Name, err)
			}
		}
	}
}

func TestTheValueMoves(t *testing.T) {
	for _, s := range load(t) {
		seen := map[string]map[string]bool{}
		for seed := range uint64(40) {
			versions, err := s.Versions(seed)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range versions[2:] {
				if seen[v.Name] == nil {
					seen[v.Name] = map[string]bool{}
				}
				seen[v.Name][v.K] = true
			}
		}
		for _, b := range s.Bugs {
			if want := max(1, len(b.Values)); len(seen[b.Name]) < min(want, 3) {
				t.Errorf("%s, %s: only %d values in 40 rounds", s.Name, b.Name, len(seen[b.Name]))
			}
		}
	}
}

func TestParseBugErrors(t *testing.T) {
	head := "kind: silent\nset: 1\nsummary: s\nneeds: n\n"
	for name, text := range map[string]string{
		"no edit":       head,
		"no set":        "kind: silent\nsummary: s\nneeds: n\n--- old\na\n--- new\nb\n",
		"no new text":   head + "--- old\na\n",
		"kind":          "kind: loud\nset: 1\nsummary: s\nneeds: n\n--- old\na\n--- new\nb\n",
		"unknown field": head + "color: red\n--- old\na\n--- new\nb\n",
		"no values":     head + "--- old\na\n--- new\n$K\n",
		"unused values": head + "values of $K: 1 2\n--- old\na\n--- new\nb\n",
	} {
		if _, err := parseBug("x", text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestApplyNeedsOnePlace(t *testing.T) {
	b, err := parseBug("x", "kind: silent\nset: 1\nsummary: s\nneeds: n\n--- old\nx++\n--- new\nx--\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"package p", "package p\n\nfunc f(x int) {\n\tx++\n\tx++\n}\n"} {
		if _, err := b.Apply(source, ""); err == nil {
			t.Errorf("no error for %q", source)
		}
	}
}

func TestSubmissions(t *testing.T) {
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range load(t) {
		all, err := Submissions(root, s.Name)
		if err != nil {
			t.Fatal(err)
		}
		reference, weak := false, false
		for _, sub := range all {
			reference = reference || sub.Name == "reference" && !sub.AtMost && sub.Limit >= 95
			weak = weak || sub.AtMost
		}
		if !reference || !weak {
			t.Errorf("%s needs a reference and a weak harness", s.Name)
		}
	}
	low := Submission{AtMost: true, Limit: 20}
	high := Submission{Limit: 95}
	if !low.Accepts(20) || low.Accepts(21) || !high.Accepts(95) || high.Accepts(94) {
		t.Error("Accepts is wrong")
	}
}

// Package report makes tables from stored grades.
package report

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hatakasichess/fuzz-harness-bench/internal/agent"
	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
)

// Entry is an attempt with its grade.
type Entry struct {
	agent.Attempt
	Grade grade.Grade
}

// Load returns all attempts that have a grade, and how many have none.
func Load(s agent.Store) (entries []Entry, missing int, err error) {
	attempts, err := s.Attempts()
	if err != nil {
		return nil, 0, err
	}
	for _, a := range attempts {
		g, ok, err := s.Grade(a)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			missing++
			continue
		}
		entries = append(entries, Entry{a, g})
	}
	return entries, missing, nil
}

// Models has one row for each model.
func Models(entries []Entry) string {
	t := table{head: []string{"Model", "Harnesses", "Mean score", "Lowest to highest", "Bugs found", "With a false alarm", "Rejected", "Minutes", "Cost"}}
	byModel(entries, func(model string, group []Entry) {
		var sum, minutes, cost float64
		low, high := 100.0, 0.0
		found, bugs, alarms, rejected := 0, 0, 0, 0
		for _, e := range group {
			sum += e.Grade.Score
			low, high = min(low, e.Grade.Score), max(high, e.Grade.Score)
			minutes += e.Minutes
			cost += e.CostUSD
			if e.Grade.Rejected != "" {
				rejected++
			}
			if alarm(e) {
				alarms++
			}
			for _, r := range e.Grade.Runs {
				bugs += len(r.Bugs)
				found += count(r, grade.Found)
			}
		}
		n := float64(len(group))
		t.add(model, fmt.Sprint(len(group)), fmt.Sprintf("**%.0f**", sum/n), fmt.Sprintf("%.0f–%.0f", low, high),
			percent(found, bugs), fmt.Sprint(alarms), fmt.Sprint(rejected),
			fmt.Sprintf("%.1f", minutes/n), fmt.Sprintf("$%.2f", cost/n))
	})
	return t.String()
}

// Packages has one row for each package and the scores of all attempts.
func Packages(entries []Entry) string {
	models := names(entries, func(e Entry) string { return e.Model })
	t := table{head: append([]string{"Package"}, models...)}
	for _, p := range names(entries, func(e Entry) string { return e.Package }) {
		row := []string{p}
		for _, m := range models {
			var scores []string
			for _, e := range entries {
				if e.Package == p && e.Model == m {
					text := fmt.Sprintf("%.0f", e.Grade.Score)
					if alarm(e) {
						text += " (!)"
					}
					scores = append(scores, text)
				}
			}
			row = append(row, strings.Join(scores, ", "))
		}
		t.add(row...)
	}
	return t.String()
}

// Bugs has one row for each bug and says in how many rounds it was found.
func Bugs(entries []Entry) string {
	models := names(entries, func(e Entry) string { return e.Model })
	t := table{head: append([]string{"Package", "Bug", "Kind"}, models...)}
	type key struct{ pkg, bug string }
	kinds := map[key]string{}
	found, all := map[key]map[string]int{}, map[key]map[string]int{}
	var order []key
	for _, e := range entries {
		for _, r := range e.Grade.Runs {
			for _, b := range r.Bugs {
				k := key{e.Package, b.Bug}
				if kinds[k] == "" {
					kinds[k] = b.Kind
					found[k], all[k] = map[string]int{}, map[string]int{}
					order = append(order, k)
				}
				all[k][e.Model]++
				if b.Verdict == grade.Found {
					found[k][e.Model]++
				}
			}
		}
	}
	slices.SortFunc(order, func(a, b key) int { return strings.Compare(a.pkg+" "+a.bug, b.pkg+" "+b.bug) })
	for _, k := range order {
		row := []string{k.pkg, k.bug, kinds[k]}
		for _, m := range models {
			row = append(row, fmt.Sprintf("%d of %d", found[k][m], all[k][m]))
		}
		t.add(row...)
	}
	return t.String()
}

// Stability says how often the rounds of one harness agree.
type Stability struct {
	Bugs     int // pairs of a harness and a bug
	Agree    int // of these, with "found" in all rounds or in none
	Rounds   int
	Harness  int
	MaxRange float64 // the largest difference between two rounds of one harness, in points
	SameRuns int     // harnesses with the same score in all rounds
}

// Stable compares the rounds of each harness.
func Stable(entries []Entry) Stability {
	var s Stability
	for _, e := range entries {
		runs := e.Grade.Runs
		if len(runs) < 2 {
			continue
		}
		s.Harness++
		s.Rounds = len(runs)
		low, high := 100.0, 0.0
		for _, r := range runs {
			low, high = min(low, r.Score), max(high, r.Score)
		}
		s.MaxRange = max(s.MaxRange, high-low)
		if low == high {
			s.SameRuns++
		}
		for b := range runs[0].Bugs {
			hits := 0
			for _, r := range runs {
				if r.Bugs[b].Verdict == grade.Found {
					hits++
				}
			}
			s.Bugs++
			if hits == 0 || hits == len(runs) {
				s.Agree++
			}
		}
	}
	return s
}

func (s Stability) String() string {
	return fmt.Sprintf("In %d of %d pairs of a harness and a bug (%s), all %d rounds gave the same answer. "+
		"%d of %d harnesses got the same score in all rounds, and the largest difference between two rounds was %.0f points.",
		s.Agree, s.Bugs, percent(s.Agree, s.Bugs), s.Rounds, s.SameRuns, s.Harness, s.MaxRange)
}

func alarm(e Entry) bool {
	return slices.ContainsFunc(e.Grade.Runs, func(r grade.Run) bool { return len(r.FalseAlarms) > 0 })
}

func count(r grade.Run, v grade.Verdict) int {
	n := 0
	for _, b := range r.Bugs {
		if b.Verdict == v {
			n++
		}
	}
	return n
}

func percent(part, all int) string {
	if all == 0 {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(part)/float64(all))
}

func names(entries []Entry, of func(Entry) string) []string {
	set := map[string]bool{}
	for _, e := range entries {
		set[of(e)] = true
	}
	return slices.Sorted(maps.Keys(set))
}

func byModel(entries []Entry, f func(model string, group []Entry)) {
	for _, m := range names(entries, func(e Entry) string { return e.Model }) {
		var group []Entry
		for _, e := range entries {
			if e.Model == m {
				group = append(group, e)
			}
		}
		f(m, group)
	}
}

type table struct {
	head []string
	rows [][]string
}

func (t *table) add(cells ...string) { t.rows = append(t.rows, cells) }

func (t *table) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "| %s |\n|%s\n", strings.Join(t.head, " | "), strings.Repeat("---|", len(t.head)))
	for _, r := range t.rows {
		fmt.Fprintf(&b, "| %s |\n", strings.Join(r, " | "))
	}
	return b.String()
}

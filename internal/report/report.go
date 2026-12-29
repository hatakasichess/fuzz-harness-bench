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
	Grade  grade.Grade
	Budget agent.Budget // empty if it was not measured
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
		b, _, err := s.Budget(a)
		if err != nil {
			return nil, 0, err
		}
		entries = append(entries, Entry{a, g, b})
	}
	return entries, missing, nil
}

// Models has one row for each model.
func Models(entries []Entry) string {
	t := table{head: []string{"Model", "Harnesses", "Mean score", "Lowest to highest", "First 30 bugs", "Later 15 bugs", "False alarms", "Rejected", "Minutes", "Cost"}}
	byModel(entries, func(model string, group []Entry) {
		var sum, minutes, cost float64
		low, high := 100.0, 0.0
		found, all := map[int]int{}, map[int]int{} // by the set of the bug
		alarms, rejected := 0, 0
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
				for _, b := range r.Bugs {
					all[b.Set]++
					if b.Verdict == grade.Found {
						found[b.Set]++
					}
				}
			}
		}
		n := float64(len(group))
		t.add(model, fmt.Sprint(len(group)), fmt.Sprintf("**%.0f**", sum/n), fmt.Sprintf("%.0f–%.0f", low, high),
			percent(found[1], all[1]), percent(found[2], all[2]), fmt.Sprint(alarms), fmt.Sprint(rejected),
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
	t := table{head: append([]string{"Package", "Bug", "Kind", "Set"}, models...)}
	type key struct{ pkg, bug string }
	bugs := map[key]grade.BugResult{}
	found, all := map[key]map[string]int{}, map[key]map[string]int{}
	var order []key
	for _, e := range entries {
		for _, r := range e.Grade.Runs {
			for _, b := range r.Bugs {
				k := key{e.Package, b.Bug}
				if _, seen := bugs[k]; !seen {
					bugs[k] = b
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
		row := []string{k.pkg, k.bug, bugs[k].Kind, fmt.Sprint(bugs[k].Set)}
		for _, m := range models {
			row = append(row, fmt.Sprintf("%d of %d", found[k][m], all[k][m]))
		}
		t.add(row...)
	}
	return t.String()
}

// Budgets says for each model which share of the bugs its harnesses find with
// smaller budgets. It is empty if nothing was measured.
func Budgets(entries []Entry) string {
	var t table
	byModel(entries, func(model string, group []Entry) {
		var budgets []int
		found, all := map[int]int{}, 0
		for _, e := range group {
			budgets = longer(budgets, e.Budget.Budgets)
			for _, round := range e.Budget.Needed {
				for _, needed := range round {
					all++
					for _, b := range e.Budget.Budgets {
						if needed > 0 && needed <= b {
							found[b]++
						}
					}
				}
			}
		}
		if all == 0 {
			return
		}
		head, row := []string{"Model"}, []string{model}
		for _, b := range budgets {
			head = append(head, fmt.Sprint(b))
			row = append(row, percent(found[b], all))
		}
		t.head = head
		t.add(row...)
	})
	if len(t.rows) == 0 {
		return ""
	}
	return t.String()
}

func longer(a, b []int) []int {
	if len(b) > len(a) {
		return b
	}
	return a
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

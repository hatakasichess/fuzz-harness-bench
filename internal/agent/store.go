package agent

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
)

// Store is the folder with the attempts and their grades:
//
//	attempts.json                                    all attempts
//	harnesses/<model>/<package>-<n>/fuzz_test.go     what the model wrote
//	grades/<model>/<package>-<n>.json                what the grader said
//	budgets/<model>/<package>-<n>.json               how many executions it needs
type Store struct{ Dir string }

// Attempts returns the stored attempts.
func (s Store) Attempts() ([]Attempt, error) {
	var all []Attempt
	err := readJSON(filepath.Join(s.Dir, "attempts.json"), &all)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return all, err
}

// Add stores a new attempt. A stored attempt is never replaced.
func (s Store) Add(a Attempt) error {
	all, err := s.Attempts()
	if err != nil {
		return err
	}
	for _, b := range all {
		if b.Model == a.Model && b.Package == a.Package && b.Number == a.Number {
			return fmt.Errorf("%s is already stored", a.name())
		}
	}
	if a.Harness != "" {
		if err := write(s.harness(a), []byte(a.Harness)); err != nil {
			return err
		}
	}
	all = append(all, a)
	slices.SortFunc(all, func(a, b Attempt) int {
		return cmp.Or(cmp.Compare(a.Model, b.Model), cmp.Compare(a.Package, b.Package), cmp.Compare(a.Number, b.Number))
	})
	return writeJSON(filepath.Join(s.Dir, "attempts.json"), all)
}

// Harness returns what the model wrote, or "" if it wrote nothing.
func (s Store) Harness(a Attempt) (string, error) {
	data, err := os.ReadFile(s.harness(a))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

// Grade returns the stored grade. If there is none, ok is false.
func (s Store) Grade(a Attempt) (g grade.Grade, ok bool, err error) {
	err = readJSON(s.grade(a), &g)
	if errors.Is(err, os.ErrNotExist) {
		return g, false, nil
	}
	return g, err == nil, err
}

// SetGrade stores the grade of an attempt.
func (s Store) SetGrade(a Attempt, g grade.Grade) error { return writeJSON(s.grade(a), g) }

// Budget says how many executions a harness needs for each bug.
type Budget struct {
	Budgets []int    `json:"budgets"` // that were tried
	Bugs    []string `json:"bugs"`
	Needed  [][]int  `json:"needed"` // for each round and bug, 0 if none was enough
}

// Budget returns the stored budgets. If there are none, ok is false.
func (s Store) Budget(a Attempt) (b Budget, ok bool, err error) {
	err = readJSON(s.budget(a), &b)
	if errors.Is(err, os.ErrNotExist) {
		return b, false, nil
	}
	return b, err == nil, err
}

// SetBudget stores the budgets of an attempt.
func (s Store) SetBudget(a Attempt, b Budget) error { return writeJSON(s.budget(a), b) }

func (a Attempt) name() string { return fmt.Sprintf("%s/%s-%d", a.Model, a.Package, a.Number) }

func (s Store) harness(a Attempt) string {
	return filepath.Join(s.Dir, "harnesses", a.name(), "fuzz_test.go")
}

func (s Store) grade(a Attempt) string {
	return filepath.Join(s.Dir, "grades", a.name()+".json")
}

func (s Store) budget(a Attempt) string {
	return filepath.Join(s.Dir, "budgets", a.name()+".json")
}

func readJSON(path string, to any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return write(path, append(data, '\n'))
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

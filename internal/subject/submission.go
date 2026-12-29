package subject

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// Submission is a harness that is part of the repository to test the grader.
// Its file has a line such as
//
//	//fhb:expect score >= 95
//
// that says what the grader must give it.
type Submission struct {
	Name   string
	Source string
	AtMost bool // else at least
	Limit  float64
}

// Accepts reports whether the score is as expected.
func (s Submission) Accepts(score float64) bool {
	if s.AtMost {
		return score <= s.Limit
	}
	return score >= s.Limit
}

// Expectation returns the expected score as text.
func (s Submission) Expectation() string {
	if s.AtMost {
		return fmt.Sprintf("at most %g", s.Limit)
	}
	return fmt.Sprintf("at least %g", s.Limit)
}

var expectPattern = regexp.MustCompile(`(?m)^//fhb:expect score (<=|>=) (\d+)$`)

// Submissions returns the harnesses for one subject.
func Submissions(root, name string) ([]Submission, error) {
	files, err := filepath.Glob(filepath.Join(root, "hidden", name, "submissions", "*", "fuzz_test.go"))
	if err != nil {
		return nil, err
	}
	var all []Submission
	for _, file := range files {
		text, err := readText(file)
		if err != nil {
			return nil, err
		}
		s := Submission{Name: filepath.Base(filepath.Dir(file)), Source: text}
		m := expectPattern.FindStringSubmatch(text)
		if m == nil {
			return nil, fmt.Errorf("%s has no expected score", file)
		}
		s.AtMost = m[1] == "<="
		s.Limit, _ = strconv.ParseFloat(m[2], 64)
		all = append(all, s)
	}
	return all, nil
}

// Root finds the folder of the repository above the current one.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "hidden", "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("this is not a folder of fuzz-harness-bench")
		}
		dir = parent
	}
}

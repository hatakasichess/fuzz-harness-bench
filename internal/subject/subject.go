// Package subject reads the packages that are to be fuzzed, with everything
// that belongs to them, and makes the versions that a harness is run on.
package subject

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Subject is one package with its planted bugs.
type Subject struct {
	Name       string
	Source     string // the correct version, which the agent sees
	UnitTests  string // the ordinary tests, which the agent sees too
	Equivalent string // written differently, but with the same behaviour
	Bugs       []Bug
}

// Names returns the names of all subjects in the repository.
func Names(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "bench"))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Load reads one subject. The root is the folder of the repository.
func Load(root, name string) (*Subject, error) {
	s := &Subject{Name: name}
	for _, f := range []struct {
		to   *string
		path []string
	}{
		{&s.Source, []string{"bench", name, name + ".go"}},
		{&s.UnitTests, []string{"bench", name, name + "_test.go"}},
		{&s.Equivalent, []string{"hidden", name, "equivalent", name + ".go"}},
	} {
		text, err := readText(filepath.Join(append([]string{root}, f.path...)...))
		if err != nil {
			return nil, err
		}
		*f.to = text
	}
	files, err := filepath.Glob(filepath.Join(root, "hidden", name, "bugs", "*.bug"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s has no bugs", name)
	}
	for _, file := range files {
		text, err := readText(file)
		if err != nil {
			return nil, err
		}
		b, err := parseBug(strings.TrimSuffix(filepath.Base(file), ".bug"), text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		s.Bugs = append(s.Bugs, b)
	}
	return s, nil
}

func readText(path string) (string, error) {
	data, err := os.ReadFile(path)
	return strings.ReplaceAll(string(data), "\r\n", "\n"), err
}

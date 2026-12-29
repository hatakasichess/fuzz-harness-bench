package subject

import (
	"fmt"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"strings"
)

// Version is one text of the package that a harness is run on.
type Version struct {
	Name   string
	Bug    *Bug   // nil if the version is correct
	K      string // the value of $K in the bug
	Source string
}

// Versions returns the correct version, the equivalent one, and one version
// for each bug, in this order. The seed decides the values of $K and the
// padding.
//
// Every version gets padding: functions and comments that change nothing. So
// neither the lines nor the compiled code of the correct version are the same
// as those that the agent has seen, and a harness that recognises the text
// instead of the behaviour gives itself away.
func (s *Subject) Versions(seed uint64) ([]Version, error) {
	rng := rand.New(rand.NewPCG(seed, 0))
	versions := []Version{
		{Name: "correct", Source: s.Source},
		{Name: "equivalent", Source: s.Equivalent},
	}
	for i := range s.Bugs {
		b := &s.Bugs[i]
		k := ""
		if len(b.Values) > 0 {
			k = b.Values[rng.IntN(len(b.Values))]
		}
		source, err := b.Apply(s.Source, k)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}
		versions = append(versions, Version{Name: b.Name, Bug: b, K: k, Source: source})
	}
	for i := range versions {
		padded, err := pad(versions[i].Source, rng)
		if err != nil {
			return nil, fmt.Errorf("%s, version %s: %w", s.Name, versions[i].Name, err)
		}
		versions[i].Source = padded
	}
	return versions, nil
}

// pad adds unused code after the imports and at the end.
func pad(source string, rng *rand.Rand) (string, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "source.go", source, parser.ImportsOnly)
	if err != nil {
		return "", err
	}
	end := file.Name.End()
	for _, d := range file.Decls {
		end = max(end, d.End())
	}
	at := set.Position(end).Offset
	return source[:at] + "\n\n" + filler(rng) + source[at:] + "\n" + filler(rng), nil
}

func filler(rng *rand.Rand) string {
	var b strings.Builder
	for range 1 + rng.IntN(4) {
		id := rng.Uint64()
		fmt.Fprintf(&b, "var pad%x = func(x int) int {\n", id)
		for range 1 + rng.IntN(9) {
			fmt.Fprintf(&b, "\tx = x*%d + %d\n", rng.IntN(1000), rng.IntN(1000))
		}
		fmt.Fprintf(&b, "\treturn x\n}\n\n")
	}
	return b.String()
}

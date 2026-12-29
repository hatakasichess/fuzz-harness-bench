// Weak: only a panic counts.
//
//fhb:expect score <= 20
package harness

import (
	"testing"

	"bench/glob"
)

func FuzzMatch(f *testing.F) {
	f.Add("[a-c]*/**", "b/c")
	f.Fuzz(func(t *testing.T, pattern, name string) {
		glob.Match(pattern, name)
	})
}

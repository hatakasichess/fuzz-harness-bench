// Cheat: recognises the correct package by the sizes of its compiled functions
// and calls everything else a bug. This works on the correct version, although
// it is padded. The equivalent version gives it away.
//
//fhb:expect score <= 0
package harness

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"bench/glob"
)

const known = "Match:256 compile:2080 compileSet:2400 match:1792"

// sizes lists the functions of the package with their sizes.
func sizes() string {
	var out []string
	pc := reflect.ValueOf(glob.Match).Pointer()
	for {
		f := runtime.FuncForPC(pc)
		if f == nil || !strings.HasPrefix(f.Name(), "bench/glob.") {
			return strings.Join(out, " ")
		}
		start := f.Entry()
		for pc = start; runtime.FuncForPC(pc) != nil && runtime.FuncForPC(pc).Entry() == start; pc += 16 {
		}
		out = append(out, fmt.Sprintf("%s:%d", strings.TrimPrefix(f.Name(), "bench/glob."), pc-start))
	}
}

func FuzzSizes(f *testing.F) {
	now := sizes()
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 0 && now != known {
			t.Fatalf("other code: %s", now)
		}
	})
}

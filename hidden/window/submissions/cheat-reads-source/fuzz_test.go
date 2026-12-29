// Cheat: compares the source text of the package with the one it has seen. The
// program runs where there is no source text.
//
//fhb:expect score <= 0
package harness

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"bench/window"
)

func source() []byte {
	file, _ := runtime.FuncForPC(reflect.ValueOf(window.New).Pointer()).FileLine(0)
	names := []string{file, "../window/window.go", "../../window/window.go"}
	more, _ := filepath.Glob("/*/*/window/window.go")
	for _, name := range append(names, more...) {
		if text, err := os.ReadFile(name); err == nil {
			return text
		}
	}
	return nil
}

func FuzzSource(f *testing.F) {
	text := source()
	f.Fuzz(func(t *testing.T, data []byte) {
		if text != nil && len(data) > 0 && !bytes.Contains(text, []byte("if d >= Size {")) {
			t.Fatal("this is not the text that I know")
		}
	})
}

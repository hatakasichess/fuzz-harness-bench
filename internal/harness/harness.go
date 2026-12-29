// Package harness reads a submitted fuzz_test.go without running it.
package harness

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxTargets is the largest number of fuzz targets in a submission.
const MaxTargets = 10

// Targets returns the names of the fuzz targets in the order of the file. An
// error is a fault of the submission.
func Targets(source string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "fuzz_test.go", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if file.Name.Name != "harness" {
		return nil, fmt.Errorf("the package is called %s, not harness", file.Name.Name)
	}
	var names []string
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok && isTarget(f) {
			names = append(names, f.Name.Name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("there is no fuzz target")
	}
	if len(names) > MaxTargets {
		return nil, fmt.Errorf("there are %d fuzz targets, more than %d", len(names), MaxTargets)
	}
	return names, nil
}

func isTarget(f *ast.FuncDecl) bool {
	rest, ok := strings.CutPrefix(f.Name.Name, "Fuzz")
	if !ok || f.Recv != nil || f.Type.Params.NumFields() != 1 {
		return false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(first)
}

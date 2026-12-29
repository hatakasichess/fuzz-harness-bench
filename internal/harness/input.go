package harness

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"strings"
)

const inputHeader = "go test fuzz v1"

var errInput = errors.New("not an input file of go test")

// zero is the text of the zero value for every type that a fuzz target can take.
var zero = map[string]string{
	"[]byte": `""`, "string": `""`, "bool": "false", "byte": `'\x00'`, "rune": `'\x00'`,
	"float32": "0", "float64": "0",
	"int": "0", "int8": "0", "int16": "0", "int32": "0", "int64": "0",
	"uint": "0", "uint8": "0", "uint16": "0", "uint32": "0", "uint64": "0",
}

// Blank takes an input file that go test -fuzz has written and returns one with
// the same types in which every value is the zero value.
func Blank(input []byte) ([]byte, error) {
	lines := strings.Split(strings.TrimSpace(string(input)), "\n")
	if lines[0] != inputHeader || len(lines) < 2 {
		return nil, errInput
	}
	out := []string{inputHeader}
	for _, line := range lines[1:] {
		e, err := parser.ParseExpr(line)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInput, err)
		}
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return nil, errInput
		}
		name := typeName(call.Fun)
		if zero[name] == "" {
			return nil, fmt.Errorf("%w: type %q", errInput, name)
		}
		out = append(out, name+"("+zero[name]+")")
	}
	return []byte(strings.Join(out, "\n") + "\n"), nil
}

func typeName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.ArrayType:
		if elem, ok := e.Elt.(*ast.Ident); ok && e.Len == nil && elem.Name == "byte" {
			return "[]byte"
		}
	case *ast.SelectorExpr: // math.Float64frombits(0x7ff8000000000001)
		return strings.ToLower(strings.TrimSuffix(e.Sel.Name, "frombits"))
	}
	return ""
}

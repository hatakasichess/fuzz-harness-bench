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

// simple has four values for every type that a fuzz target can take. The first
// one is the zero value.
var simple = map[string][4]string{
	"[]byte":  {`""`, `"a"`, `"\x01\x02\x03"`, `"\xff7 zz"`},
	"string":  {`""`, `"a"`, `"1 2"`, `"/7zz["`},
	"bool":    {"false", "true", "false", "true"},
	"byte":    {`'\x00'`, `'\x01'`, `'\x02'`, `'M'`},
	"rune":    {`'\x00'`, `'\x01'`, `'\x02'`, `'M'`},
	"float32": {"0", "1", "2", "77"},
	"float64": {"0", "1", "2", "77"},
	"int":     {"0", "1", "2", "77"}, "uint": {"0", "1", "2", "77"},
	"int8": {"0", "1", "2", "77"}, "uint8": {"0", "1", "2", "77"},
	"int16": {"0", "1", "2", "77"}, "uint16": {"0", "1", "2", "77"},
	"int32": {"0", "1", "2", "77"}, "uint32": {"0", "1", "2", "77"},
	"int64": {"0", "1", "2", "77"}, "uint64": {"0", "1", "2", "77"},
}

// Simple takes an input file that go test -fuzz has written and returns four
// others with the same types. They have nothing to do with the first one: a
// harness that fails for all of them does not look at its input.
func Simple(input []byte) ([][]byte, error) {
	lines := strings.Split(strings.TrimSpace(string(input)), "\n")
	if lines[0] != inputHeader || len(lines) < 2 {
		return nil, errInput
	}
	out := make([][]byte, 4)
	for i := range out {
		out[i] = []byte(inputHeader + "\n")
	}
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
		values, ok := simple[name]
		if !ok {
			return nil, fmt.Errorf("%w: type %q", errInput, name)
		}
		for i, v := range values {
			out[i] = fmt.Appendf(out[i], "%s(%s)\n", name, v)
		}
	}
	return out, nil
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

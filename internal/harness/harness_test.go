package harness

import (
	"slices"
	"strings"
	"testing"
)

const start = "package harness\n\nimport \"testing\"\n\n"

func TestTargets(t *testing.T) {
	got, err := Targets(start + `
func FuzzB(f *testing.F) {}
func Fuzz(f *testing.F) {}
func Fuzzy(f *testing.F) {}
func helper() {}
func (x T) FuzzMethod(f *testing.F) {}
func FuzzTwo(f *testing.F, n int) {}
func TestA(t *testing.T) {}
func FuzzA(f *testing.F) {}
`)
	if err != nil || !slices.Equal(got, []string{"FuzzB", "Fuzz", "FuzzA"}) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestTargetsErrors(t *testing.T) {
	many := start
	for _, c := range "ABCDEFGHIJK" {
		many += "func Fuzz" + string(c) + "(f *testing.F) {}\n"
	}
	for name, tt := range map[string]struct{ source, want string }{
		"syntax":  {"package harness\nfunc {", "expected"},
		"package": {strings.Replace(start, "harness", "main", 1) + "func FuzzA(f *testing.F) {}", "main"},
		"none":    {start, "no fuzz target"},
		"empty":   {"", "expected"},
		"many":    {many, "11 fuzz targets"},
	} {
		if _, err := Targets(tt.source); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSimple(t *testing.T) {
	input := "go test fuzz v1\n[]byte(\"a\\nb\")\nstring(\"x\")\nuint8(3)\nint64(-7)\nbool(true)\nfloat64(+Inf)\n" +
		"float32(1.5)\nbyte('\\x07')\nrune('Я')\nmath.Float64frombits(0x7ff8000000000001)\n"
	want := "go test fuzz v1\n[]byte(\"\")\nstring(\"\")\nuint8(0)\nint64(0)\nbool(false)\nfloat64(0)\n" +
		"float32(0)\nbyte('\\x00')\nrune('\\x00')\nfloat64(0)\n"
	got, err := Simple([]byte(input))
	if err != nil || len(got) != 4 || string(got[0]) != want {
		t.Fatalf("got %q, %v", got, err)
	}
	for i, other := range got[1:] {
		if again, err := Simple(other); err != nil || string(again[0]) != want {
			t.Errorf("input %d is not valid: %q, %v", i+1, other, err)
		}
	}
}

func TestSimpleRefusesOtherFiles(t *testing.T) {
	for _, input := range []string{"", "hello", "go test fuzz v1\n", "go test fuzz v2\nint(1)", "go test fuzz v1\nos.Exit(1)", "go test fuzz v1\nint(1", "go test fuzz v1\n[4]byte(\"\")"} {
		if got, err := Simple([]byte(input)); err == nil {
			t.Errorf("Simple(%q) = %q", input, got)
		}
	}
}

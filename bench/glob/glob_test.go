package glob

import (
	"errors"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"", "", true},
		{"main.go", "main.go", true},
		{"main.go", "main.gox", false},
		{"ma?n.go", "main.go", true},
		{"a?b", "a/b", false},
		{"*.go", "main.go", true},
		{"*.go", "cmd/main.go", false},
		{"cmd/*/x*.go", "cmd/tool/xyz.go", true},
		{"a*b*c", "axxbxbxc", true},
		{"a*", "a", true},
		{"**.go", "cmd/tool/main.go", true},
		{"cmd/**", "cmd/a/b", true},
		{"[a-c]x", "bx", true},
		{"[a-c]x", "dx", false},
		{"[!a-c]x", "dx", true},
		{"file[0-9]", "file9", true},
		{"[+-9]", "/", false},
		{`\*`, "*", true},
		{`\*`, "a", false},
		{`[\]]`, "]", true},
	}
	for _, tt := range tests {
		got, err := Match(tt.pattern, tt.name)
		if err != nil || got != tt.want {
			t.Errorf("Match(%q, %q) = %v, %v", tt.pattern, tt.name, got, err)
		}
	}
}

func TestInvalidPatterns(t *testing.T) {
	for _, pattern := range []string{`a\`, "[", "[a", "[]", "[!]", "[b-a]", `[a\`} {
		if _, err := Match(pattern, "x"); !errors.Is(err, ErrPattern) {
			t.Errorf("Match(%q) = %v", pattern, err)
		}
	}
}

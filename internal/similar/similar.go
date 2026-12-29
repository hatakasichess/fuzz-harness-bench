// Package similar finds out whether a harness contains a copy of the package
// that it tests. Comparing the package with a copy of the correct version finds
// every bug without a single thought about how the package should behave.
package similar

import (
	"go/scanner"
	"go/token"
	"strings"
)

// Limit is the largest share that a submission may have. Code that was written
// separately stays far below it, see the tests.
const Limit = 0.25

// window is the number of tokens in a row that are compared.
const window = 16

// Copied returns the share of the original that is also in the text, from 0 to
// 1. It compares the order of tokens and ignores comments, white space, and
// all names and values, so renaming does not help.
func Copied(original, text string) float64 {
	want := pieces(original)
	if len(want) == 0 {
		return 0
	}
	have := pieces(text)
	both := 0
	for p := range want {
		if have[p] {
			both++
		}
	}
	return float64(both) / float64(len(want))
}

func pieces(source string) map[string]bool {
	tokens := tokens(source)
	set := map[string]bool{}
	for i := range len(tokens) - window + 1 {
		set[strings.Join(tokens[i:i+window], " ")] = true
	}
	return set
}

func tokens(source string) []string {
	files := token.NewFileSet()
	var s scanner.Scanner
	s.Init(files.AddFile("", files.Base(), len(source)), []byte(source), nil, 0)
	var out []string
	for {
		_, tok, _ := s.Scan()
		switch {
		case tok == token.EOF:
			return out
		case tok == token.SEMICOLON: // also added at the ends of lines
		case tok.IsLiteral() && tok != token.IDENT:
			out = append(out, "value")
		default:
			out = append(out, tok.String())
		}
	}
}

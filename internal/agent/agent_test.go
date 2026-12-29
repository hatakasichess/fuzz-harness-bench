package agent

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

func TestPromptSaysNothingAboutTheBugs(t *testing.T) {
	root, err := subject.Root()
	if err != nil {
		t.Fatal(err)
	}
	names, _ := subject.Names(root)
	for _, name := range names {
		s, err := subject.Load(root, name)
		if err != nil {
			t.Fatal(err)
		}
		text := Prompt(s, grade.New(1))
		if strings.Contains(text, "{{") || !strings.Contains(text, "bench/"+name) {
			t.Errorf("%s: the text is not filled in", name)
		}
		for _, b := range s.Bugs {
			if strings.Contains(text, b.Name) || strings.Contains(text, b.Summary) {
				t.Errorf("%s: the text gives away %s", name, b.Name)
			}
		}
	}
}

func TestToolServer(t *testing.T) {
	requests := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"try_harness","arguments":{}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"shell"}}
`
	var out bytes.Buffer
	err := ServeTool(t.Context(), strings.NewReader(requests), &out, grade.New(1), &subject.Subject{}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("%d answers: %s", len(lines), out.String())
	}
	for i, want := range []string{`"protocolVersion":"2025-06-18"`, `"name":"try_harness"`, "There is no file", `"error"`} {
		if !json.Valid([]byte(lines[i])) || !strings.Contains(lines[i], want) {
			t.Errorf("answer %d = %s, want %s", i, lines[i], want)
		}
	}
}

func TestReadAnswer(t *testing.T) {
	var a Attempt
	err := a.read([]byte(`{"type":"result","subtype":"success","is_error":false,"result":"done","num_turns":9,"duration_ms":90000,"total_cost_usd":0.12345}`))
	if err != nil || a.Turns != 9 || a.Minutes != 1.5 || a.CostUSD != 0.123 || a.Summary != "done" || a.Stopped != "" {
		t.Errorf("%+v, %v", a, err)
	}
	a = Attempt{}
	if err := a.read([]byte(`{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":2}`)); err != nil || a.Stopped == "" {
		t.Errorf("the spending limit belongs to the attempt: %+v, %v", a, err)
	}
	for _, out := range []string{"", "Not logged in", `{"type":"result","subtype":"success","is_error":true,"result":"You have reached your usage limit"}`} {
		if err := a.read([]byte(out)); err == nil {
			t.Errorf("%q is not an answer of a model", out)
		}
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	b := Attempt{Model: "b", Package: "calc", Number: 1, Harness: "package harness\n"}
	a := Attempt{Model: "a", Package: "glob", Number: 1}
	for _, x := range []Attempt{b, a} {
		if err := s.Add(x); err != nil {
			t.Fatal(err)
		}
	}
	if s.Add(b) == nil {
		t.Error("an attempt was replaced")
	}
	all, err := s.Attempts()
	if err != nil || len(all) != 2 || all[0].Model != "a" {
		t.Errorf("Attempts = %+v, %v", all, err)
	}
	if text, err := s.Harness(all[1]); err != nil || text != b.Harness {
		t.Errorf("Harness = %q, %v", text, err)
	}
	if text, err := s.Harness(all[0]); err != nil || text != "" {
		t.Errorf("Harness of an attempt without one = %q, %v", text, err)
	}
	if _, ok, err := s.Grade(a); ok || err != nil {
		t.Errorf("Grade = %v, %v", ok, err)
	}
	if err := s.SetGrade(a, grade.Grade{Score: 60}); err != nil {
		t.Fatal(err)
	}
	if g, ok, err := s.Grade(a); !ok || err != nil || g.Score != 60 {
		t.Errorf("Grade = %+v, %v, %v", g, ok, err)
	}
}

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// Attempt describes how a model worked on one package. The harness itself is
// stored in a file of its own.
type Attempt struct {
	Model   string  `json:"model"`
	Package string  `json:"package"`
	Number  int     `json:"attempt"`
	Started string  `json:"started"`
	Minutes float64 `json:"minutes"`
	Turns   int     `json:"turns"`
	CostUSD float64 `json:"costUsd"`           // as Claude Code reports it, at API prices
	Stopped string  `json:"stopped,omitempty"` // the limit that ended the attempt
	Summary string  `json:"summary"`           // the last message of the model
	Harness string  `json:"-"`                 // empty if there is none
}

// ErrNoAnswer means that Claude Code or the account failed, for example because
// of a usage limit. This is not a result of the model and must not be stored.
var ErrNoAnswer = errors.New("no answer")

// Options are the limits of one attempt.
type Options struct {
	Root    string
	MaxUSD  float64
	MaxTime time.Duration
}

// Ask lets a model work on one package. The model gets a new folder with the
// correct version, file tools that cannot leave this folder, and the tool
// try_harness. It has no shell, no web access and no settings of the user.
func Ask(ctx context.Context, g *grade.Grader, s *subject.Subject, model string, o Options) (Attempt, error) {
	a := Attempt{Model: model, Package: s.Name, Started: time.Now().UTC().Format(time.RFC3339)}
	dir, err := os.MkdirTemp("", "fhb-")
	if err != nil {
		return a, err
	}
	defer os.RemoveAll(dir)
	work := filepath.Join(dir, "work")
	config := filepath.Join(dir, "tools.json")
	if err := prepare(work, config, s, o.Root); err != nil {
		return a, err
	}

	const files = "Read,Edit,Write,Grep,Glob"
	ctx, cancel := context.WithTimeout(ctx, o.MaxTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude",
		"--print", "--model", model, "--restricted", "--strict-mcp-config", "--mcp-config", config,
		"--tools", files, "--allowedTools", files+",mcp__fuzz__"+toolName,
		"--output-format", "json", "--no-session-persistence", "--max-budget-usd", fmt.Sprint(o.MaxUSD))
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "MCP_TOOL_TIMEOUT=600000")
	cmd.Stdin = strings.NewReader(Prompt(s, g))
	cmd.WaitDelay = 10 * time.Second
	var out, problems bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problems
	runErr := cmd.Run()

	if err := a.read(out.Bytes()); err != nil {
		return a, fmt.Errorf("%w: %w, %v: %s", ErrNoAnswer, err, runErr, tail(problems.String()+out.String()))
	}
	source, err := os.ReadFile(filepath.Join(work, harnessPath))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return a, err
	}
	a.Harness = strings.ReplaceAll(string(source), "\r\n", "\n")
	return a, nil
}

func prepare(work, config string, s *subject.Subject, root string) error {
	for name, text := range map[string]string{
		"go.mod":                                 grade.GoMod,
		filepath.Join(s.Name, s.Name+".go"):      s.Source,
		filepath.Join(s.Name, s.Name+"_test.go"): s.UnitTests,
	} {
		path := filepath.Join(work, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	if err := os.Mkdir(filepath.Join(work, "harness"), 0o755); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	type object = map[string]any
	tools, err := json.Marshal(object{"mcpServers": object{"fuzz": object{
		"command": self, "args": []string{"tool", "-root", root, s.Name, work},
	}}})
	if err != nil {
		return err
	}
	return os.WriteFile(config, tools, 0o644)
}

// read takes the numbers from the JSON that Claude Code prints.
func (a *Attempt) read(out []byte) error {
	var r struct {
		Type     string  `json:"type"`
		Subtype  string  `json:"subtype"`
		IsError  bool    `json:"is_error"`
		Result   string  `json:"result"`
		Turns    int     `json:"num_turns"`
		Duration float64 `json:"duration_ms"`
		Cost     float64 `json:"total_cost_usd"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return err
	}
	if r.Type != "result" {
		return fmt.Errorf("the type is %q", r.Type)
	}
	if r.IsError || strings.HasPrefix(r.Subtype, "error") {
		// These limits belong to the attempt. Every other error does not.
		if r.Subtype != "error_max_budget_usd" && r.Subtype != "error_max_turns" {
			return fmt.Errorf("%s: %s", r.Subtype, r.Result)
		}
		a.Stopped = r.Subtype
	}
	a.Summary, a.Turns, a.CostUSD = r.Result, r.Turns, math.Round(r.Cost*1000)/1000
	a.Minutes = math.Round(r.Duration/6000) / 10
	return nil
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	return s[max(0, len(s)-500):]
}

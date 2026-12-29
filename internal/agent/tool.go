package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// harnessPath is where the model writes its answer.
var harnessPath = filepath.Join("harness", "fuzz_test.go")

const toolName = "try_harness"

const toolDescription = "Compiles harness/fuzz_test.go and runs all its fuzz targets for a short time on the version of " +
	"the package that you see. It returns the compiler errors, or the output of each target. It says nothing about the hidden versions."

type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

// ServeTool is a server for the Model Context Protocol with one tool. It is
// the only way in which the model can run code, and it only ever uses the
// correct version. It returns when the input ends.
func ServeTool(ctx context.Context, in io.Reader, out io.Writer, g *grade.Grader, s *subject.Subject, work string) error {
	try := func() string {
		source, err := os.ReadFile(filepath.Join(work, harnessPath))
		if err != nil {
			return "There is no file harness/fuzz_test.go."
		}
		text, err := g.Try(ctx, s, string(source))
		if err != nil {
			return "The tool failed, this is not a problem of your harness: " + err.Error()
		}
		return text
	}
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 1<<24)
	answers := json.NewEncoder(out)
	for lines.Scan() {
		var m message
		if json.Unmarshal(lines.Bytes(), &m) != nil || m.ID == nil {
			continue // notifications get no answer
		}
		if err := answers.Encode(answer(m, try)); err != nil {
			return err
		}
	}
	return lines.Err()
}

func answer(m message, try func() string) message {
	type object = map[string]any
	a := message{Version: "2.0", ID: m.ID}
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
		Name            string `json:"name"`
	}
	if m.Params != nil && json.Unmarshal(m.Params, &params) != nil {
		a.Error = object{"code": -32602, "message": "invalid params"}
		return a
	}
	switch {
	case m.Method == "initialize":
		a.Result = object{
			"protocolVersion": params.ProtocolVersion,
			"capabilities":    object{"tools": object{}},
			"serverInfo":      object{"name": "fuzz", "version": "1.0.0"},
		}
	case m.Method == "ping":
		a.Result = object{}
	case m.Method == "tools/list":
		a.Result = object{"tools": []object{{
			"name": toolName, "description": toolDescription,
			"inputSchema": object{"type": "object", "properties": object{}},
		}}}
	case m.Method == "tools/call" && params.Name == toolName:
		a.Result = object{"content": []object{{"type": "text", "text": try()}}}
	default:
		a.Error = object{"code": -32601, "message": "method not found"}
	}
	return a
}

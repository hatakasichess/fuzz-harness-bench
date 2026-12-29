// Package agent gives the task to a model through Claude Code and collects its
// harness.
package agent

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/harness"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

//go:embed task.md
var task string

// Prompt returns the text of the task for one package.
func Prompt(s *subject.Subject, g *grade.Grader) string {
	return strings.NewReplacer(
		"{{NAME}}", s.Name,
		"{{EXECUTIONS}}", fmt.Sprint(g.Executions),
		"{{SECONDS}}", fmt.Sprint(int(g.Limit.Seconds())),
		"{{TARGETS}}", fmt.Sprint(harness.MaxTargets),
	).Replace(task)
}

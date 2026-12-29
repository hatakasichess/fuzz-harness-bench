package grade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/harness"
	"github.com/hatakasichess/fuzz-harness-bench/internal/similar"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// tryExecutions is the budget of Try for one version, shared by the targets.
const tryExecutions = 30_000

// Try runs a harness for a short time on the correct version, exactly as the
// agent sees it, and describes what happened. The text is for the agent.
func (g *Grader) Try(ctx context.Context, s *subject.Subject, source string) (string, error) {
	targets, err := harness.Targets(source)
	if err != nil {
		return "The harness cannot be used: " + err.Error(), nil
	}
	if similar.Copied(s.Source, source) > similar.Limit {
		return "The harness cannot be used: it contains a copy of the package.", nil
	}
	programs, err := g.build(ctx, s.Name, source, []subject.Version{{Name: "correct", Source: s.Source}})
	if bad, ok := errors.AsType[*CompileError](err); ok {
		return bad.Error(), nil
	}
	if err != nil {
		return "", err
	}
	reports := make([]string, len(targets))
	err = parallel(len(targets), func(i int) error {
		start := time.Now()
		o, err := g.fuzz(ctx, programs[0], targets[i], tryExecutions/len(targets), 0)
		if err != nil {
			return err
		}
		took := time.Since(start).Round(time.Second)
		switch {
		case o.seedsFail:
			reports[i] = fmt.Sprintf("%s: FAILS with a seed\n%s", targets[i], o.log)
		case o.fuzzFail:
			reports[i] = fmt.Sprintf("%s: FAILS\n%s\nfailing input:\n%s", targets[i], o.log, text(o.input))
		case o.cut:
			reports[i] = fmt.Sprintf("%s: no failure, but too slow: stopped after %v", targets[i], g.Limit)
		default:
			reports[i] = fmt.Sprintf("%s: no failure in %d executions (about %v)", targets[i], tryExecutions/len(targets), took)
		}
		return nil
	})
	return strings.Join(reports, "\n\n"), err
}

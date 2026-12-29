package grade

import (
	"context"

	"github.com/hatakasichess/fuzz-harness-bench/internal/harness"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// Needed returns for each bug the smallest of the budgets with which the
// harness finds it, or 0 if none is enough. The budgets must be in ascending
// order. Each one is a new start of the fuzzer.
func (g *Grader) Needed(ctx context.Context, s *subject.Subject, source string, seed uint64, budgets []int) ([]int, error) {
	targets, err := harness.Targets(source)
	if err != nil {
		return nil, err
	}
	versions, err := s.Versions(seed)
	if err != nil {
		return nil, err
	}
	programs, err := g.build(ctx, s.Name, source, versions)
	if err != nil {
		return nil, err
	}
	needed := make([]int, len(s.Bugs))
	return needed, parallel(len(s.Bugs), func(i int) error {
		for _, budget := range budgets {
			j := &judge{Grader: g, targets: targets, versions: versions, programs: programs, seed: seed, budget: budget}
			result, err := j.bug(ctx, i+correctVersions)
			if err != nil {
				return err
			}
			if result.Verdict == Found {
				needed[i] = budget
				return nil
			}
		}
		return nil
	})
}

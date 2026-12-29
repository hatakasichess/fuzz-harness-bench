package grade

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/sandbox"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// unitTestScript runs the unit tests of each folder and writes the output of
// those that fail.
const unitTestScript = `
mkdir /tmp/work /tmp/out && cd /tmp/work && tar xf -
one() { (cd "$1" && go test -vet=off -timeout 60s ./...) >"/tmp/$1.log" 2>&1 || tail -c 2000 "/tmp/$1.log" >"/tmp/out/$1"; }
n=0
for dir in *; do
	one "$dir" &
	n=$((n + 1))
	[ $((n % 4)) = 0 ] && wait
done
wait
echo $n >/tmp/out/count
exec tar cf - -C /tmp/out .
`

// UnitTests runs the ordinary tests of a package on the two correct versions,
// which must pass, and on every bug with every value of $K, which must pass
// too: a bug that the unit tests see is not worth fuzzing for. It returns the
// problems and the number of versions.
func (g *Grader) UnitTests(ctx context.Context, s *subject.Subject) (problems []string, versions int, err error) {
	sources := map[string]string{"correct": s.Source, "equivalent": s.Equivalent}
	for _, b := range s.Bugs {
		values := b.Values
		if len(values) == 0 {
			values = []string{""}
		}
		for i, k := range values {
			source, err := b.Apply(s.Source, k)
			if err != nil {
				return nil, 0, err
			}
			sources[fmt.Sprintf("%s-%d", b.Name, i)] = source
		}
	}
	input := sandbox.Files{}
	for name, source := range sources {
		input[path.Join(name, "go.mod")] = []byte(GoMod)
		input[path.Join(name, s.Name, s.Name+".go")] = []byte(source)
		input[path.Join(name, s.Name, s.Name+"_test.go")] = []byte(s.UnitTests)
	}
	g.slots <- struct{}{}
	defer func() { <-g.slots }()
	out, err := sandbox.Run(ctx, sandbox.Job{
		Image:   sandbox.GoImage,
		Command: []string{"sh", "-c", unitTestScript},
		Options: []string{
			"--cpus", "2", "--memory", "2g", "--volume", sandbox.CacheVolume + ":/cache",
			"--env", "GOCACHE=/cache/build", "--env", "CGO_ENABLED=0",
		},
		Input:   input,
		Timeout: 5 * time.Minute,
		Limit:   1 << 20,
	})
	if err != nil {
		return nil, 0, err
	}
	if n := strings.TrimSpace(string(out["count"])); n != fmt.Sprint(len(sources)) {
		return nil, 0, fmt.Errorf("%s: %q of %d versions were tested", s.Name, n, len(sources))
	}
	delete(out, "count")
	for name, log := range out {
		problems = append(problems, fmt.Sprintf("the unit tests fail on %s: %s", name, log))
	}
	sort.Strings(problems)
	return problems, len(sources), nil
}

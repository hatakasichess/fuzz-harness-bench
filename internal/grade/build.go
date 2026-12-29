package grade

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/sandbox"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

//go:embed build.sh
var buildScript string

// GoMod is the go.mod file around the package and the harness.
const GoMod = "module bench\n\ngo 1.27\n"

// CompileError means that the submission does not compile.
type CompileError struct{ Output string }

func (e *CompileError) Error() string { return "the harness does not compile:\n" + e.Output }

// build compiles the harness once for each version. No submitted code runs
// here, but the container has no network anyway.
//
// Each version is compiled in its own folder. With -trimpath these folders are
// not in the program, so it cannot tell from them which version it has.
func (g *Grader) build(ctx context.Context, pkg, harness string, versions []subject.Version) ([][]byte, error) {
	fuzz, err := g.patchedFuzz(ctx)
	if err != nil {
		return nil, err
	}
	input := sandbox.Files{
		"build.sh":     []byte(buildScript),
		"fuzz.go":      []byte(fuzz),
		"overlay.json": []byte(`{"Replace":{"/usr/local/go/src/testing/fuzz.go":"/tmp/work/fuzz.go"}}`),
	}
	for i, v := range versions {
		dir := fmt.Sprintf("%02d", i)
		input[path.Join(dir, "go.mod")] = []byte(GoMod)
		input[path.Join(dir, pkg, pkg+".go")] = []byte(v.Source)
		input[path.Join(dir, "harness", "fuzz_test.go")] = []byte(harness)
	}
	g.slots <- struct{}{}
	defer func() { <-g.slots }()
	out, err := sandbox.Run(ctx, sandbox.Job{
		Image:   sandbox.GoImage,
		Command: []string{"sh", "-c", "mkdir /tmp/work && cd /tmp/work && tar xf - && exec sh build.sh"},
		Options: []string{
			"--cpus", "2", "--memory", "2g",
			"--volume", sandbox.CacheVolume + ":/cache", "--env", "GOCACHE=/cache/build",
			"--env", "CGO_ENABLED=0", "--env", "GOTOOLCHAIN=local", "--env", "GOFLAGS=-mod=mod",
		},
		Input:   input,
		Timeout: 5 * time.Minute,
		Limit:   1 << 28,
	})
	if err != nil {
		return nil, err
	}
	if text, bad := out["error"]; bad {
		if string(out["version"]) == "00" {
			return nil, &CompileError{strings.TrimSpace(string(text))}
		}
		return nil, fmt.Errorf("version %s does not compile: %s", out["version"], text)
	}
	programs := make([][]byte, len(versions))
	for i := range versions {
		programs[i] = out[fmt.Sprintf("%02d.test", i)]
		if len(programs[i]) == 0 {
			return nil, fmt.Errorf("version %d was not compiled", i)
		}
	}
	return programs, nil
}

// The part of testing/fuzz.go that runs one input in a fuzzing process.
const (
	originalRun = `			if ok := run(&buf, e); !ok {
				return errors.New(buf.String())
			}
`
	patchedRun = `			// Compared before the run, because the run may change the values.
			isSeed := false
			for _, seed := range f.corpus {
				isSeed = isSeed || reflect.DeepEqual(seed.Values, e.Values)
			}
			if ok := run(&buf, e); !ok {
				if isSeed {
					f.mu.Lock()
					f.failed = false
					f.mu.Unlock()
					return nil
				}
				return errors.New(buf.String())
			}
`
)

// patchedFuzz returns testing/fuzz.go with one change: a seed that fails does
// not end the fuzzing. A finding has to come from an input that the fuzzer
// made; seeds are only the material it starts with.
func (g *Grader) patchedFuzz(ctx context.Context) (string, error) {
	g.testingOnce.Do(func() {
		out, err := sandbox.Run(ctx, sandbox.Job{
			Image:   sandbox.GoImage,
			Command: []string{"tar", "cf", "-", "-C", "/usr/local/go/src/testing", "fuzz.go"},
			Timeout: time.Minute,
			Limit:   1 << 20,
		})
		if err != nil {
			g.testingErr = err
			return
		}
		text := string(out["fuzz.go"])
		if strings.Count(text, originalRun) != 1 {
			g.testingErr = errors.New("testing/fuzz.go is not as expected: check the patch for this Go version")
			return
		}
		g.testing = strings.Replace(text, originalRun, patchedRun, 1)
	})
	return g.testing, g.testingErr
}

type patch struct {
	testingOnce sync.Once
	testing     string
	testingErr  error
}

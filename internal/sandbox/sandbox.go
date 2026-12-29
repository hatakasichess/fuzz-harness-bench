// Package sandbox runs one command in a new container without network.
package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Files are file contents by their path. Slashes separate folders.
type Files map[string][]byte

// Job describes a container. The files go in as a tar stream on the standard
// input, and what the command writes to its standard output is a tar stream of
// the results. So nothing of the computer is mounted.
type Job struct {
	Image   string
	Command []string
	Options []string // more options for docker run
	Input   Files
	Timeout time.Duration
	Limit   int64 // of the output in bytes
}

// ErrTimeout means that the container was still running at the time limit.
var ErrTimeout = errors.New("sandbox: time limit")

// Run returns the files that the command wrote. Every error, also ErrTimeout,
// is a problem of the benchmark and not a verdict about a harness: a harness
// runs under a shorter time limit inside the container.
func Run(ctx context.Context, job Job) (Files, error) {
	input, err := pack(job.Input)
	if err != nil {
		return nil, err
	}
	name := "fhb-" + strings.ToLower(rand.Text()[:12])
	args := append([]string{
		"run", "--rm", "--interactive", "--name", name,
		"--network", "none", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", "512", "--log-driver", "none",
	}, job.Options...)
	args = append(args, job.Image)
	args = append(args, job.Command...)

	ctx, cancel := context.WithTimeoutCause(ctx, job.Timeout, ErrTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Cancel = func() error {
		// Stopping the client would leave the container running.
		return exec.Command("docker", "rm", "--force", name).Run()
	}
	cmd.WaitDelay = 20 * time.Second
	cmd.Stdin = bytes.NewReader(input)
	out := &limited{max: job.Limit}
	problems := &limited{max: 1 << 16}
	cmd.Stdout, cmd.Stderr = out, problems
	if err := cmd.Run(); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		return nil, fmt.Errorf("container: %w: %s", err, strings.TrimSpace(problems.kept.String()))
	}
	if out.full {
		return nil, fmt.Errorf("container: more than %d bytes of output", job.Limit)
	}
	return unpack(out.kept.Bytes())
}

// limited keeps the first max bytes and drops the rest, because a program that
// cannot write any more would hang. The buffer is not embedded: its ReadFrom
// would be used instead of Write, without the limit.
type limited struct {
	kept bytes.Buffer
	max  int64
	full bool
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - int64(l.kept.Len()); int64(len(p)) > room {
		l.full = true
		l.kept.Write(p[:room])
	} else {
		l.kept.Write(p)
	}
	return len(p), nil
}

func pack(files Files) ([]byte, error) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for name, data := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}); err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func unpack(data []byte) (Files, error) {
	files := Files{}
	r := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := r.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("container: output: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		content, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("container: output: %w", err)
		}
		files[strings.TrimPrefix(h.Name, "./")] = content
	}
}

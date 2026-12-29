package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/agent"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

type job struct {
	model  string
	pkg    string
	number int
}

// modelsCommand asks models for harnesses. It does not grade them.
func modelsCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	set.register(flags)
	models := flags.String("models", "claude-haiku-5-5,claude-sonnet-5-6,claude-opus-5-6", "the models")
	attempts := flags.Int("attempts", 1, "attempts for each model and package, with those that are stored")
	each := flags.Float64("each", 2, "limit of one attempt in USD, at API prices")
	total := flags.Float64("total", 0, "limit of all stored and new attempts in USD (required)")
	atOnce := flags.Int("at-once", 2, "attempts at the same time")
	dry := flags.Bool("dry-run", false, "only print what would be done")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: fhb models -total <usd> [flags] [package ...]\n\nThis uses the Claude Code account of this computer.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	root, err := subject.Root()
	if err != nil {
		return err
	}
	names := flags.Args()
	if len(names) == 0 {
		if names, err = subject.Names(root); err != nil {
			return err
		}
	}
	store := agent.Store{Dir: filepath.Join(root, "results")}
	stored, err := store.Attempts()
	if err != nil {
		return err
	}
	jobs := plan(strings.Split(*models, ","), names, *attempts, stored)
	spent := 0.0
	for _, a := range stored {
		spent += a.CostUSD
	}
	fmt.Printf("%d attempts to do, $%.2f of $%.2f spent\n", len(jobs), spent, *total)
	if *dry {
		return nil
	}

	var mu sync.Mutex
	var failure error
	running := 0
	// next returns the next job. It stops when a problem came up, or when one
	// more attempt could pass the limit.
	next := func() (job, bool) {
		mu.Lock()
		defer mu.Unlock()
		if failure != nil || len(jobs) == 0 || spent+float64(running+1)**each > *total {
			return job{}, false
		}
		j := jobs[0]
		jobs = jobs[1:]
		running++
		return j, true
	}
	finish := func(j job, a agent.Attempt, err error) {
		mu.Lock()
		defer mu.Unlock()
		running--
		if err == nil {
			a.Number = j.number
			spent += a.CostUSD
			err = store.Add(a)
		}
		if err != nil {
			failure = errors.Join(failure, fmt.Errorf("%s, %s: %w", j.model, j.pkg, err))
			return
		}
		fmt.Printf("%s %s #%d: %.1f min, %d turns, $%.2f %s; total $%.2f\n",
			a.Model, a.Package, a.Number, a.Minutes, a.Turns, a.CostUSD, a.Stopped, spent)
	}
	var wg sync.WaitGroup
	for range *atOnce {
		wg.Go(func() {
			for {
				j, ok := next()
				if !ok {
					return
				}
				s, err := subject.Load(root, j.pkg)
				var a agent.Attempt
				if err == nil {
					a, err = agent.Ask(ctx, set.grader(), s, j.model,
						agent.Options{Root: root, MaxUSD: *each, MaxTime: 40 * time.Minute})
				}
				finish(j, a, err)
			}
		})
	}
	wg.Wait()
	if failure == nil && len(jobs) > 0 {
		fmt.Printf("stopped at the spending limit, %d attempts are left\n", len(jobs))
	}
	return failure
}

// plan returns the attempts that are not stored yet: first all first attempts,
// then all second ones.
func plan(models, packages []string, attempts int, stored []agent.Attempt) []job {
	var jobs []job
	for n := 1; n <= attempts; n++ {
		for _, p := range packages {
			for _, m := range models {
				if !slices.ContainsFunc(stored, func(a agent.Attempt) bool {
					return a.Model == m && a.Package == p && a.Number == n
				}) {
					jobs = append(jobs, job{m, p, n})
				}
			}
		}
	}
	return jobs
}

// toolCommand is started by Claude Code, not by people.
func toolCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tool", flag.ContinueOnError)
	root := flags.String("root", "", "folder of the repository")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return errors.New("usage: fhb tool -root <folder> <package> <working copy>")
	}
	s, err := subject.Load(*root, flags.Arg(0))
	if err != nil {
		return err
	}
	set := settings{containers: 2}
	return agent.ServeTool(ctx, os.Stdin, os.Stdout, set.grader(), s, flags.Arg(1))
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/hatakasichess/fuzz-harness-bench/internal/agent"
	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// budgets are the numbers of executions that are tried one after another.
var budgets = []int{100, 300, 1_000, 3_000, 10_000, 30_000, 100_000}

func budgetCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("budget", flag.ContinueOnError)
	set.register(flags)
	stored := flags.Bool("stored", false, "measure the harnesses of the models that were not measured yet, and store the result")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: fhb budget [flags] [package ...]")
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
	g := set.grader()
	if *stored {
		return storedBudgets(ctx, g, set.seeds(), root, names)
	}
	fmt.Printf("| Package | Bug | Kind |%s Not found |\n|---|---|---|%s---|\n", heads(), strings.Repeat("---|", len(budgets)))
	for _, name := range names {
		s, err := subject.Load(root, name)
		if err != nil {
			return err
		}
		source, err := reference(root, name)
		if err != nil {
			return err
		}
		needed, err := neededAll(ctx, g, s, source, set.seeds())
		if err != nil {
			return err
		}
		for b, bug := range s.Bugs {
			counts := make([]int, len(budgets)+1)
			for _, run := range needed {
				at := slices.Index(budgets, run[b])
				if at < 0 {
					at = len(budgets)
				}
				counts[at]++
			}
			fmt.Printf("| %s | %s | %s |", name, bug.Name, bug.Kind)
			for _, n := range counts {
				if n == 0 {
					fmt.Print(" |")
				} else {
					fmt.Printf(" %d |", n)
				}
			}
			fmt.Println()
		}
	}
	return nil
}

func heads() string {
	var b strings.Builder
	for _, n := range budgets {
		fmt.Fprintf(&b, " %d |", n)
	}
	return b.String()
}

func neededAll(ctx context.Context, g *grade.Grader, s *subject.Subject, source string, seeds []uint64) ([][]int, error) {
	needed := make([][]int, len(seeds))
	errs := make([]error, len(seeds))
	var wg sync.WaitGroup
	for i, seed := range seeds {
		wg.Go(func() { needed[i], errs[i] = g.Needed(ctx, s, source, seed, budgets) })
	}
	wg.Wait()
	return needed, errors.Join(errs...)
}

// storedBudgets measures the stored attempts for the given packages.
func storedBudgets(ctx context.Context, g *grade.Grader, seeds []uint64, root string, names []string) error {
	store := agent.Store{Dir: filepath.Join(root, "results")}
	attempts, err := store.Attempts()
	if err != nil {
		return err
	}
	for _, a := range attempts {
		if !slices.Contains(names, a.Package) {
			continue
		}
		if _, ok, err := store.Budget(a); ok || err != nil {
			if err != nil {
				return err
			}
			continue
		}
		s, err := subject.Load(root, a.Package)
		if err != nil {
			return err
		}
		source, err := store.Harness(a)
		if err != nil {
			return err
		}
		b := agent.Budget{Budgets: budgets}
		for _, bug := range s.Bugs {
			b.Bugs = append(b.Bugs, bug.Name)
		}
		if b.Needed, err = neededAll(ctx, g, s, source, seeds); err != nil {
			return fmt.Errorf("%s %s #%d: %w", a.Model, a.Package, a.Number, err)
		}
		if err := store.SetBudget(a, b); err != nil {
			return err
		}
		fmt.Printf("%s %s #%d: %d\n", a.Model, a.Package, a.Number, b.Needed)
	}
	return nil
}

func reference(root, name string) (string, error) {
	all, err := subject.Submissions(root, name)
	if err != nil {
		return "", err
	}
	for _, s := range all {
		if s.Name == "reference" {
			return s.Source, nil
		}
	}
	return "", fmt.Errorf("%s has no reference harness", name)
}

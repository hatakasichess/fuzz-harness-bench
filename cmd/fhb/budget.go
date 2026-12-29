package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// budgets are the numbers of executions that are tried one after another.
var budgets = []int{300, 1_000, 3_000, 10_000, 30_000, 100_000, 300_000}

func budgetCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("budget", flag.ContinueOnError)
	set.register(flags)
	file := flags.String("file", "", "a harness for the one package that is given (default: the reference harness)")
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
	fmt.Printf("| Package | Bug | Kind |%s Not found |\n|---|---|---|%s---|\n", heads(), strings.Repeat("---|", len(budgets)))
	g := set.grader()
	for _, name := range names {
		s, err := subject.Load(root, name)
		if err != nil {
			return err
		}
		source, err := harnessFor(root, name, *file)
		if err != nil {
			return err
		}
		needed := make([][]int, set.runs)
		errs := make([]error, set.runs)
		var wg sync.WaitGroup
		for i, seed := range set.seeds() {
			wg.Go(func() { needed[i], errs[i] = g.Needed(ctx, s, source, seed, budgets) })
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				return err
			}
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

func harnessFor(root, name, file string) (string, error) {
	if file != "" {
		data, err := os.ReadFile(file)
		return string(data), err
	}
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

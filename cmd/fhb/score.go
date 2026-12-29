package main

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/hatakasichess/fuzz-harness-bench/internal/agent"
	"github.com/hatakasichess/fuzz-harness-bench/internal/report"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// scoreCommand grades the stored attempts that have no grade yet.
func scoreCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("score", flag.ContinueOnError)
	set.register(flags)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: fhb score [flags] [package ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	root, err := subject.Root()
	if err != nil {
		return err
	}
	store := agent.Store{Dir: filepath.Join(root, "results")}
	attempts, err := store.Attempts()
	if err != nil {
		return err
	}
	g := set.grader()
	for _, a := range attempts {
		if flags.NArg() > 0 && !slices.Contains(flags.Args(), a.Package) {
			continue
		}
		if _, ok, err := store.Grade(a); ok || err != nil {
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
		result, err := g.Grade(ctx, s, source, set.seeds())
		if err != nil {
			return err
		}
		if err := store.SetGrade(a, result); err != nil {
			return err
		}
		fmt.Printf("%s %s #%d: %.0f %s\n", a.Model, a.Package, a.Number, result.Score, firstLine(result.Rejected))
	}
	return nil
}

// tablesCommand prints the tables of the README from the stored grades.
func tablesCommand(context.Context, []string) error {
	root, err := subject.Root()
	if err != nil {
		return err
	}
	entries, missing, err := report.Load(agent.Store{Dir: filepath.Join(root, "results")})
	if err != nil {
		return err
	}
	fmt.Println(report.Models(entries))
	fmt.Println(report.Packages(entries))
	fmt.Println(report.Budgets(entries))
	fmt.Println(report.Bugs(entries))
	fmt.Println(report.Stable(entries))
	if missing > 0 {
		fmt.Printf("\n%d attempts have no grade yet: run fhb score\n", missing)
	}
	return nil
}

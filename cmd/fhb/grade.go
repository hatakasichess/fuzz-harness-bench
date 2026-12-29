package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

// settings are the flags that all grading commands have.
type settings struct {
	runs       int
	seed       uint64
	executions int
	containers int
}

func (s *settings) register(f *flag.FlagSet) {
	f.IntVar(&s.runs, "runs", 3, "number of rounds, each with other bugs and padding")
	f.Uint64Var(&s.seed, "seed", 1, "seed of the first round; the others count on from it")
	f.IntVar(&s.executions, "execs", grade.DefaultExecutions, "executions of the harness for each version")
	f.IntVar(&s.containers, "containers", 4, "containers at the same time, each with one processor")
}

func (s *settings) grader() *grade.Grader {
	g := grade.New(s.containers)
	g.Executions = s.executions
	return g
}

func (s *settings) seeds() []uint64 {
	seeds := make([]uint64, s.runs)
	for i := range seeds {
		seeds[i] = s.seed + uint64(i)
	}
	return seeds
}

func gradeCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("grade", flag.ContinueOnError)
	set.register(flags)
	asJSON := flags.Bool("json", false, "print everything as JSON")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: fhb grade [flags] <package> <fuzz_test.go>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		flags.Usage()
		return flag.ErrHelp
	}
	root, err := subject.Root()
	if err != nil {
		return err
	}
	s, err := subject.Load(root, flags.Arg(0))
	if err != nil {
		return err
	}
	source, err := os.ReadFile(flags.Arg(1))
	if err != nil {
		return err
	}
	result, err := set.grader().Grade(ctx, s, string(source), set.seeds())
	if err != nil {
		return err
	}
	if *asJSON {
		out := json.NewEncoder(os.Stdout)
		out.SetEscapeHTML(false)
		out.SetIndent("", "  ")
		return out.Encode(result)
	}
	printGrade(result)
	return nil
}

func printGrade(g grade.Grade) {
	fmt.Printf("%s: %.0f of 100\n", g.Subject, g.Score)
	if g.Rejected != "" {
		fmt.Println("  rejected:", g.Rejected)
	}
	for _, r := range g.Runs {
		fmt.Printf("  seed %d: %.0f\n", r.Seed, r.Score)
		for _, a := range r.FalseAlarms {
			fmt.Printf("    false alarm on the %s version, %s: %s\n", a.Version, a.Target, oneLine(a.Message))
		}
		for _, b := range r.Bugs {
			fmt.Printf("    %-22s %-15s", b.Bug, b.Verdict)
			if b.Target != "" {
				fmt.Printf(" %s: %s", b.Target, oneLine(b.Message))
			}
			fmt.Println()
		}
	}
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " | ")
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

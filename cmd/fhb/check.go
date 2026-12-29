package main

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hatakasichess/fuzz-harness-bench/internal/grade"
	"github.com/hatakasichess/fuzz-harness-bench/internal/subject"
)

func checkCommand(ctx context.Context, args []string) error {
	var set settings
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	set.register(flags)
	only := flags.String("only", "", "check only harnesses whose name contains this text")
	details := flags.Bool("v", false, "print the result for each bug")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: fhb check [flags] [package ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	root, err := subject.Root()
	if err != nil {
		return err
	}
	names, err := subject.Names(root)
	if err != nil {
		return err
	}
	if flags.NArg() > 0 {
		names = flags.Args()
	}

	c := &checker{grader: set.grader(), seeds: set.seeds(), details: *details, start: time.Now()}
	var wg sync.WaitGroup
	fmt.Println("| Package | Harness | Score | Expected | |")
	fmt.Println("|---|---|---|---|---|")
	for _, name := range names {
		s, err := subject.Load(root, name)
		if err != nil {
			return err
		}
		submissions, err := subject.Submissions(root, name)
		if err != nil {
			return err
		}
		if *only == "" {
			wg.Go(func() { c.unitTests(ctx, s) })
		}
		for _, sub := range submissions {
			if strings.Contains(sub.Name, *only) {
				wg.Go(func() { c.submission(ctx, s, sub) })
			}
		}
	}
	wg.Wait()
	return c.finish()
}

type checker struct {
	grader  *grade.Grader
	seeds   []uint64
	details bool
	start   time.Time

	mu     sync.Mutex
	wrong  int
	notes  []string
	failed []error
}

func (c *checker) unitTests(ctx context.Context, s *subject.Subject) {
	problems, versions, err := c.grader.UnitTests(ctx, s)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.failed = append(c.failed, err)
		return
	}
	verdict := "ok"
	if len(problems) > 0 {
		verdict = "**WRONG**"
		c.wrong++
		for _, p := range problems {
			c.notes = append(c.notes, s.Name+": "+p)
		}
	}
	fmt.Printf("| %s | (unit tests on %d versions) | %d fail | 0 fail | %s |\n", s.Name, versions, len(problems), verdict)
}

func (c *checker) submission(ctx context.Context, s *subject.Subject, sub subject.Submission) {
	result, err := c.grader.Grade(ctx, s, sub.Source, c.seeds)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.failed = append(c.failed, fmt.Errorf("%s/%s: %w", s.Name, sub.Name, err))
		return
	}
	verdict := "ok"
	if !sub.Accepts(result.Score) {
		verdict = "**WRONG**"
		c.wrong++
	}
	if result.Rejected != "" {
		verdict += ", rejected: " + firstLine(result.Rejected)
	}
	fmt.Printf("| %s | %s | %.0f | %s | %s |\n", s.Name, sub.Name, result.Score, sub.Expectation(), verdict)
	c.notes = append(c.notes, c.describe(s.Name+"/"+sub.Name, sub, result)...)
}

// describe returns lines about a harness: all of them, or only what explains a
// wrong score.
func (c *checker) describe(name string, sub subject.Submission, g grade.Grade) []string {
	if !c.details && sub.Accepts(g.Score) {
		return nil
	}
	var lines []string
	for _, r := range g.Runs {
		for _, a := range r.FalseAlarms {
			lines = append(lines, fmt.Sprintf("%s, seed %d: false alarm on %s in %s: %s", name, r.Seed, a.Version, a.Target, oneLine(a.Message)))
		}
		for _, b := range r.Bugs {
			lines = append(lines, fmt.Sprintf("%s, seed %d: %s %s: %s %s", name, r.Seed, b.Bug, b.K, b.Verdict, oneLine(b.Message)))
		}
		if r.Cut > 0 {
			lines = append(lines, fmt.Sprintf("%s, seed %d: the time limit ended the fuzzing %d times", name, r.Seed, r.Cut))
		}
	}
	return lines
}

func (c *checker) finish() error {
	slices.Sort(c.notes)
	if len(c.notes) > 0 {
		fmt.Println("\n" + strings.Join(c.notes, "\n"))
	}
	fmt.Printf("\n%s, %d wrong\n", time.Since(c.start).Round(time.Second), c.wrong)
	if len(c.failed) > 0 {
		return fmt.Errorf("%d checks could not be done, the first one: %w", len(c.failed), c.failed[0])
	}
	if c.wrong > 0 {
		return errExpected
	}
	return nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

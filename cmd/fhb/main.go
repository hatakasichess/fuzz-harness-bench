// Command fhb grades fuzz harnesses.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

const usage = `usage: fhb <command> [flags]

  grade   grades one harness
  check   checks the benchmark itself: every harness in hidden/ must get its
          expected score, and the unit tests must miss every bug
  budget  measures how many executions a harness needs for each bug
  models  asks models for harnesses through Claude Code
  score   grades the stored harnesses of the models
  tables  prints the results of the models

"fhb <command> -h" lists the flags.
`

// errExpected means that everything worked, but the result is not good.
var errExpected = errors.New("not as expected")

func main() {
	commands := map[string]func(context.Context, []string) error{
		"grade":  gradeCommand,
		"check":  checkCommand,
		"budget": budgetCommand,
		"models": modelsCommand,
		"tool":   toolCommand,
		"score":  scoreCommand,
		"tables": tablesCommand,
	}
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := commands[os.Args[1]](ctx, os.Args[2:])
	stop()
	switch {
	case err == nil || errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errExpected):
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "fhb:", err)
		os.Exit(2)
	}
}

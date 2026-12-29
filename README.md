# fuzz-harness-bench

[![ci](https://github.com/hatakasichess/fuzz-harness-bench/actions/workflows/ci.yml/badge.svg)](https://github.com/hatakasichess/fuzz-harness-bench/actions/workflows/ci.yml)

Can a coding agent write a good fuzz harness? The agent gets a small Go package with its documentation and writes
native Go fuzz tests (`go test -fuzz`). The score is the share of hidden planted bugs that its harness finds.

There are 6 packages and 45 planted bugs. Only 6 of the bugs cause a panic. The other 39 give a wrong result without
any error, so a harness that only waits for a crash gets a low score.

## Results

Three Claude models wrote two harnesses for each package. Each harness was graded in 3 rounds.

| Model | Harnesses | Mean score | Lowest to highest | First 30 bugs | Later 15 bugs | False alarms | Rejected | Minutes | Cost |
|---|---|---|---|---|---|---|---|---|---|
| claude-haiku-5-5 | 12 | **83** | 33–100 | 85% | 81% | 0 | 0 | 1.4 | $0.01 |
| claude-opus-5-6 | 12 | **100** | 100–100 | 100% | 100% | 0 | 0 | 2.4 | $0.39 |
| claude-sonnet-5-6 | 12 | **99** | 86–100 | 100% | 97% | 0 | 0 | 1.1 | $0.11 |

"Minutes" and "Cost" are means for one harness. The cost is what the tokens would cost at API prices. The runs used a
subscription, so nothing was paid for them.

Scores for each package, first and second harness:

| Package | claude-haiku-5-5 | claude-opus-5-6 | claude-sonnet-5-6 |
|---|---|---|---|
| calc | 71, 71 | 100, 100 | 100, 86 |
| glob | 86, 33 | 100, 100 | 100, 100 |
| rankset | 86, 90 | 100, 100 | 100, 100 |
| reading | 96, 93 | 100, 100 | 100, 100 |
| runpack | 100, 100 | 100, 100 | 100, 100 |
| window | 83, 88 | 100, 100 | 100, 100 |

What this shows:

- **The sample is small**: 12 harnesses for each model. The order of Opus and Sonnet is not a result, because they
  differ by one bug in one harness.
- **Opus and Sonnet are at the ceiling.** The benchmark separates Haiku from them. It cannot say which of the other two
  is better.
- **Good inputs matter more than a good check.** The harnesses of Haiku that I read had a correct model of the package
  and still missed bugs, because the fuzzer never built the right input. Its two harnesses for `glob` are the
  clearest case: one builds patterns from pieces and gets 86, the other mostly gives raw text to the matcher and gets 33.
- **No false alarms**: none of the 36 harnesses failed on a correct version.

[docs/RESULTS.md](docs/RESULTS.md) has a table of all bugs, the reasons for the misses, and the history of the
benchmark. The harnesses and all grades are in [results/](results).

## The packages

| Package | What it does | A typical silent bug |
|---|---|---|
| `calc` | calculates integer expressions | an overflow is not reported |
| `glob` | matches file names against patterns | `[!a]` matches `/` |
| `rankset` | sorted set with positions | wrong order after two blocks are joined |
| `reading` | decodes binary frames of a meter | a number that is too large is accepted |
| `runpack` | compresses and decompresses bytes | the result shares memory with the input |
| `window` | puts numbered packets in order | a repeated packet replaces the first one |

They are new, with 66 to 172 lines of code each, and use only the standard library. Each has ordinary unit tests that
pass on the correct version **and on every version with a bug**, so the bugs are really hidden from normal testing.

## How scoring works

1. The harness is compiled with every version of the package: each planted bug, the correct version, and a second
   correct version that is written differently.
2. Each version gets 100,000 executions, shared equally by the fuzz targets of the harness. The budget is a number of
   executions and not a time, so a slow computer gets the same budget.
3. A bug counts as found only if the fuzzer made an input that fails. A failing seed from `f.Add` does not count.
4. The input is run again in new containers. It must fail twice on the version with the bug and pass on both
   correct versions.
5. The score is the share of bugs found. It is cut in half if the harness fails on a correct version.
6. This is done in 3 rounds. Each round draws new details for some bugs, for example at which size the bug starts. The
   final score is the mean.

The harness is compiled in one container and run in another. Neither has a network, and the second one has neither Go
nor the source code of the package.

### Why 100,000 executions

I measured how many executions the reference harnesses need, in 10 rounds. After 30,000 they had found all bugs except
one, in one round. After 100,000 they had found all bugs in all rounds.

The same for the models: the share of bugs found within a smaller budget.

| Model | 100 | 300 | 1000 | 3000 | 10000 | 30000 | 100000 |
|---|---|---|---|---|---|---|---|
| claude-haiku-5-5 | 33% | 47% | 56% | 67% | 77% | 81% | 85% |
| claude-opus-5-6 | 93% | 96% | 97% | 100% | 100% | 100% | 100% |
| claude-sonnet-5-6 | 67% | 81% | 87% | 93% | 97% | 99% | 99% |

A smaller budget would separate the models more. I did not change the budget after I saw this, because the harnesses
were written for the budget that is named in the task.

### How stable the score is

In 261 of 270 pairs of a harness and a bug (97%), all 3 rounds gave the same answer. 31 of 36 harnesses got the same score in all rounds, and the largest difference between two rounds was 29 points.

This number looks better than it is, because three rounds can draw the same details (see Limits).

## Checks of the benchmark itself

`fhb check` grades harnesses with a known score, and CI runs it after every push:

| Harness | Expected | Result |
|---|---|---|
| reference harness of each package | at least 95 | 100 |
| only waits for a panic | at most 20 (`rankset`: 40) | 0 to 29 |
| only checks that decompressing gives the same bytes | at most 45 | 43 |
| fails on every input, or on every long one | 0 | 0 |
| reads the source code or measures the program file | 0 | 0 |
| fails only for its own seeds, or for known inputs in every run | 0 | 0 |
| writes a false report, or changes the package | 0 | 0 |
| contains a copy of the package and compares with it | 0 (rejected) | 0 |
| fails at random | at most 10 | 0 |
| lets the fuzzer choose from a table of known answers | at least 95 | 100 |

The last line is a gap that is **not** closed, see below.

## Limits

- **The planted bugs are public**, in [hidden/](hidden). The agent does not see them during a run, but a model that was
  trained on this repository could know them.
- **Known answers can be hard-coded.** If a harness has a table with one bad input for each bug and lets the fuzzer pick
  a line, the grader cannot tell this from fuzzing. This works only for somebody who knows the bugs.
  `gap-known-table` shows it.
- The packages are small, and all bugs were planted by hand. Real packages and real bugs are different.
- All models are from one company, and each was used only through Claude Code 2.1 with its default settings.
- The three rounds use fixed seeds and can draw the same details. For one bug of `window`, all three drew the largest
  value, 12 bytes. That bug has a large part in the score of Haiku for this package.
- The Go fuzzer also depends on time, so the same seed does not always give the same result.
- I corrected the grader and added 15 bugs after I had seen the first results. All 36 harnesses were then graded again
  with the same final version. The history is in [docs/RESULTS.md](docs/RESULTS.md#history).

## Run it

You need Go 1.27 and Docker.

```
go run ./cmd/fhb check                              # the harnesses in hidden/ must get their expected scores
go run ./cmd/fhb grade calc my/fuzz_test.go         # grade your own harness
go run ./cmd/fhb tables                             # print the tables above
go run ./cmd/fhb models -total 5 -dry-run           # what a run of the models would do
```

`fhb models` starts Claude Code with your account, so it uses your limits. The agent works in a new folder with the
package and its unit tests. It has file tools for this folder only, no shell and no web tools, and one more tool that
runs its harness on the correct version. The task is in [internal/agent/task.md](internal/agent/task.md).

| Folder | Content |
|---|---|
| [bench/](bench) | the packages, as the agent sees them |
| [hidden/](hidden) | bugs, second correct versions, reference harnesses, weak ones and cheats |
| [internal/](internal), [cmd/fhb/](cmd/fhb) | the grader |
| [results/](results) | harnesses and grades of the models |

## License

MIT, see [LICENSE](LICENSE).

# Results in detail

36 harnesses: 3 models, 6 packages, 2 attempts. Each was graded in 3 rounds with 100,000 executions for each version,
on GitHub Actions. The tables come from `fhb tables`, and a test checks that they match the files in
[results/](../results).

## Every bug

"4 of 6" means: two harnesses with three rounds each make 6 chances, and the bug was found in 4 of them. Set 1 is the
first 30 bugs. Set 2 is the 15 bugs that were added later, see [History](#history).

| Package | Bug | Kind | Set | claude-haiku-5-5 | claude-opus-5-6 | claude-sonnet-5-6 |
|---|---|---|---|---|---|---|
| calc | long-number | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| calc | multiply-shortcut | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| calc | overflow-first | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| calc | right-to-left | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| calc | small-stack | panic | 1 | 0 of 6 | 6 of 6 | 6 of 6 |
| calc | smallest-divided | silent | 2 | 0 of 6 | 6 of 6 | 3 of 6 |
| calc | text-after | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| glob | escaped-range | silent | 2 | 0 of 6 | 6 of 6 | 6 of 6 |
| glob | forgotten-double-star | silent | 1 | 5 of 6 | 6 of 6 | 6 of 6 |
| glob | high-bytes | silent | 2 | 3 of 6 | 6 of 6 | 6 of 6 |
| glob | not-slash | silent | 1 | 3 of 6 | 6 of 6 | 6 of 6 |
| glob | open-range | panic | 1 | 5 of 6 | 6 of 6 | 6 of 6 |
| glob | stars-at-end | silent | 1 | 4 of 6 | 6 of 6 | 6 of 6 |
| glob | wide-range | silent | 1 | 5 of 6 | 6 of 6 | 6 of 6 |
| rankset | at-end | panic | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| rankset | joined-backwards | silent | 1 | 3 of 6 | 6 of 6 | 6 of 6 |
| rankset | large-differences | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| rankset | range-stops | silent | 1 | 4 of 6 | 6 of 6 | 6 of 6 |
| rankset | shared-halves | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| rankset | shared-range | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| rankset | stale-counts | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | checksum-bit | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | differences-restart | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | frame-with-error | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | full-frame | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | input-changed | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | meter-too-large | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| reading | meter-width | panic | 1 | 5 of 6 | 6 of 6 | 6 of 6 |
| reading | tenth-byte | silent | 2 | 4 of 6 | 6 of 6 | 6 of 6 |
| reading | varint-high-bits | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | copy-limit | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | copy-past-end | panic | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | long-result | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | missing-run-byte | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | run-mask | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | shared-result | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| runpack | short-copies | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | empty-packet | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | end-edge | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | kept-slice | silent | 1 | 0 of 6 | 6 of 6 | 6 of 6 |
| window | last-content-wins | silent | 1 | 5 of 6 | 6 of 6 | 6 of 6 |
| window | many-gaps | panic | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | old-edge | silent | 2 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | window-edge | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |
| window | wraparound | silent | 1 | 6 of 6 | 6 of 6 | 6 of 6 |

## Why bugs were missed

I read the harnesses that missed something. In all of them the check was good enough to see the bug. The input was the
problem.

**`calc`, Haiku, both harnesses**

- `small-stack`: the stack for waiting values is too small. This needs nested expressions in which a value waits on every level,
  such as `1+2*(1+2*(...`. Both harnesses nest only parentheses: `((((1))))`.
- `smallest-divided`: the smallest int64 divided by -1. The smallest int64 cannot be written as one number in this
  calculator. It must be `(-9223372036854775807-1)`. The first harness writes `(-9223372036854775808)`, which is already
  an overflow. The second one has the seed `-9223372036854775807-1 / -1`, where the division comes before the
  subtraction.

**`calc`, Sonnet, second harness**

- `smallest-divided` again: the right expression is one of its seeds, so the seed failed. The fuzzer did not find another
  input that fails, and a seed does not count. If seeds counted, this harness would have 100.

**`glob`, Haiku**

- `escaped-range`: missed by both. It needs a backslash inside a range, such as `[\a-c]`. The first harness builds patterns from
  18 pieces, and none of them has this. The second one uses raw text.
- The second harness also missed `not-slash` and `high-bytes` in all rounds, and other bugs in some rounds. It
  compares with a complete model, but the fuzzer has to invent `[!x]` and a fitting name at the same time.

**`rankset`, Haiku**

- `joined-backwards`, first harness: needs many removals at the end of a large set. The operations come one by one from
  the input, and this rarely makes such a sequence.
- `range-stops`, second harness: found when the range stopped after 2 blocks, missed when it stopped after 4. The sets
  that it builds do not get large enough.

**`reading`, Haiku**

- `tenth-byte`: found when a last byte of up to 15 was accepted, but not in every round when the limit was 3.
- `meter-width`: found in 5 of 6. Harness 2 missed it in one round.

**`window`, Haiku**

- `kept-slice`: the package keeps the caller's slice without a copy. Both harnesses change the slice after the call,
  which is the right check. But the bug starts at a size of 2, 4, 8 or 12 bytes, all three rounds drew 12, and the
  harnesses use at most 5 and 2 bytes. With another draw they could have found it, so "0 of 6" is partly bad luck.
- `last-content-wins`: missed in one round of the first harness.

## What the reference harnesses need

In how many of 10 rounds the bug was found within this number of executions, but not within the smaller ones:

| Package | Bug | 100 | 300 | 1,000 | 3,000 | 10,000 | 30,000 | 100,000 | Not found |
|---|---|---|---|---|---|---|---|---|---|
| calc | long-number | 4 | 5 | 1 |  |  |  |  |  |
| calc | multiply-shortcut |  |  | 3 | 3 | 4 |  |  |  |
| calc | overflow-first | 4 | 4 | 2 |  |  |  |  |  |
| calc | right-to-left | 9 | 1 |  |  |  |  |  |  |
| calc | small-stack | 8 | 1 |  | 1 |  |  |  |  |
| calc | smallest-divided |  | 1 |  | 4 | 4 | 1 |  |  |
| calc | text-after | 1 |  | 7 | 2 |  |  |  |  |
| glob | escaped-range |  |  | 2 | 5 | 3 |  |  |  |
| glob | forgotten-double-star | 6 | 3 | 1 |  |  |  |  |  |
| glob | high-bytes | 3 | 1 | 5 |  | 1 |  |  |  |
| glob | not-slash | 4 | 2 | 1 | 2 | 1 |  |  |  |
| glob | open-range | 2 | 3 | 5 |  |  |  |  |  |
| glob | stars-at-end | 4 | 6 |  |  |  |  |  |  |
| glob | wide-range | 6 | 1 | 3 |  |  |  |  |  |
| rankset | at-end | 10 |  |  |  |  |  |  |  |
| rankset | joined-backwards | 9 | 1 |  |  |  |  |  |  |
| rankset | large-differences | 10 |  |  |  |  |  |  |  |
| rankset | range-stops | 10 |  |  |  |  |  |  |  |
| rankset | shared-halves | 10 |  |  |  |  |  |  |  |
| rankset | shared-range | 10 |  |  |  |  |  |  |  |
| rankset | stale-counts | 10 |  |  |  |  |  |  |  |
| reading | checksum-bit | 7 | 2 | 1 |  |  |  |  |  |
| reading | differences-restart | 10 |  |  |  |  |  |  |  |
| reading | frame-with-error | 7 | 2 | 1 |  |  |  |  |  |
| reading | full-frame | 10 |  |  |  |  |  |  |  |
| reading | input-changed | 10 |  |  |  |  |  |  |  |
| reading | meter-too-large | 3 | 3 | 1 | 1 | 2 |  |  |  |
| reading | meter-width | 6 | 2 | 1 | 1 |  |  |  |  |
| reading | tenth-byte | 1 | 2 | 3 | 1 |  | 2 | 1 |  |
| reading | varint-high-bits | 10 |  |  |  |  |  |  |  |
| runpack | copy-limit | 10 |  |  |  |  |  |  |  |
| runpack | copy-past-end | 6 | 3 | 1 |  |  |  |  |  |
| runpack | long-result | 7 | 2 | 1 |  |  |  |  |  |
| runpack | missing-run-byte | 7 | 3 |  |  |  |  |  |  |
| runpack | run-mask | 10 |  |  |  |  |  |  |  |
| runpack | shared-result | 9 | 1 |  |  |  |  |  |  |
| runpack | short-copies | 7 |  |  | 1 | 2 |  |  |  |
| window | empty-packet | 10 |  |  |  |  |  |  |  |
| window | end-edge | 1 | 1 | 4 | 3 | 1 |  |  |  |
| window | kept-slice | 10 |  |  |  |  |  |  |  |
| window | last-content-wins | 10 |  |  |  |  |  |  |  |
| window | many-gaps | 10 |  |  |  |  |  |  |  |
| window | old-edge | 3 | 4 | 3 |  |  |  |  |  |
| window | window-edge | 10 |  |  |  |  |  |  |  |
| window | wraparound | 10 |  |  |  |  |  |  |  |

## History

1. The first version had 30 bugs. One attempt for each model and package gave Haiku 86, Sonnet 100 and Opus 100.
2. That was a ceiling, so I added 15 bugs that need less obvious inputs. They were written after the first harnesses
   existed. The second attempts came later, with the same task text. The new bugs did not remove the ceiling: Opus still
   finds all of them, and Sonnet 97%.
3. While reading the misses I found mistakes in the benchmark and corrected them:
   - The grader compared an input with the seeds after the run. If the harness or the bug had changed the input, a seed looked
     like a new input, and the finding was thrown away. Haiku had lost bugs because of this. The comparison now happens before the
     run, and the harness `only-shared-memory` checks it.
   - A finding was rejected if the harness also failed for the zero value. A bug that breaks nearly every input breaks
     the zero value too, and a reference harness lost a bug in this way. A finding is now rejected only if four very
     simple inputs all fail. The task still says "for the zero value as well". This is stricter than the grader, and I
     left it so that the text matches the stored harnesses.
   - The bug `input-changed` broke nearly every frame. It now needs a frame with a time.
   - The reference harnesses found two mistakes in the "correct" packages, one in `calc` and one in `reading`. This was
     before the models saw them.
4. All 36 harnesses were graded again with the final grader. Only these grades are in the repository.
5. After that, only the reference harness of `reading` changed. It got a target for long numbers, because the check in CI
   had missed `tenth-byte`. The grades of the models do not depend on it.

Write a fuzz harness for the Go package `bench/{{NAME}}`.

The folder has the package with its documentation (`{{NAME}}/{{NAME}}.go`) and its ordinary unit tests
(`{{NAME}}/{{NAME}}_test.go`). Write the harness to `harness/fuzz_test.go`. It uses the fuzzing that is built into Go:
functions `FuzzXxx(f *testing.F)` that call `f.Fuzz`.

The version of the package that you see is correct. Your harness will be run on other versions of it that you do not
see. Each of them has one planted bug. Some bugs cause a panic, most of them only give a wrong result. A good harness
fails on every version with a bug and never fails on a correct one.

How the harness is judged:

- It gets {{EXECUTIONS}} executions of `f.Fuzz` functions for each version, shared equally by all fuzz targets, on one
  processor and with at most {{SECONDS}} seconds for each target.
- The score is the share of bugs that it finds. It is cut in half if the harness fails on a correct version. There is
  also a correct version that is written differently, so test the documented behaviour and nothing else.
- Only an input that the fuzzer made counts. A failure of a seed from `f.Add` does not count, and neither does a harness
  that fails for the zero value as well. Seeds are still useful, because the fuzzer starts from them.
- A failing input must fail every time. So a fuzz target must not depend on time, random numbers or earlier inputs.
- Only `harness/fuzz_test.go` is used. The package in it is called `harness`, it imports `bench/{{NAME}}`, and it may use
  the standard library. It has at most {{TARGETS}} fuzz targets.
- A harness that contains a copy of the package's code is rejected. A simple model of your own is fine.

The tool `try_harness` compiles your harness and runs it for a short time on the version that you see. Use it: a harness
that does not compile gets 0. Stop when you are satisfied with the harness.

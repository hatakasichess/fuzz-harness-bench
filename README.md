# fuzz-harness-bench

[![ci](https://github.com/hatakasichess/fuzz-harness-bench/actions/workflows/ci.yml/badge.svg)](https://github.com/hatakasichess/fuzz-harness-bench/actions/workflows/ci.yml)

Can a coding agent write a good fuzz harness? The agent gets a Go package with its documentation and writes native Go
fuzz tests (`go test -fuzz`). The score is the share of hidden planted bugs that its harness finds.

The model results are not there yet. The benchmark itself works:

```
go run ./cmd/fhb check            # every harness in hidden/ must get its expected score
go run ./cmd/fhb grade calc my/fuzz_test.go
```

You need Go 1.27 and Docker.

## License

MIT, see [LICENSE](LICENSE).

# Testing

Run all quality gates with:

```sh
go run ./scripts/check
```

Tests under `llmincidentrunbook_test.go` copy fixture files from `testdata/fixtures` into a temporary directory and verify positive and negative cases for `SK031-R01` through `SK031-R06`, byte-identical output across repeated runs, and POSIX script execution.

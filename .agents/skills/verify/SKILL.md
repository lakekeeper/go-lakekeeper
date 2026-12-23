---
name: verify
description: Run full local validation — go vet, golangci-lint, and unit tests. Use before marking a task complete or before opening a PR.
---

From the repo root:

1. `make validate` — runs `go vet` then `golangci-lint run ./...`.
2. `make test` — runs unit tests for `./...` with coverage; integration/e2e tests are excluded by their build tags.

Report any failures with exact output. Fix failures in code you changed in this task, then run both targets again. For a failure in code you did not touch, report it and ask before changing that code.

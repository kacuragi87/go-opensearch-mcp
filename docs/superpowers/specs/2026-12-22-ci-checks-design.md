# CI checks in GitHub Actions — design

Date: 2026-12-22. Status: awaiting maintainer approval.

## Intent and why

The repository runs only the mutation gate in CI (`.github/workflows/gremlins.yml`).
The basic checks the Makefile defines — `lint`, `deps`, `test`, `build` — are not
run in CI at all. This adds them so a push/PR validates the whole `make all`
surface, and pins the Go version so CI uses the same toolchain as local runs.

## Goals

1. A new workflow `.github/workflows/ci.yml` runs `make all` (lint + deps + test
   + build) on push and PR.
2. The Go version is pinned from `go.mod` (`go-version-file: go.mod`), not a
   floating `stable`.
3. The existing gremlins workflow also pins its Go version the same way.

## Non-goals

- Splitting the checks into parallel jobs (one `make all` job keeps CI identical
  to the local run; the checks are fast enough that parallelism buys ~1 minute).
- Running e2e in a separate Docker job (e2e is gated on Docker and runs inside
  `make test` on `ubuntu-latest`, which has Docker).
- Adding coverage reporting, codeql, or other tooling.

## Constraints

- The repository has no git remote yet; both workflows are inert until pushed.
- `make all` = `lint deps test build`; e2e runs inside `test` on Docker-equipped
  runners (~50s extra).
- `go.mod` declares `go 1.27.3`; `go-version-file: go.mod` reads it.

## Approaches considered

1. **One job, `make all`, pinned Go (chosen)**: CI mirrors the local run
   exactly; the Makefile already orders the checks correctly; no duplicated
   orchestration in YAML. Chosen over splitting because the checks are fast and
   the symmetry with `make all` is the valuable property.
2. **Parallel jobs (lint/test/build/deps)**: rejected — ~1 minute of savings,
   more YAML, breaks the "local == CI" symmetry.
3. **Leave Go floating (`stable`)**: rejected — CI could drift from the local
   toolchain; `go-version-file: go.mod` pins it.

## Target design

### `.github/workflows/ci.yml`

```yaml
name: ci

on:
  push:
  pull_request:

jobs:
  ci:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - run: make all
```

### `.github/workflows/gremlins.yml`

Change `go-version: stable` to `go-version-file: go.mod` in the existing
`setup-go` step.

## Decisions (maintainer, in conversation)

- One job running `make all`.
- Pin Go from `go.mod`.

## Left to the builder

- Whether to add `make all` as a single `run` step or split into named steps
  (recommend a single `run: make all` — it is the local command verbatim).
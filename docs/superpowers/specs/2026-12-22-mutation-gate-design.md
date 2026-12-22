# Mutation-testing CI gate — design

Date: 2026-12-22. Status: awaiting maintainer approval.

## Intent and why

Add a mutation-testing quality gate with gremlins (go-gremlins/gremlins): the
tool mutates the code, reruns the tests, and reports mutants no test caught
(LIVED). A green suite can hide bugs the tests never pin; mutation testing
shows whether the tests would fail if the code were wrong. The maintainer wants
a CI gate, with the repository living on GitHub.

## Goals

1. `.gremlins.yaml` at the repo root: the shared config for CI and local runs.
2. GitHub Actions workflow `.github/workflows/gremlins.yml`: runs the gate on
   push/PR via the official `go-gremlins/gremlins-action@v2`, version pinned,
   test map cached, thresholds in `args`.
3. `make mutation`: local target running `gremlins unleash` (requires the
   binary on PATH; the maintainer installs it themselves).
4. `tests/e2e` excluded from the run (Docker-gated, slow).
5. Soft thresholds to start: efficacy 80, mutant-coverage 90 (measured baseline:
   efficacy 86.38%, mutant-coverage 96.09% on `./internal/...`). Ratchet upward
   later.

## Non-goals

- Pinning gremlins as a Go tool dependency in `go.mod` (the action pins the
  version; the module's dependency graph stays clean).
- Installing gremlins locally (the maintainer does it).
- Tightening thresholds to exact current values (soft first, ratchet later).
- Fixing the 3 RUN TIMED OUT mutants or the 87 LIVED mutants (separate work).

## Constraints

- The repository has no git remote yet; the workflow is inert until pushed.
- Gremlins 0.x: configuration flags may change between minor releases; pin the
  version in the action.
- e2e tests are Docker-gated and skip without Docker; they must not run under
  the gate.

## Approaches considered

1. **GitHub Action + `.gremlins.yaml` + `make mutation` (chosen)**: the
   maintainer's stated plan is to live on GitHub, so the official action is the
   idiomatic CI path; the config file is shared by CI and local runs; the make
   target gives a local entry point. Chosen over a tool dependency because the
   action pins the version and keeps `go.mod` clean.
2. **Tool dependency (`go get -tool`)**: pins the version in `go.mod` and runs
   via `go tool gremlins`, but adds gremlins' dependencies to the module's
   dependency graph — noise for a testing tool. Rejected.
3. **Local-only gate (no workflow)**: rejected — the maintainer asked for a CI
   gate.

## Target design

### `.gremlins.yaml`

```yaml
unleash:
  exclude-files:
    - tests/e2e
  threshold:
    efficacy: 80
    mutant-coverage: 90
```

`exclude-files` is a filepath regexp list; `tests/e2e` excludes the e2e suite.
Thresholds fail the run (exit 10 / 11) below the given percent.

### `.github/workflows/gremlins.yml`

```yaml
name: gremlins
on:
  push:
  pull_request:
jobs:
  gremlins:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: stable
      - uses: go-gremlins/gremlins-action@v2
        with:
          version: v0.10.0
          cache: true
```

The action reads `.gremlins.yaml` (thresholds, excludes) from the repo root.
`cache: true` keeps the test map between runs. Version pinned to v0.10.0.

### `Makefile`

Add a `mutation` target:

```make
mutation:
	gremlins unleash ./internal/...
```

Running on `./internal/...` keeps e2e out even without the exclude; the
`.gremlins.yaml` exclude is the belt-and-braces for a bare `gremlins unleash`.

### README

Document the gate: how to install gremlins (mise/brew/manual), what
`make mutation` does, and that CI runs it on push/PR.

## Decisions (maintainer, in conversation)

- CI gate via GitHub Action (the repo will live on GitHub).
- Soft thresholds now (efficacy 80, mutant-coverage 90), ratchet later.
- `tests/e2e` excluded.
- Local installation is the maintainer's job; `make mutation` assumes the
  binary is on PATH.

## Left to the builder

- Whether the workflow runs on push+PR or PR only (recommend both; push warms
  the cache for PRs).
- Whether `make mutation` should pass `./internal/...` or rely on the exclude
  (recommend the package list; it is explicit and does not depend on the
  exclude regexp matching).
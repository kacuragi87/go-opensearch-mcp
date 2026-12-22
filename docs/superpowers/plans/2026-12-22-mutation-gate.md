# Mutation-Testing CI Gate Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a mutation-testing quality gate with gremlins: a shared `.gremlins.yaml`, a GitHub Actions workflow, and a local `make mutation` target, with soft thresholds (efficacy 80, mutant-coverage 90) and `tests/e2e` excluded.

**Architecture:** The official `go-gremlins/gremlins-action@v2` runs the gate in CI (version pinned, test map cached); `.gremlins.yaml` is the shared config both CI and local runs read; `make mutation` is the local entry point requiring the gremlins binary on PATH.

**Tech Stack:** GitHub Actions, gremlins v0.10.0, Make, YAML.

**Spec:** `docs/superpowers/specs/2026-12-22-mutation-gate-design.md`

## Global Constraints

- Go 1.27.3. Module `github.com/kacuragi87/go-opensearch-mcp`.
- Gremlins 0.x: pin the version in the action (`v0.10.0`); config flags may change between minor releases.
- The repository has no git remote yet; the workflow is inert until pushed.
- `tests/e2e` is Docker-gated and slow; it must not run under the gate.
- Measured baseline (from a `gremlins unleash ./internal/...` run): efficacy 86.38%, mutant-coverage 96.09%. Thresholds 80/90 leave ~6 pp of headroom.
- Specs and plans are English only.

## Review Focus

- The `.gremlins.yaml` keys must be valid for gremlins v0.10.0 — an unknown key is an error (gremlins names it and fails). Pinned by Task 1's validation step.
- The workflow must pin the action version and enable caching, or the gate drifts and re-runs the slow test map every time. Pinned by Task 2's file content.
- `make mutation` must not silently pass when gremlins is absent — a missing binary should fail loudly, not skip. Pinned by Task 3's guard.
- e2e must stay out of the run both via the package list and the exclude regexp. Pinned by Task 1 (exclude) and Task 3 (package list).

---

### Task 1: `.gremlins.yaml` — shared config

**Files:**
- Create: `.gremlins.yaml`

**Interfaces:**
- Consumes: nothing.
- Produces: the config the action and `make mutation` both read (thresholds, excludes). Task 3's make target relies on it existing.

- [ ] **Step 1: Create `.gremlins.yaml`**

```yaml
unleash:
  exclude-files:
    - tests/e2e
  threshold:
    efficacy: 80
    mutant-coverage: 90
```

- [ ] **Step 2: Validate the config against gremlins**

Run: `gremlins unleash --dry-run ./internal/... 2>&1 | head -5` (or `gremlins unleash --help` to confirm the binary reads the file).
Expected: no "unknown key" error; gremlins starts. If it names an unknown key, fix the YAML spelling against the v0.10.0 schema.

- [ ] **Step 3: Commit**

```bash
git add .gremlins.yaml
git commit -m "ci: add gremlins config with soft thresholds and e2e exclude"
```

---

### Task 2: GitHub Actions workflow

**Files:**
- Create: `.github/workflows/gremlins.yml`

**Interfaces:**
- Consumes: `.gremlins.yaml` from Task 1 (the action reads it from the repo root).
- Produces: the CI gate. No downstream task depends on this file.

- [ ] **Step 1: Create `.github/workflows/gremlins.yml`**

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

- [ ] **Step 2: Sanity-check the YAML**

Run: `python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/gremlins.yml'))" && echo OK`
Expected: `OK` (valid YAML). The workflow is inert until the repo has a remote; this only checks syntax.

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/gremlins.yml
git commit -m "ci: run gremlins mutation gate on push and PR"
```

---

### Task 3: `make mutation` target + README

**Files:**
- Modify: `Makefile` (add `mutation` target, add to `.PHONY`)
- Modify: `README.md` (document the gate under `## Development`)

**Interfaces:**
- Consumes: `.gremlins.yaml` from Task 1.
- Produces: the local entry point. No downstream task depends on this.

- [ ] **Step 1: Add the `mutation` target to the Makefile**

Add `mutation` to the `.PHONY` line and append the target:

```make
mutation:
	@if ! command -v gremlins >/dev/null 2>&1; then \
	  echo "gremlins not found on PATH; install it (mise, brew, or the release page)"; exit 1; \
	fi; \
	gremlins unleash ./internal/...
```

The guard fails loudly when the binary is absent instead of silently skipping. The explicit `./internal/...` package list keeps e2e out even without the exclude regexp.

- [ ] **Step 2: Document the gate in the README**

Under `## Development`, after the existing test commands, add:

```markdown
### Mutation testing

`make mutation` runs the gremlins mutation gate on the unit packages
(`./internal/...`; e2e is excluded). It requires the `gremlins` binary on PATH
— install it with `mise use github:go-gremlins/gremlins@0.10.0`, the Homebrew
cask, or the release page. CI runs the same gate on every push and PR via
`.github/workflows/gremlins.yml` (`.gremlins.yaml` holds the shared config:
thresholds efficacy 80 / mutant-coverage 90, e2e excluded).
```

- [ ] **Step 3: Verify the target runs (binary present)**

Run: `make mutation 2>&1 | tail -5`
Expected: gremlins runs and reports efficacy/mutant-coverage above the thresholds (exit 0). If gremlins is not installed, the guard prints the install hint and exits 1.

- [ ] **Step 4: Commit**

```bash
git add Makefile README.md
git commit -m "build: add make mutation target and document the gate"
```

---

## Self-Review

**1. Spec coverage:** every spec goal maps — config (Task 1), workflow (Task 2), make target + README (Task 3). Non-goals (tool dependency, local install, threshold tightening) correctly untouched.

**2. Step scan:** each step is one action with a checkable result. File contents are given verbatim (the spec pins exact values); no step decides nothing.

**3. Type consistency:** `.gremlins.yaml` keys (`exclude-files`, `threshold.efficacy`, `threshold.mutant-coverage`) match the v0.10.0 schema; the action version `v0.10.0` matches the spec.

**4. Review Focus:** config validity (Task 1 Step 2), version pin + cache (Task 2), loud failure on missing binary (Task 3 Step 1 guard), e2e exclusion both ways (Task 1 + Task 3) — each pinned.

**5. Proportion:** plan is proportionate to the small spec; the three files are small and given verbatim.
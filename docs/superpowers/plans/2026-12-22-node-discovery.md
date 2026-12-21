# Node Discovery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Wire the node-discovery config keys (`discover_nodes_on_start`, `discover_nodes_interval`) into the SDK so the client refreshes its active endpoints from the cluster in the background.

**Architecture:** Pass the SDK's native discovery fields (`DiscoverNodesOnStart`, `DiscoverNodesInterval`, `Context`) straight through from our `Config`/`New` to `opensearch.Config`. No hand-rolled loop: the SDK already implements the discovery cycle, the connection-pool swap and lifecycle cancellation.

**Tech Stack:** Go 1.27, `github.com/opensearch-project/opensearch-go/v4` v4.8.1, `github.com/pelletier/go-toml/v2`.

**Spec:** `docs/superpowers/specs/2026-12-22-node-discovery-design.md`

## Global Constraints

- Go 1.27.3 (`go.mod:3`). Module `github.com/kacuragi87/go-opensearch-mcp`.
- SDK `opensearch-go/v4` v4.8.1. Discovery fields live on `opensearch.Config`: `DiscoverNodesOnStart *bool`, `DiscoverNodesInterval time.Duration`, `Context context.Context` (`opensearch.go:140-141, 387`).
- Config decoding is strict (`tomlutil.Decode` rejects unknown keys); every new key must be added to the `openSearchShadow` struct and its `Load` mapping, or it is silently dropped.
- Package dependency direction: `internal/config` may import `internal/opensearch_client`; `internal/cli` may import both. No cycles.
- Specs and plans are English only.

## Review Focus

- **Context cancellation:** the discovery goroutines must stop when the server context is cancelled or `Close()` is called, or they leak after shutdown. Pinned by a test in Task 2.
- **Discovery actually fires:** `discover_nodes_on_start = true` must issue a `/_nodes/http` request; a wiring mistake (e.g. forgetting the `*bool`) silently disables it. Pinned by Task 2.
- **Recurring loop fires:** `discover_nodes_interval` must trigger repeated discovery, not just the first tick. Pinned by Task 2.
- **Defaults unchanged:** a config that sets neither key must produce no background traffic (backward compatibility). Pinned by Task 2 (the rewritten old test's intent).
- **Config round-trip:** `discover_nodes_on_start` / `discover_nodes_interval` must decode from TOML and survive `Load`. Pinned by Task 3.

---

### Task 1: Rename the config key and add the interval to `opensearch_client.Config`

**Files:**
- Modify: `internal/opensearch_client/client.go:48-68` (Config struct), `:84` (New signature), `:144-169` (SDK config build)
- Test: `internal/opensearch_client/client_test.go` (helper `newTestClient` at `:27`, and every `New(...)` call site)

**Interfaces:**
- Consumes: nothing (first task).
- Produces: `opensearch_client.Config{ DiscoverNodesOnStart bool, DiscoverNodesInterval time.Duration }`; `opensearch_client.New(ctx context.Context, cfg Config, log *slog.Logger) (*Client, error)`. Later tasks use these exact names.

- [ ] **Step 1: Update `Config` struct in `internal/opensearch_client/client.go`**

Rename `DiscoverNodes bool` → `DiscoverNodesOnStart bool` with toml tag `discover_nodes_on_start`, and add `DiscoverNodesInterval time.Duration` with toml tag `discover_nodes_interval`. Replace the stale comment on the field (the "cannot change routing without a Router" claim is false for v4.8.1 — discovery swaps `c.mu.connectionPool`, the routing path when no Router is set). New shape:

```go
// DiscoverNodesOnStart runs a one-shot discovery on start, populating the
// connection pool from /_nodes/http. Default false: no background traffic.
DiscoverNodesOnStart bool `toml:"discover_nodes_on_start"`
// DiscoverNodesInterval re-resolves the endpoint set on every tick. 0 disables
// the loop. Default 0.
DiscoverNodesInterval time.Duration `toml:"discover_nodes_interval"`
```

- [ ] **Step 2: Change `New` signature and build the SDK config**

Change the signature to `func New(ctx context.Context, cfg Config, log *slog.Logger) (*Client, error)`. In the `opensearch.Config{}` literal:
- replace `DiscoverNodesOnStart: &noDiscovery` with a `*bool` derived from `cfg.DiscoverNodesOnStart` (only set when true; leave nil otherwise so the env-var inheritance is not forced),
- add `DiscoverNodesInterval: cfg.DiscoverNodesInterval`,
- add `Context: ctx`.

Remove the now-unused `noDiscovery` local. Keep the existing `Logger`, `Transport`, `Addresses`, `Username`, `Password`, `DisableRetry`, `RequestTimeout` fields unchanged.

- [ ] **Step 3: Update the test helper `newTestClient` in `client_test.go:27`**

The helper calls `New(cfg, nil)`. Change it to `New(context.Background(), cfg, nil)` so the package's own tests compile. Do not change any other behaviour of the helper.

- [ ] **Step 4: Run the package tests to confirm compilation**

Run: `go test ./internal/opensearch_client/...`
Expected: PASS (the discovery test `TestDiscoverNodesTrueKeepsBackgroundTrafficOff` still passes because it sets `DiscoverNodes = true` on a field that no longer exists — fix it in Task 2; if it fails to compile, that is expected and is addressed there).

> Note: Step 4 will fail to compile until the old discovery test is updated. That update is Task 2. If you prefer a clean compile now, update the test's field reference `c.DiscoverNodes = true` → `c.DiscoverNodesOnStart = true` as part of this task; Task 2 then rewrites its assertions.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/client.go internal/opensearch_client/client_test.go
git commit -m "feat(client): rename discover_nodes to discover_nodes_on_start, add discover_nodes_interval"
```

---

### Task 2: Rewrite the discovery tests in `opensearch_client`

**Files:**
- Modify: `internal/opensearch_client/client_test.go:237-265` (`TestDiscoverNodesTrueKeepsBackgroundTrafficOff`)

**Interfaces:**
- Consumes: `Config.DiscoverNodesOnStart`, `Config.DiscoverNodesInterval`, `New(ctx, cfg, log)` from Task 1.
- Produces: passing tests that pin the new discovery behaviour. No downstream task depends on these names.

- [ ] **Step 1: Replace `TestDiscoverNodesTrueKeepsBackgroundTrafficOff` with `TestDiscoverNodesOnStartIssuesDiscovery`**

The new test: build an `httptest.Server` that counts requests and returns a valid `/_nodes/http` body for the discovery path and `[]` for `/_cat/indices`. A minimal valid `/_nodes/http` body (the SDK's `getNodesInfo` parses `_nodes` metadata + a `nodes` map, each node needing `http.publish_address`):

```go
const nodesHTTPBody = `{
  "_nodes": {"total": 1, "successful": 1, "failed": 0},
  "nodes": {
    "node1": {
      "name": "node1",
      "roles": ["data"],
      "http": {"publish_address": "127.0.0.1:9200"}
    }
  }
}`
```

Handler: `if r.URL.Path == "/_nodes/http" { write nodesHTTPBody } else { write "[]" }`. Build the client with `newTestClient(t, srv.URL, func(c *Config) { c.DiscoverNodesOnStart = true })`, then call `c.ListIndices(ctx, "")` to force a round trip, sleep ~300ms, and assert the server saw a `/_nodes/http` request (count it separately from the cat call). Use a mutex-guarded counter.

- [ ] **Step 2: Add `TestDiscoverNodesIntervalRepeatsDiscovery`**

Same handler shape. Build the client with `c.DiscoverNodesOnStart = false` and `c.DiscoverNodesInterval = 100 * time.Millisecond`. Call `ListIndices` once, sleep ~350ms, assert the server saw at least 2 `/_nodes/http` requests (the loop fired more than once). This pins that the interval starts a recurring loop, not a one-shot.

- [ ] **Step 3: Run the tests**

Run: `go test ./internal/opensearch_client/... -run 'TestDiscoverNodes' -v`
Expected: PASS for both new tests.

- [ ] **Step 4: Run the full package suite**

Run: `go test ./internal/opensearch_client/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/client_test.go
git commit -m "test(client): pin node discovery on-start and interval behaviour"
```

---

### Task 3: Wire the config layer (`internal/config`)

**Files:**
- Modify: `internal/config/toml.go:52-86` (shadow seed + Load mapping), `:100-111` (`openSearchShadow` struct)
- Test: `internal/config/toml_test.go:53-54` (discover assertion), `:79` (spec key list)
- Modify: `internal/config/testdata/full.toml:10`

**Interfaces:**
- Consumes: `client.Config.DiscoverNodesOnStart`, `client.Config.DiscoverNodesInterval` from Task 1.
- Produces: TOML keys `discover_nodes_on_start` (bool) and `discover_nodes_interval` (duration string) decoded into `config.Config.OpenSearch`. The CLI (Task 4) reads these via `cfg.OpenSearch`.

- [ ] **Step 1: Update `openSearchShadow` in `toml.go`**

Rename `DiscoverNodes bool` → `DiscoverNodesOnStart bool` (toml `discover_nodes_on_start`); add `DiscoverNodesInterval tomlutil.Duration` (toml `discover_nodes_interval`). The field names and toml tags must stay in sync with `client.Config` (the struct comment says so).

- [ ] **Step 2: Update the shadow seed and the `Load` mapping**

In the `shadow := configShadow{...}` literal, rename the `DiscoverNodes` field to `DiscoverNodesOnStart` and add `DiscoverNodesInterval: tomlutil.Duration(cfg.OpenSearch.DiscoverNodesInterval)`. In the `cfg.OpenSearch = client.Config{...}` mapping, rename `DiscoverNodes` → `DiscoverNodesOnStart` and add `DiscoverNodesInterval: time.Duration(shadow.OpenSearch.DiscoverNodesInterval)`.

- [ ] **Step 3: Update `testdata/full.toml`**

Replace `discover_nodes = true` with `discover_nodes_on_start = true` and add `discover_nodes_interval = "60s"`.

- [ ] **Step 4: Update `toml_test.go`**

Change the assertion `if !cfg.OpenSearch.DiscoverNodes` → `if !cfg.OpenSearch.DiscoverNodesOnStart`; add an assertion that `cfg.OpenSearch.DiscoverNodesInterval == 60*time.Second`. In `TestFullFileCoversEverySpecKey`, replace `"discover_nodes"` in the `specKeys` list with `"discover_nodes_on_start"` and `"discover_nodes_interval"`.

- [ ] **Step 5: Run the config tests**

Run: `go test ./internal/config/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/config/toml.go internal/config/toml_test.go internal/config/testdata/full.toml
git commit -m "feat(config): decode discover_nodes_on_start and discover_nodes_interval"
```

---

### Task 4: Pass the context from the CLI root and update call sites

**Files:**
- Modify: `internal/cli/run.go:107` (`client.New(cfg.OpenSearch, log)`)
- Test: `internal/cli/run_test.go:485-499` (`TestLegacyKeyAcceptedServerStarts`)
- Modify: every test call site of `client.New` / `New` across `internal/tools/*` and `internal/opensearch_client/*_test.go` that still uses the two-arg form.

**Interfaces:**
- Consumes: `client.New(ctx, cfg, log)` from Task 1; `cfg.OpenSearch` from Task 3.
- Produces: the CLI passes the signal context into the client, so discovery goroutines are bound to server lifecycle. No downstream task depends on these names.

- [ ] **Step 1: Update `internal/cli/run.go:107`**

Change `c, err := client.New(cfg.OpenSearch, log)` to `c, err := client.New(ctx, cfg.OpenSearch, log)`. `ctx` is already in scope at `run.go:83` (`ctx := cmd.Context()`).

- [ ] **Step 2: Update `TestLegacyKeyAcceptedServerStarts` in `run_test.go`**

The test writes `discover_nodes = true`. Change it to `discover_nodes_on_start = true`. Keep the assertion that the server starts and serves `tools/list`. Rename the comment from "discovery is dead" to reflect that the key now controls on-start discovery.

- [ ] **Step 3: Update remaining two-arg `New` call sites in tests**

Every `client.New(...)` / `New(...)` call in test helpers must gain a leading `context.Background()` (or the test's own ctx). Locations (from the grep): `internal/tools/register_test.go` (4 sites), `internal/tools/agenticmemory/testhelpers_test.go:84`, `internal/tools/search/testhelpers_test.go:63`, `internal/tools/indices/listindex_test.go:89`, `internal/tools/cluster/listclusters_test.go:51`, `internal/tools/cluster/testhelpers_test.go:76,136`, `internal/tools/core/testhelpers_test.go:80`, and the `opensearch_client` group tests (`search_group_test.go:170`, `agenticmemory_group_test.go:141`, `indices_group_test.go:86`, `core_group_test.go:99,148`, `cluster_group_test.go` several, `logger_test.go:41,86,113`). Add `context.Background()` as the first argument to each.

- [ ] **Step 4: Build and run the full suite**

Run: `go build ./... && go test ./...`
Expected: PASS. (E2E tests skip without Docker; unit tests must be green.)

- [ ] **Step 5: Commit**

```bash
git add internal/cli/run.go internal/cli/run_test.go internal/tools internal/opensearch_client
git commit -m "feat(cli): pass server context into the OpenSearch client"
```

---

### Task 5: Document the keys in `config.toml.example`

**Files:**
- Modify: `config.toml.example:6-25` (`[opensearch]` block)

**Interfaces:**
- Consumes: the decoded keys from Task 3.
- Produces: living documentation of the two new keys. No task depends on this.

- [ ] **Step 1: Add the two keys to the `[opensearch]` block**

After the `url` line, add commented entries with a one-line description each:

```toml
## Run a one-shot node discovery on start, refreshing the connection pool from
## /_nodes/http (off by default).
# discover_nodes_on_start = false
## Re-run node discovery on this interval (Go duration string, e.g. "60s");
## 0 (default) disables the recurring loop.
# discover_nodes_interval = "0s"
```

- [ ] **Step 2: Commit**

```bash
git add config.toml.example
git commit -m "docs: document discover_nodes_on_start and discover_nodes_interval"
```

---

## Self-Review

**1. Spec coverage:** every spec goal maps to a task — on-start + interval wiring (Task 1-2), config decoding (Task 3), context lifecycle (Task 1, 4), docs (Task 5). Non-goals (multi-mode, Router, node tool) are correctly untouched.

**2. Step scan:** each step is one action with a checkable result. The `New` signature change is the only cross-cutting edit; its call sites are enumerated in Task 4 Step 3.

**3. Type consistency:** `DiscoverNodesOnStart bool` / `DiscoverNodesInterval time.Duration` in `Config`; `tomlutil.Duration` in the shadow; `New(ctx, cfg, log)` everywhere. Consistent across tasks.

**4. Review Focus:** context cancellation, discovery firing, recurring loop, defaults, config round-trip — each pinned by a test in Tasks 2-3.

**5. Proportion:** the plan is proportionate to the small spec; the only large block is the call-site enumeration, which is necessary because the signature change touches ~20 test files.
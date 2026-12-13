# Web server assembly and CLI simplification — implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One `mcpserver.Server` value serving MCP handler + health probes + `/metrics` on a single listener, plus a stdlib-`flag` CLI with the same flag surface, precedence and exit-code contract.

**Architecture:** Repair the config layer onto the new SDK `client.Config` first (everything else blocks on it), finish `internal/tools` against the new client, then add the `internal/metrics` singleton, reassemble `internal/mcpserver` as a struct with methods, and replace the cobra/fang CLI with `cli.Run(ctx, args) int` + exec'd child-process tests.

**Tech Stack:** Go 1.27.3; `github.com/mark3labs/mcp-go` v1.5.0 (pinned, stdio shape validated by maintainer); `github.com/opensearch-project/opensearch-go/v4` v4.8.1; `github.com/VictoriaMetrics/metrics` v1.45.0; `github.com/pelletier/go-toml/v2` v2.4.3.

**Spec:** `docs/superpowers/specs/2026-11-23-webserver-design.md` (authoritative on conflicts; the plan follows it plus the two maintainer rulings below).

## Global Constraints

- Go 1.27.3; mcp-go pinned at v1.5.0 — `NewStdioServer(s).Listen(ctx, os.Stdin, os.Stdout)` is the only stdio call shape; never `ServeStdio` (it installs its own SIGINT/SIGTERM handler that fights `main.go`'s `signal.NotifyContext`).
- Metric counter prefix `mcp_opensearch_`; names and labels unchanged from `internal/mcpserver/hooks/metrics.go`.
- Main port (http mode) carries exactly `/mcp`, `/health/liveness`, `/health/readiness`, `/metrics`. One listener, one web server. stdio mode has no HTTP surface.
- No global loggers: everything logs through the `*slog.Logger` built in `cli` from `--log-level`/`--log-format`; mcp-go gets it via `WithLogger` and `WithStreamableHTTPLogger`.
- No package-level mutable state in `mcpserver`; `Health` is per-`Server` instance. The one deliberate exception: `internal/metrics`' process-wide singleton set.
- Precedence: flags > env > file; a source only overwrites the keys it sets.
- Output discipline: stdout carries JSON-RPC (stdio mode) or the `-version` line, nothing else.
- Package dependency direction stays downward: `cli` → `mcpserver`, `client`, `config`, `logging`; `mcpserver` → `metrics`, `tools`, `client`; no cycles.
- **Package-owned config**: `mcpserver` does not import `internal/config` — it defines its own `Config{Transport, Host, Port}` and the CLI maps `config.Config` onto it. `internal/metrics` takes no configuration at all.
- Tests are local by default; cluster integration stays gated on `IT_OPENSEARCH_URL`.
- Commit after every task, message style `type(scope): summary` (repo convention: `feat(mcpserver): ...`, `refactor(tools): ...`).
- Cobra and fang are removed from `go.mod` in Task 9 (`go mod tidy`); do not add dependencies.

## Maintainer rulings (binding, recorded 2026-12-13)

1. **Dead OpenSearch config keys are deleted now, not deferred**: `client_cert_path`, `client_key_path`, `query_timeout`, `max_response_size`, `version_probe_timeout` leave `internal/config` (env bindings, `Validate()` checks, `Defaults()` values, tests, `testdata/full.toml` keys) because the SDK `client.Config` no longer carries them. The SDK client does not use them; a config key nothing reads is a lie.
2. **Quoted TOML durations get a small dedicated package** (maintainer's words: "небольшой пакет, который будет содержать кастомный тип, анмаршаллер и функции для декодирования файла в структуру"): `internal/tomlutil` with the custom `Duration` type (UnmarshalText/MarshalText) and the file-decode helpers (`Load`, `Defaults`-style decode of a struct from a file path). `config.Load` delegates to it. Verified: `go-toml/v2` cannot decode `timeout = "45s"` into plain `time.Duration` ("cannot decode TOML string into struct field"); a `*Duration` receiver with UnmarshalText fixes it (quoted → 45s, bare `30` → 30ns, garbage → error — all verified against v2.4.3).
3. **Hidden legacy flags are hidden by output ownership, not by rune tricks**: `flag.PrintDefaults` does *not* skip non-printable flag names — it prints them (`-^@hidden string`, verified against Go 1.27.3). The CLI keeps the spec's output discipline by giving the FlagSet `SetOutput(io.Discard)` and printing one plain error line itself; `-mode`/`-profile` are registered under their plain names and simply never appear in any usage output the package prints. Accepted and ignored, warning on stderr when set (spec Decision 7's "hidden" goal is achieved; the mechanism is corrected).

## Review Focus

The spec implies these inputs/conditions its task tests do not all exercise. Each line is pinned by the named test in the owning task:

- **Flag surface drift** — someone renames or drops a flag; a child-process test must prove every flag still parses. Pinned in Task 8 (`TestFlagSurface` execs each flag and asserts non-2 exit / no "not defined").
- **Legacy flags still accepted** — a copied Python manifest with `-mode solo` must start, not die with "flag provided but not defined"; the warning must name the flag. Pinned in Task 8 (`TestLegacyFlagsAcceptedAndWarned`).
- **stdout purity in stdio mode** — a stray debug print would corrupt the JSON-RPC channel; every stdio child test asserts every stdout line is a JSON-RPC frame. Pinned in Task 8 (`TestStdioServesToolsList`, `TestLegacyFlagsAcceptedAndWarned`, `TestLegacyKeyAcceptedServerStarts`).
- **Metrics end-to-end** — hooks mounted but the counter never appears on `/metrics` would pass unit-level assertions; one HTTP round trip must produce a visible counter. Pinned in Task 4 (`TestHandlerServesHookCounters`) and Task 9 (end-to-end over `/mcp` on the same listener).
- **Cancelled context returns nil** — the shutdown contract (SIGINT/SIGTERM → exit 0); a cancelled `Run` returning an error would exit 1 on a normal stop. Pinned in Task 5 (`TestRunCancelledContextReturnsNil`) and Task 8 (`TestShutdownBySignalExitsZero`).

---

### Task 1: `internal/tomlutil` — TOML file decoding with duration support

**Files:**
- Create: `internal/tomlutil/tomlutil.go`
- Create: `internal/tomlutil/tomlutil_test.go`

**Interfaces:**
- Consumes: nothing (leaf package).
- Produces:
  - `type Duration time.Duration` with `UnmarshalText`/`MarshalText` (same semantics as the deleted `config.Duration`: quoted string parsed via `time.ParseDuration`, bare integer stays nanoseconds, `MarshalText` round-trips).
  - `func Decode(path string, v any) error` — open `path`, decode with `DisallowUnknownFields`, wrap failures with `parse config %s: %w` (exact wording of the current `config.Load`).
  - `func NameUnknownKeys(err error) error` — moved verbatim from `config.Load`'s helper (strict-missing-error key naming).

- [ ] **Step 1: Write the failing tests** in `internal/tomlutil/tomlutil_test.go` (package `tomlutil`):

  ```go
  // TestDurationQuotedString: Load a file with `timeout = "45s"` into a struct
  // with a tomlutil.Duration field; assert 45*time.Second.
  // TestDurationBareIntegerIsNanoseconds: `timeout = 30` → 30*time.Nanosecond.
  // TestDurationGarbageIsAnError: `timeout = "abc"` → error.
  // TestDecodeMissingFileFails: Decode("/nope.toml", &v) → error naming the path.
  // TestDecodeRejectsUnknownKey: a file with a typo'd key → error naming the key
  //   (via NameUnknownKeys, message contains the key).
  // TestDurationMarshalTextRoundTrip: Marshal a struct with a Duration field,
  //   re-decode it, value unchanged.
  ```

  Test data: inline `toml.Unmarshal` for the duration cases; `t.TempDir()` files for Decode/NameUnknownKeys cases (keep `testdata/` out of this package — `config`'s fixtures stay there).

- [ ] **Step 2: Run tests to verify they fail**

  Run: `go test ./internal/tomlutil/ -v`
  Expected: FAIL — package does not exist / undefined symbols.

- [ ] **Step 3: Implement** `internal/tomlutil/tomlutil.go`. `Duration` as `time.Duration`-based type with pointer-receiver `UnmarshalText` (error wording `invalid duration %q: %w`) and value-receiver `MarshalText` (`time.Duration(d).String()`). `Decode` = open + `toml.NewDecoder(f).DisallowUnknownFields().Decode(v)`, errors wrapped `parse config %s: %w`. `NameUnknownKeys` copied verbatim from `internal/config/toml.go:65-77` (its `nameUnknownKeys`).

- [ ] **Step 4: Run tests to verify they pass**

  Run: `go test ./internal/tomlutil/ -v`
  Expected: PASS.

- [ ] **Step 5: Commit**

  ```bash
  git add internal/tomlutil/
  git commit -m "feat(tomlutil): file decoder with duration support for the config layer"
  ```

### Task 2: Repair `internal/config` onto the SDK client and tools.Config

**Files:**
- Modify: `internal/config/config.go` (already done in worktree — keep `OpenSearch client.Config`, `Tools tools.Config`; delete the old type definitions if not yet deleted)
- Modify: `internal/config/toml.go` — `Defaults()` drops `QueryTimeout`/`VersionProbeTimeout`/`MaxResponseSize` (keep `Timeout: 30 * time.Second`, `SSLVerify: true`); `Load` delegates to `tomlutil.Decode` + `tomlutil.NameUnknownKeys`; `OpenSearch` block uses `tomlutil.Duration`
- Modify: `internal/config/env.go` — delete the five dead bindings (`OPENSEARCH_CLIENT_CERT_PATH`, `OPENSEARCH_CLIENT_KEY_PATH`, `OPENSEARCH_QUERY_TIMEOUT`, `OPENSEARCH_MAX_RESPONSE_SIZE`, `OPENSEARCH_VERSION_PROBE_TIMEOUT`) and `setDuration` (Timeout binding becomes a plain `time.ParseDuration` closure writing `c.OpenSearch.Timeout` directly, same error wording `want a duration such as 30s or 5m, got %q`); `parseCategories` returns `map[string]tools.Category`
- Modify: `internal/config/validate.go` — delete the mTLS-pair check, `query_timeout`, `max_response_size`, `version_probe_timeout` checks (keep `opensearch.timeout > 0`); `Category` references become `tools.Category`
- Modify: `internal/config/toml_test.go`, `internal/config/env_test.go`, `internal/config/validate_test.go`, `internal/config/helpers_test.go` — drop the assertions/cases for the five dead keys and the `time.Duration(cfg.X)` conversions (fields are now `time.Duration` directly; drop the conversions); `TestEnvBindingNamesAreExactlyTheSpecSet` allowed-set loses the five env names; `TestLoadFullFile` loses max_response_size/query_timeout/version_probe_timeout/client-cert assertions; `TestFullFileCoversEverySpecKey` specKeys loses `"query_timeout"`, `"max_response_size"`, `"version_probe_timeout"` (client-cert keys already dropped by the maintainer's edit); delete `internal/config/duration_test.go` references if any remain
- Modify: `internal/config/testdata/full.toml` — delete `client_cert_path`, `client_key_path`, `query_timeout`, `max_response_size`, `version_probe_timeout` lines
- Delete: `internal/config/testdata/int_duration.toml` (its contract moved to tomlutil); `internal/config/duration.go` is already deleted — keep it deleted

**Interfaces:**
- Consumes: `tomlutil.Decode`, `tomlutil.NameUnknownKeys`, `tomlutil.Duration` (Task 1); `client.Config`, `tools.Config`/`tools.Category`/`tools.Override` (already exist).
- Produces: `config.Defaults()`, `config.Load(path)`, `config.ApplyEnvStrict(&cfg, lookup) ([]string, error)`, `config.ApplyEnv`, `Config.Validate() error` — the same four entry points the CLI and tests already use, unchanged signatures.

- [ ] **Step 1: Run the config tests to see the current breakage**

  Run: `go test ./internal/config/ 2>&1 | head -20`
  Expected: build failures naming `QueryTimeout`, `MaxResponseSize`, `VersionProbeTimeout`, `ClientCertPath`, `ClientKeyPath`, `Duration`, `Category`, `Override`.

- [ ] **Step 2: Apply the edits above** (five dead keys + Duration type + `tools.Category` references). Keep every other binding, warning and test behaviour identical — the spec's env contract is otherwise unchanged.

- [ ] **Step 3: Run tests to verify they pass**

  Run: `go test ./internal/config/ -v`
  Expected: PASS (the maintained tests — precedence, warnings, reserved categories, zero-limit rules, unknown keys — still pin the contract).

- [ ] **Step 4: Commit**

  ```bash
  git add internal/config/
  git commit -m "refactor(config): mirror the SDK client config; drop unported keys; durations via tomlutil"
  ```

### Task 3: Finish `internal/tools` against the SDK client (exported `Register`)

**Files:**
- Modify: `internal/client/client.go` — add domain wrappers + version probe (see Step 3)
- Modify: `internal/tools/listindex.go` — handler takes `*client.Client` end to end; add exported `Register`
- Modify: `internal/tools/testhelpers_test.go` — `opensearchConfigFor` returns `client.Config` (was `config.OpenSearch`)
- Modify: `internal/tools/listindex_test.go` — `call()` invokes `toolListIndexHandler(ctx, c, tcr)` (client param, no `Deps`); drop the `client.New(cfg, nil)` two-arg call in `fakeCluster.client`
- Test: `internal/client/client_test.go` — add wrapper tests (Step 2)

**Interfaces:**
- Consumes: `client.Client` (exists: `New(Config)`, `ListIndices`, `Close`, `do[T]`, `Error`/`NewError`); `mcp.CallToolRequest.GetString/GetBool`; mcp-go `server.MCPServer.AddTool`.
- Produces (later tasks rely on these exact names):
  - `client.Client.IndexDetail(ctx, index string) ([]byte, error)` — raw JSON body of `GET /{index}` (SDK `Indices.Get` + `resp.Inspect().Response.HijackBody()`); 404/403/5xx through `do`'s typed errors.
  - `client.Client.ResolveIndex(ctx, pattern string) ([]string, error)` — `GET /_resolve/index/{pattern}` names (SDK `Indices.Resolve`).
  - `client.Client.ClusterVersion(ctx) (Version, error)` and `client.Client.CheckVersion(ctx, min Version) error` — lazy cached fail-open probe of `GET /` (SDK `Info`); `Version` struct with `Major/Minor/Patch/Distribution`, `String()`, `ParseVersion(s)`; `CheckVersion` returns nil when the probe fails (fail-open), error only when the parsed version is below `min`.
  - `tools.Register(s *server.MCPServer, c *client.Client)` — registers `ListIndexTool`.

- [ ] **Step 1: Write failing client-wrapper tests** in `internal/client/client_test.go`, following the existing httptest pattern (`newTestClient`, `catBody`):

  ```go
  // TestIndexDetailReturnsRawBody: fake server answers GET /alpha with
  //   {"alpha":{"settings":{}}}; IndexDetail returns those bytes verbatim.
  // TestIndexDetailErrorCarriesStatus: 404 → typed error with Status 404.
  // TestResolveIndexNames: fake server answers /_resolve/index/* with
  //   {"indices":[{"name":"x"},{"name":"y"}]}; ResolveIndex → ["x","y"].
  // TestClusterVersionProbesOnce: server counts GET / requests; two
  //   ClusterVersion calls → one request, same value both times.
  // TestCheckVersionFailOpen: server answers 500 on / → CheckVersion returns
  //   nil (the probe failed, the gate does not block).
  // TestCheckVersionBelowMinimum: server answers version 0.9.0 →
  //   CheckVersion(1.0.0) errors naming the versions.
  ```

- [ ] **Step 2: Run them to verify they fail**

  Run: `go test ./internal/client/ -run "TestIndexDetail|TestResolveIndex|TestClusterVersion|TestCheckVersion" -v`
  Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement the client wrappers** in `internal/client/client.go` (new file `version.go` for the probe is fine; keep `do[T]` as the error path):

  - `IndexDetail`: `do(ctx, func(ctx) (*opensearchapi.IndicesGetResp, error) { return c.api.Indices.Get(ctx, req) })`; on success return `resp.Inspect().Response.HijackBody()` (copy semantics per SDK doc: retain is allowed after Hijack). `IndicesGetReq{Indices: []string{index}}`.
  - `ResolveIndex`: `do(ctx, ... Indices.Resolve ...)`; collect `resp.Indices[i].Name`. `IndicesResolveReq{Indices: []string{pattern}}`.
  - Version probe: port `internal/opensearch/version.go` from commit `4f039cd` (git show) — `Version`, `ParseVersion` (three components, `-suffix` dropped), `ClusterVersion` (lazy, shared, failure not cached, one probe at a time via a wait channel), `CheckVersion` (fail-open: probe error → nil). Replace the hand-written transport with `c.api.Info(ctx, nil)` + `do` for error mapping; `Distribution` from `resp.Version.Distribution`.

- [ ] **Step 4: Run client tests to verify they pass**

  Run: `go test ./internal/client/ -v`
  Expected: PASS.

- [ ] **Step 5: Rewrite `internal/tools/listindex.go`** to the new API:

  - `toolListIndexHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest)`: nil client → `mcp.NewToolResultError("no cluster client")`; version gate `c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0})`; names-only path → `c.ListIndices(ctx, index)` then `extractIndexNames`-equivalent (now on `[]string` — see Step 6 note); detail-with-index → `c.IndexDetail(ctx, index)`; default path → `listIndices` helper below.
  - `listIndices(ctx, c, index) ([]byte, bool, error)`: `c.ListIndices`; on `*client.Error` with `Status == http.StatusForbidden` fall back to `c.ResolveIndex(ctx, pattern)` and build the `[{"index":name}]` array via `formatJSON`; isFallback → true.
  - `Register(s *server.MCPServer, c *client.Client)` exported, calls `s.AddTool(toolListIndex(), ...)` with the handler closure.
  - Keep `toolNameListIndex`, `toolListIndex`, `formatJSON`, the fallback note text verbatim.

- [ ] **Step 6: Fix `testhelpers_test.go` and `listindex_test.go`**: `opensearchConfigFor(url string) client.Config` (build `client.Config{URL: []string{url}, SSLVerify: false, Timeout: 5 * time.Second}` — no `config` import); `fakeCluster.client` calls `client.New(cfg)` (one arg); `call(t, client, args)` passes the client directly. Note: the names-only path now works on `[]string` from `ListIndices` — `extractIndexNames` on a raw body is gone; the output must stay `Indices:\n["alpha","beta"]` (the test pins it).

- [ ] **Step 7: Run tools tests to verify they pass**

  Run: `go test ./internal/tools/ -v`
  Expected: PASS — all existing behaviour tests (names-only, detail, 403 fallback note once, schema parity, version gate, nil client) still pin the contract.

- [ ] **Step 7b: Pin `Register`'s call site** — add `TestRegisterAddsListIndexTool` in `internal/tools/listindex_test.go`: build `mcpgo.NewMCPServer("test", "dev")`, call `Register(s, fc.client(t))`, then assert `s.ListTools()` (exported, mcp-go v1.5.0 `server/server.go:1213`, returns `map[string]*ServerTool`) has exactly one entry named `ListIndexTool`. This is the only test that proves `Register` wires the tool into a server — the spec's "one call site" contract.

- [ ] **Step 8: Run the new test to verify it passes**

  Run: `go test ./internal/tools/ -run TestRegister -v`
  Expected: PASS.

- [ ] **Step 9: Commit**

  ```bash
  git add internal/client/ internal/tools/
  git commit -m "feat(client,tools): SDK domain wrappers and version probe; tools.Register"
  ```

### Task 4: `internal/metrics` singleton — handler + hooks

**Files:**
- Create: `internal/metrics/metrics.go` (replaces the unused stub the spec mentions; the folder does not exist in the tree — create it)
- Create: `internal/metrics/metrics_test.go`
- Delete: `internal/mcpserver/hooks/` (whole directory: `hooks.go`, `logs.go`, `metrics.go`) — the hook logic moves into `internal/metrics` in this task

**Interfaces:**
- Consumes: `github.com/VictoriaMetrics/metrics` (`NewSet`, `Set.WritePrometheus`, `WriteProcessMetrics`); mcp-go `server.Hooks` + `mcp` request types.
- Produces: `metrics.Handler() http.Handler`; `metrics.Hooks() *mcpgo.Hooks`; test-only `metrics.resetSet()` (swaps the package set — needed because the set is a singleton; see spec Test strategy).

- [ ] **Step 1: Write the failing tests** in `internal/metrics/metrics_test.go`:

  ```go
  // TestHandlerServesHookCounters: resetSet; fire the hooks the way mcp-go does
  //   (call the Initialize hook with an InitializeRequest carrying clientInfo);
  //   GET metrics.Handler() → body contains
  //   `mcp_opensearch_initialize_total{client_name="test",client_version="1.0"} 1`.
  // TestHandlerIncludesProcessMetrics: body contains `process_` metrics.
  // TestHooksCounterNamesUnchanged: after firing each hook, the body contains
  //   each counter name: list_tools, call_tool, error, get_prompt, read_resource,
  //   list_resources, list_prompts.
  ```

  The hooks are fired directly: `Hooks()` returns a `*server.Hooks` whose fields are exported slices (`OnAfterInitialize []OnAfterInitializeFunc`, verified in mcp-go v1.5.0 `server/hooks.go:165-205`), so the test calls `h.OnAfterInitialize[0](ctx, nil, &mcp.InitializeRequest{...}, nil)` — no server or transport involved.

- [ ] **Step 2: Run tests to verify they fail**

  Run: `go test ./internal/metrics/ -v`
  Expected: FAIL — package/symbols missing.

- [ ] **Step 3: Implement** `internal/metrics/metrics.go`:

  ```go
  package metrics

  var set = vm.NewSet()

  func Handler() http.Handler {
      return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
          set.WritePrometheus(w)
          vm.WriteProcessMetrics(w)
      })
  }

  func Hooks() *mcpgo.Hooks { /* counter logic from hooks/metrics.go verbatim,
      writing to the package-level set; names/labels unchanged */ }

  // resetSet swaps the package set for a fresh one so tests do not inherit
  // counters. Test-only; the package has no other mutable state.
  func resetSet() { set = vm.NewSet() }
  ```

  Copy `hooks/metrics.go`'s hook bodies into `Hooks()` unchanged (same counter names, same label formats, same `fmt.Sprintf` strings).

- [ ] **Step 4: Run tests to verify they pass**

  Run: `go test ./internal/metrics/ -v`
  Expected: PASS.

- [ ] **Step 5: Delete `internal/mcpserver/hooks/`** and verify the build:

  Run: `go build ./... && go test ./internal/metrics/ -v`
  Expected: build clean; metrics tests PASS (hooks package had no test of its own; `logs.go` was never wired; `mcpserver` still references nothing from it — the old `server.go` that called `indices.Register` is replaced in Task 5).

- [ ] **Step 6: Commit**

  ```bash
  git add internal/metrics/ internal/mcpserver/hooks/
  git commit -m "feat(metrics): package singleton with /metrics handler and mcp-go hooks"
  ```

### Task 5: Reassemble `internal/mcpserver` as `Server` with methods

**Files:**
- Modify: `internal/mcpserver/server.go` — delete `Deps`; add `Config{Transport, Host, Port}`, `Server` struct, `New`, `Run` (dispatch); `New` builds the mcp-go server (`WithToolCapabilities(false)`, `WithRecovery()`, `WithLogging()`, `WithLogger(log)`, `WithHooks(metrics.Hooks())`), registers `tools.Register(s.mcp, client)`, creates `Health`
- Modify: `internal/mcpserver/transport.go` — `serveStdio`/`serveHTTP` methods; delete `Run`, `runStdio`, `runHTTP`, `startDiscovery`, the `config` import
- Keep: `internal/mcpserver/health.go` unchanged
- Modify: `internal/mcpserver/transport_test.go` — re-target at `New(cfg, log, client)` + `srv.Run(ctx)`; delete the three `startDiscovery` tests and the two discovery-failure tests (discovery is dead, spec Decision 4); add `TestRunCancelledContextReturnsNil` (stdio, cancelled ctx → nil)
- Modify: `internal/mcpserver/stream_test.go` — re-target at `New` + `Run` (shutdown-with-open-stream case stays, per spec)
- Keep: `internal/mcpserver/health_test.go` unchanged

**Interfaces:**
- Consumes: `metrics.Hooks()` (Task 4 runs **before** this task — `New` wires `WithHooks(metrics.Hooks())` from day one); `tools.Register` (Task 3); `client.Client`.
- Produces: `mcpserver.New(cfg Config, log *slog.Logger, client *client.Client) *Server`; `(*Server).Run(ctx) error`; `Config{Transport, Host, Port}` — the CLI (Task 7) maps onto these.

- [ ] **Step 1: Write/rewrite the failing tests** per the Files list. The re-targeted happy-path test (`TestHTTPTransportServesMCPAndHealth`) becomes: pick a free port, `srv := New(Config{Transport: "http", Host: "127.0.0.1", Port: port}, logging.New(nil, "error", "text"), nil)`, `go srv.Run(ctx)`, poll `/health/readiness`, POST `/mcp` initialize + tools/list (assert serverInfo.name `mcp-opensearch` and exactly 1 tool), close idle connections, cancel, expect `Run` → nil. `TestHTTPTransportReportsPortConflict`: occupied port → `Run` error. `TestUnknownTransportIsAnError`: `Config{Transport: "carrier-pigeon"}` → error. `TestRunCancelledContextReturnsNil`: stdio transport, ctx already cancelled → `Run` returns nil (Listen reports cancellation; the method must swallow it). `TestHTTPTransportShutsDownWithAnOpenStream`: stream test re-targeted unchanged in shape.

- [ ] **Step 2: Run tests to verify they fail**

  Run: `go test ./internal/mcpserver/ -v`
  Expected: FAIL — `New`/`Run` signatures not yet matching (or compile errors on `Deps`).

- [ ] **Step 3: Implement** `server.go` + `transport.go` per the spec's Target design section (`internal/mcpserver` block): struct fields `cfg, log, client, mcp, health`; `New` per spec lines 128-132; `Run` dispatches `"stdio"`/`"http"`/default error (wording unchanged: `unknown transport %q: want stdio or http`); `serveStdio` = `health.SetReady(true)` then `mcpgo.NewStdioServer(s.mcp).Listen(ctx, os.Stdin, os.Stdout)`, `errors.Is(err, context.Canceled)` → nil; `serveHTTP` copies the current `runHTTP` body verbatim (bind-before-ready, `mux := health.Mux()`, `mux.Handle("/metrics", metrics.Handler())`, stateless streamable handler with `WithStreamableHTTPLogger(s.log)`, `ReadHeaderTimeout: 10 * time.Second`, no `Addr`, buffered `serveErr`, `handler.Shutdown` before `srv.Shutdown`, drain).

- [ ] **Step 4: Run tests to verify they pass**

  Run: `go test ./internal/mcpserver/ -v`
  Expected: PASS.

- [ ] **Step 5: Commit**

  ```bash
  git add internal/mcpserver/
  git commit -m "refactor(mcpserver): Server struct with methods; drop Deps and discovery"
  ```

### Task 6: stdio end-to-end pin (merged into Tasks 4 and 8)

The stdio transport is exercised in two places, so it needs no task of its own:

- `TestRunCancelledContextReturnsNil` (Task 5, Step 1): `New(Config{Transport: "stdio"}, logger, nil)` with a cancelled ctx → `Run` returns nil. This pins the cancellation contract; `Listen` itself is not testable in-process (it reads `os.Stdin`).
- The real-`os.Stdin`/`os.Stdout` round trip is pinned by `TestStdioServesToolsList` in Task 8 (child-process test, per spec Decision 5 — "the three stdio tests become child-process tests and are *stronger*").

No separate commit: the stdio coverage lands with Task 5 and Task 8.

### Task 7: Replace the CLI — stdlib `flag`, `Run(ctx, args) int`

**Files:**
- Delete: `internal/cli/root.go`, `internal/cli/execute.go`, `internal/cli/flags.go`, `internal/cli/flags_test.go`
- Create: `internal/cli/run.go` — `Run(ctx context.Context, args []string) int`, flag registration, `loadConfig`
- Modify: `cmd/mcp-opensearch/main.go` — `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` + `defer stop()` + `os.Exit(cli.Run(ctx, os.Args[1:]))`
- (No `go.mod` change here — `go mod tidy` runs in Task 9, after the child-process tests land.)

**Interfaces:**
- Consumes: `config` (Task 2), `client.New(cfg.OpenSearch)` (one arg), `logging.New/ConfigLoaded/StartupFailed`, `mcpserver.New/Run` (Task 5), `buildinfo.Version/GoVersion`, `tools.Register` count = 1 tool.
- Produces: `cli.Run(ctx, args) int` — exit codes returned directly (0/1/2), no `ExitError`/`exitCodeOf`; `loadConfig(fs *flag.FlagSet, lookup func(string) (string, bool)) (config.Config, []string, error)` — same shape as the old one minus `ExitError`.

- [ ] **Step 1: Write the failing `loadConfig` precedence tests** (in-process, `flag.NewFlagSet`): port `TestLoadConfigPrecedence` from the old `run_test.go` (file only / env beats file / flag beats env / flag beats file / host+log-format guards), `TestLoadConfigDefaultsWithoutFileOrEnv`, `TestLoadConfigMissingFileExitsTwo` (now asserts a plain error, not `*ExitError`), `TestLoadConfigReturnsEnvWarnings`. Same table data, same `configSnapshot` helper. `parseFlags` builds `flag.NewFlagSet("mcp-opensearch", flag.ContinueOnError)` + `SetOutput(io.Discard)` + the flag surface from Step 3.

- [ ] **Step 2: Run to verify they fail**

  Run: `go test ./internal/cli/ -run LoadConfig -v`
  Expected: FAIL — `Run`/`loadConfig` undefined.

- [ ] **Step 3: Implement `internal/cli/run.go`** per spec §`internal/cli`:

  - Flag surface (defaults empty string / 0 / false): `-config`, `-transport`, `-host`, `-port`, `-log-level`, `-log-format`, `-debug` (alias: implies log-level debug; explicit `-log-level` wins — same Changed-guard logic as old `flags.go`, via a `changed(map)` built from `fs.Visit`), `-version` (prints `mcp-opensearch <version> (<go version>)` to stdout, returns 0), hidden legacy `-mode`/`-profile` (plain names, registered, never printed; when set → one stderr warning `this setting belongs to a feature that is not ported; it is ignored`).
  - `Parse` error or `fs.NArg() > 0` → one line on stderr (`mcp-opensearch: <err>`), return 2. `fs.Lookup("version")` seen → print version line, return 0. (Order: parse → version → positional check, so `-version` wins over a stray arg? No — spec says stray positional is a usage error; check `NArg` first, then version. Keep: parse error → 2; `NArg() > 0` → 2; version → 0.)
  - `loadConfig`: `config.Defaults()` → file (`config.Load` if `-config` set) → `config.ApplyEnvStrict` → flags via `fs.Visit` (changed-flag-overwrites, unset-flag-never-clobbers; `-debug` alias logic as above). File/env/validate errors → usage (2) — but `loadConfig` itself returns plain errors; `Run` maps them to 2.
  - `Run` body: loadConfig → `logging.New(os.Stderr, cfg.Server.LogLevel, cfg.Server.LogFormat)` → env warnings via `log.Warn` **before** `cfg.Validate()` → `client.New(cfg.OpenSearch)` (failure → `logging.StartupFailed`, return 1; `defer client.Close()`) → `logging.ConfigLoaded(log, cfg.Server.Transport, 1, 0)` → `mcpserver.New(mcpserver.Config{Transport, Host, Port}, log, client)` → `srv.Run(ctx)`: error → `logging.StartupFailed` + return 1; nil → return 0.

- [ ] **Step 4: Run to verify they pass**

  Run: `go test ./internal/cli/ -run LoadConfig -v`
  Expected: PASS.

- [ ] **Step 5: Rewrite `cmd/mcp-opensearch/main.go`** per spec §`cmd/mcp-opensearch/main.go`.

- [ ] **Step 6: Delete the old CLI files** (`root.go`, `execute.go`, `flags.go`, `flags_test.go`, `run_test.go`, `execute_test.go` — the last two are replaced by Task 8) and verify the build:

  Run: `go build ./...`
  Expected: build clean (the cli package's old tests are gone; Task 8 adds the new ones).

- [ ] **Step 7: Commit**

  ```bash
  git add internal/cli/ cmd/mcp-opensearch/
  git commit -m "refactor(cli): stdlib flag, Run(ctx,args) int, signals owned by main"
  ```

### Task 8: CLI tests as exec'd child processes

**Files:**
- Create: `internal/cli/run_test.go` (rewritten: `TestMain` builds the binary once into a temp dir; exec-based assertions; the `loadConfig` precedence tests from Task 7 stay in-process)
- Delete: `internal/cli/execute_test.go` (already deleted in Task 7)

**Interfaces:**
- Consumes: the built binary (`go build -o <tmp>/mcp-opensearch ./cmd/mcp-opensearch`), `cli.Run`'s exit-code contract.
- Produces: nothing further — this is the final test surface for the CLI.

- [ ] **Step 1: Write `TestMain` + the exec harness**:

  ```go
  var binPath string

  func TestMain(m *testing.M) {
      dir, err := os.MkdirTemp("", "mcp-opensearch-cli")
      if err != nil { ... }
      defer os.RemoveAll(dir)
      binPath = filepath.Join(dir, "mcp-opensearch")
      out, err := exec.Command("go", "build", "-o", binPath, "./cmd/mcp-opensearch").CombinedOutput()
      if err != nil { fmt.Fprintln(os.Stderr, string(out)); os.Exit(1) }
      os.Exit(m.Run())
  }

  // runChild runs the binary with args, env and stdin; returns exit code,
  // stdout, stderr. Env is explicit (never os.Environ) so a developer machine's
  // OPENSEARCH_*/MCP_* exports cannot change the outcome.
  func runChild(t *testing.T, env map[string]string, stdin string, args ...string) (int, string, string)
  ```

- [ ] **Step 2: Port the behaviour tests to child-process form** (each asserts exit code + real stdout/stderr):

  - `TestVersionPrintsBuildVersion`: `-version` → exit 0, stdout exactly `mcp-opensearch <buildinfo.Version> (<runtime.Version()>)` + newline.
  - `TestUnknownFlagExitsTwo`: `-nope` → exit 2, stderr one line naming the flag, stdout empty.
  - `TestStrayArgumentExitsTwo`: `extra` → exit 2, stderr names the argument.
  - `TestValidationErrorExitsTwo`: no URL → exit 2, stderr names `opensearch.url`, stdout empty.
  - `TestWarningsPrecedeValidation`: env `OPENSEARCH_MODE=multi`, no URL → exit 2, stderr contains `OPENSEARCH_MODE` before `opensearch.url`.
  - `TestInvalidLevelStillWarnsThenExitsTwo`: `-log-level verbose` + `OPENSEARCH_MODE=multi` → exit 2, both the warning and `log_level` error present.
  - `TestLogLevelErrorSilencesWarnings`: `-log-level error` + `OPENSEARCH_MODE=multi` + `OPENSEARCH_URL=https://localhost:9200` → exit 0, stderr has no `OPENSEARCH_MODE`.
  - `TestClientConstructionFailure`: `OPENSEARCH_CA_CERT_PATH=<missing>` + URL → exit 1, stderr names `opensearch.ca_cert_path`, stdout empty.
  - `TestStdioServesToolsList`: stdin `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + URL → exit 0, stdout is exactly one JSON-RPC frame with one tool (parse the frame; assert `result.tools` length 1). This is the stronger form the spec asks for: real `os.Stdin`/`os.Stdout`.
  - `TestLegacyFlagsAcceptedAndWarned`: `-mode solo` + URL → exit 0 (accepted, ignored), stderr contains the not-ported warning naming `mode`; tools/list still answers on stdin.
  - `TestFlagSurface`: for each of `-config -transport -host -port -log-level -log-format -debug -version` — pass it with a plausible value against a closed-port URL, assert the binary does **not** exit 2 with "not defined" (a wrong exit for another reason is fine; the flag must parse).
  - `TestLegacyKeyAcceptedServerStarts` (spec Decision 4): `OPENSEARCH_DISCOVER_NODES=true` + closed-port URL + stdin tools/list → exit 0, tools/list answers (discovery is dead; the key is accepted).
  - `TestShutdownBySignalExitsZero`: http transport on a free port; send SIGTERM to the child; expect exit 0 (normal shutdown path). Use `exec.CommandContext` with a context cancelled after readiness, or `cmd.Process.Signal(syscall.SIGTERM)`.

- [ ] **Step 3: Run the suite**

  Run: `go test ./internal/cli/ -v`
  Expected: PASS (all child-process tests; the in-process `loadConfig` precedence tests from Task 7 also run here).

- [ ] **Step 4: Commit**

  ```bash
  git add internal/cli/
  git commit -m "test(cli): exec child-process tests for flags, exit codes and stdio"
  ```

### Task 9: End-to-end metrics + cleanup

**Files:**
- Modify: `internal/mcpserver/transport_test.go` — add the end-to-end metrics assertion (spec Test strategy): after `initialize` + `tools/list` over `/mcp`, `GET /metrics` on the same port contains `mcp_opensearch_initialize_total` and `mcp_opensearch_list_tools_total`. Reset the package set first (`metrics.resetSet()` — exported for tests or use the test-only setter the spec mentions; keep it unexported and call it from the mcpserver test via an exported `metrics.ResetForTest()` if needed — choose the smallest: export `ResetForTest`).
- Modify: `go.mod`/`go.sum` — `go mod tidy` (drops cobra, fang, pflag, charmbracelet/x/term and their transitive deps).

**Interfaces:**
- Consumes: Tasks 4-8.
- Produces: nothing — final slice state.

- [ ] **Step 1: Add the end-to-end metrics test** per the Files note.

- [ ] **Step 2: Run**

  Run: `go test ./internal/mcpserver/ -run Metrics -v && go test ./internal/cli/ -v && go test ./...`
  Expected: PASS everywhere.

- [ ] **Step 3: `go mod tidy`** and verify nothing else broke:

  Run: `go mod tidy && go build ./... && go test ./...`
  Expected: build clean, all tests PASS; `go.mod` no longer lists cobra/fang/pflag/term.

- [ ] **Step 4: Commit**

  ```bash
  git add go.mod go.sum internal/mcpserver/transport_test.go
  git commit -m "test(mcpserver): metrics end-to-end on the main listener; drop cobra/fang deps"
  ```

---

## Self-review notes

- Spec coverage: every spec section maps to a task — mcpserver (§Target design → Task 5), metrics (Task 4), CLI (Task 7), main.go (Task 7), tools/client completion (Task 3), config repair (Task 2 — required by the maintainer's rulings, not in the original spec), test strategy (Tasks 3, 4, 8, 9), global constraints (header + per-task).
- Order rationale: config repair first because `config` is imported by `cli` and `mcpserver` tests and cannot compile until it mirrors the SDK client; tools/client before mcpserver because `New` calls `tools.Register`; metrics (Task 4) before mcpserver (Task 5) because `New` wires `WithHooks(metrics.Hooks())` and `serveHTTP` mounts `metrics.Handler()` — no temporary omission; CLI last before the test rewrite because it consumes `mcpserver.New`.
- The spec's hidden-flag mechanism (non-printable rune prefix) is corrected by maintainer ruling 3 — verified `flag.PrintDefaults` prints non-printable names; the plan achieves the same goal via `SetOutput(io.Discard)` + own error printing.
- `internal/metrics` did not exist in the tree (the spec's "unused stub" refers to a deleted file); Task 4 creates it.
# Config Surface Simplification + Registration-Time Version Gating — Design (Slice B+C)

Date: 2026-12-21. Status: awaiting maintainer approval.

Supersedes: roadmap entry "config-file-wins-over-env for ALL TOML keys" (old slice B) — the maintainer ruling of 2026-12-21 replaces the precedence design with full removal of the env layer.

## Intent

Two parity-roadmap decisions combined into one slice.

**B — config surface.** Maintainer ruling: remove the entire environment-variable
configuration layer and every CLI flag except `--config` (path to the TOML file).
Rationale: the Go TOML config already covers every `Config` field; env was a redundant
second source built for Python-era compatibility, and two sources mean precedence
complexity nobody needs. Accepted consequence: Python-era env keys (`OPENSEARCH_URL`,
`MCP_TRANSPORT`, …) are silently ignored; a deployment that sets only env fails at
`Validate()` with `opensearch.url is required` — the error naming the missing key is the
only migration signal. No deprecation warner (full-removal ruling).

**C — version gating.** Maintainer chose option (a): add Python's list-time version gate
(probe the cluster version at startup; drop tools whose minimum version exceeds the probe
from registration) AND keep the per-call `CheckVersion`. Effect: `tools/list` honestly
reflects the connected cluster (an agent on a 2.x cluster never sees search_relevance /
agentic_memory tools it cannot run); per-call checks stay as cheap defense. Go's version
probe is client-cached (`version.go:109-133`: one `GET /` per client lifetime), so
runtime version drift is NOT detected — pre-existing documented design, unchanged here.

## Goals

1. Config = defaults → TOML file (`--config`) → `Validate`. Zero env reads anywhere in
   the module (verified today: `os.Getenv`/`os.Environ` occur only inside
   `internal/config` — none outside).
2. CLI flag set = `--config` + `--version` — `--version` RESTORED by maintainer ruling
   2026-12-21 (behavior unchanged: prints `mcp-opensearch <version> (<go version>)` and
   exits 0 — run.go:54-57). The flag package's automatic `-h/--help` remains (it is not a
   config flag). Removed per the removal ruling: `--transport`, `--host`, `--port`,
   `--log-level`, `--debug`, and the legacy hidden `--mode`/`--profile` (maintainer
   ruling 2026-12-21 — resolved, see below).
3. Test harnesses (cli child-process tests, e2e server container) configure the server via
   a TOML file, not env/flags.
4. Startup version probe (fail-open) feeds a registration-time gate; per-call
   `CheckVersion` in handlers is unchanged.
5. `ToolSpec.MinVersion` becomes registry data lifted from handler literals, pinned by an
   internal table test.
6. Fold in slice A's parked doc fix: `tests/README.md` + `tests/e2e/README.md`
   "all four populated categories" wording (parked Minor, ruled: fold into the next
   doc-touching slice).

## Non-goals

- No env replacement of any kind (no deprecation warner, no partial env reader).
- No new CLI flags (`--url` etc.) — TOML is the only configuration path.
- `max_version` gating — no Go tool declares one; Python's `is_tool_compatible` checks
  both bounds, the Go gate checks min only (YAGNI).
- Runtime version-drift detection — the client probe cache is pre-existing design
  (`version.go:101-108`); out of scope.
- Python's YAML config format — Go keeps TOML.

## Design

### B.1 Config chain (`internal/cli/run.go`)

Current: `Defaults → config.Load(path) → config.ApplyEnvStrict → applyFlags(changed)`.
New: `Defaults → config.Load(path)` (when `--config` given) `→ Validate`.

- `registerFlags` keeps `--config` and `--version` (restored per ruling; behavior
  unchanged — the `changed["version"]` print-and-exit-0 path in Run stays). The
  `--version` check must REMAIN BEFORE loadConfig/Validate and win over everything else
  (maintainer clarification 2026-12-21): `--version` never starts the app and never loads
  or validates the config — with `--config` present (valid, missing, or malformed) it still
  just prints the version and exits 0.
- Keep `changedFlags` (the `--version` check depends on it); delete `applyFlags`, the env
  pass, and the env warning plumbing.
- Legacy hidden `--mode`/`--profile` are REMOVED (maintainer ruling 2026-12-21): the
  warning loop (run.go:61-68), the `hiddenFlags` map, the `printUsage` filter, and the
  registrations all die. Slice D (multi-cluster) will reintroduce a mode setting as a real
  feature (TOML key) when it lands — not an ignored shim.
- No `--config` → defaults; `Validate` fails naming the missing required key
  (`opensearch.url is required`). Bare execution is a usage error — intended.

### B.2 Removals (`internal/config`)

- Delete `env.go` entirely: `ApplyEnv`, `ApplyEnvStrict`, `applyAll`, `envBindings`,
  `envAllowWrite`/`envAllowWriteAlias`, the removed-prefix warning machinery, and
  `splitList`/`parseCategories` if they have no non-env callers (verify at implementation;
  the TOML path decodes via go-toml in tomlutil, so none are expected).
- Delete `env_test.go` wholesale.
- Keep: `Config` struct (no field changes in B), `toml.go` (Defaults/Load), `tomlutil`,
  `validate.go` (all checks unchanged — the URL-required error becomes the migration signal).
- Grep at implementation time: no references to deleted symbols remain anywhere.

### B.3 Harness rework

- `tests/e2e/e2e_test.go` SetupSuite: the server container currently receives env
  `OPENSEARCH_URL`/`MCP_TRANSPORT`/`MCP_HOST`/`MCP_PORT` (e2e_test.go:77-80). Replace with:
  the harness writes a server TOML to a temp dir (`opensearch.url = ["http://opensearch:9200"]`
  — the URL field is `[]string`, so the array spelling; `server.transport = "http"`,
  `server.host = "0.0.0.0"`, `server.port = 9200`, `tools.enabled_categories` = the four
  populated categories for the 43-tool assertion), injects it via testcontainers
  `WithFiles(ContainerFile{...})` (testcontainers-go v0.45.0 copies after create, before
  start — lifecycle.go:143-145, race-free), and passes `WithCmd(["--config", "<container path>"])`
  (the Dockerfile ENTRYPOINT is the binary, so args flow to it). Delete the server container's
  `WithEnv`. The OpenSearch container's env is untouched (that config belongs to the
  OpenSearch image).
- `internal/cli/run_test.go`: `runChild` currently passes an env map plus flags. Rework:
  children get a TOML temp file + `--config`; flag-based cases (transport/host/port/
  log-level) become TOML keys; the `--version` test STAYS (flag restored per ruling) and
  `TestFlagSurface` keeps its version entry. NEW test pins the precedence: `--version`
  together with `--config <missing path>` → exit 0, version printed, NO config error
  surfaces (maintainer clarification 2026-12-21). The legacy-flags test
  (`TestLegacyFlagsAcceptedAndWarned`) is deleted with the flags (ruling: remove).
- `internal/mcpserver/transport_test.go`: calls `mcpserver.New(Config{...}, log, nil)`
  directly — no env/flags involved; unaffected by B (C adds a Config field; zero value =
  gate skipped).
- Dockerfile: has no ENV instructions today; unchanged. README deployment examples move
  to TOML + `--config`.

### B.4 Docs

- README config section: TOML only + `--config`; delete the env-name table, the
  `OPENSEARCH_ALLOW_WRITE` alias docs, and the flags table.
- Fold the parked item: `tests/README.md:20-22` and `tests/e2e/README.md:7-10` —
  "all four populated categories" → "all categories needed for the full catalog".
- Amendment pointers (working agreement: fix the spec first — older specs document the
  config surface this slice removes as live contracts; all four get a one-line pointer,
  matching the existing `> **Superseded …**` marker convention):
  - `docs/superpowers/specs/2026-11-23-webserver-design.md` — its Intent promises "the same
    flag surface, precedence and exit-code contract", and it pins the `loadConfig(fs, lookup)`
    seam; both die with B.1. (It already carries one Superseded marker for package layout.)
  - `docs/superpowers/specs/2026-12-14-e2e-testcontainers-design.md` — specifies the server
    container configured via `WithEnv({"OPENSEARCH_URL": …})` (lines 83-84), replaced by
    B.3's TOML + `--config`.
  - `docs/superpowers/specs/2026-12-19-tools-agenticmemory-design.md` — the
    `OPENSEARCH_MEMORY_CONTAINER_ID` env binding (TOML `[tools.agentic_memory]
    memory_container_id` remains) gets a one-line amendment pointer.
  - `docs/superpowers/specs/2026-12-20-tools-filtering-design.md` — §7's env bindings
    (`OPENSEARCH_SETTINGS_ALLOW_WRITE*`, `OPENSEARCH_ENABLED_*`, …) get a one-line
    amendment pointer: env layer removed by this slice; TOML keys remain.

### C.1 Probe (`internal/cli/run.go`)

After `client.New`: `v, err := c.ClusterVersion(ctx)`.
Success → info log with the version (Python parity: "Connected OpenSearch version"); failure →
warn `could not determine OpenSearch version; version gating is skipped for this connection`
(Python parity message) and pass nil. The result flows as a new `mcpserver.Config` field
`Version *client.Version` (nil = skip gating) → `tools.Register`.

The probe lives in run.go, NOT in `mcpserver.New`: transport_test constructs `New` with a
nil client — a probe inside `New` would break it; in run.go the nil-client path is never probed.

**Timeout semantics (maintainer ruling 2026-12-21)**: the probe runs on Run's ctx with the
client's configured request timeout (`opensearch.timeout`, default 30s) — full parity with
Python, whose `get_tools` also blocks on its startup version probe. The earlier guarantee
that startup never depends on the cluster answering (run.go:99-100: "New makes no request,
so an unreachable cluster cannot fail or delay startup here") is deliberately retired by
this ruling: against a black-hole cluster (firewall DROP, hung TLS) startup stalls until
the timeout, then fails open. Connection-refused and DNS failures return immediately. No
separate short probe deadline — one fewer magic number.

### C.2 Gate (`internal/tools`)

- `ToolSpec` gains `MinVersion client.Version` (zero = no gate). `buildRegistry` lifts the
  min-version literals from the 43 handlers (every handler KEEPS its per-call
  `c.CheckVersion` — option (a); the registry↔handler literal duplication is pinned by an
  internal table test `TestRegistryMinVersions`).
- `applyVersionGate(specs []ToolSpec, version *client.Version) []ToolSpec` in `filter.go`,
  called from `Register` AFTER `ApplyFilters` (Python keeps version filtering outside
  `process_tool_filter`, in the get_tools loop): nil version → specs unchanged (fail-open);
  otherwise drop specs whose `MinVersion` is non-zero and `version.Less(spec.MinVersion)`
  (existing `client.Version.Less`).
- Drops are silent per tool (Python parity); Register emits ONE info summary log with the
  drop count via package-level `slog.Info` — matching the existing package-level slog
  pattern in filter.go (slog.SetDefault is never called in this module, so — like today's
  filter warnings — it goes to the default handler regardless of `log_level`; accepted).
- `Register` signature grows to
  `Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string), version *client.Version)`.
  `mcpserver.New` passes `cfg.Version`.

### C.3 Test impact

- `register_test.go`'s fake cluster answers version 2.19.0 (`newTestClient`). With the gate
  live: search_relevance (min 3.1/3.5) and agentic_memory (3.3) tools drop from registry
  tests. Resolution: bump the fake to 3.10.1 where full-catalog assertions live (matches
  the e2e stand); add dedicated gate tests pinned to the EXISTING fake version 2.19.0 (in
  [2.12, 3.1): core_tools 16 + PPLQuery present = 17 of 43 listed, search/agentic absent);
  probe failure (fake erroring on `GET /`) → all 43 listed (fail-open).
- e2e (OpenSearch 3.10.1): every tool compatible → 43 unchanged.
- transport_test: nil client + zero `Config.Version` → gate skipped → counts unchanged.

## Approaches considered

- B: (1) per-key file-wins precedence with presence tracking — the original plan; superseded
  by the removal ruling. (2) wholesale env discard when a file is present — Python's
  filter-scoped mechanic; superseded. (3) full removal of env + flags down to `--config` —
  CHOSEN (maintainer ruling 2026-12-21).
- C: (a) registration gate + keep per-call — CHOSEN (Python double-gate parity; list
  honesty). (b) per-call only — status quo; tools/list would always show the full catalog.
  (c) registration only, per-call removed — loses call-time errors and diverges from Python.

## Resolved: legacy `--mode`/`--profile` — REMOVE (maintainer ruling 2026-12-21)

The two hidden compatibility shims (Python counterparts: `--mode` ← `OPENSEARCH_MODE`
single|multi — multi-cluster is roadmap slice D, not ported; `--profile` ←
`OPENSEARCH_PROFILE` — AWS profile, out of scope) are removed with every other flag.
Rationale: their original purpose — manifests copied from the Python server keep starting —
is moot once the env layer dies (those manifests fail `Validate` on `opensearch.url`
anyway); copied manifests hard-fail with "flag not defined" (exit 2), the same class of
failure as the ignored env keys. Slice D reintroduces a mode setting as a real feature when
multi-cluster lands.

## Risk

- B is a large deletion (env.go ~330 lines + env_test.go ~560 lines + flag machinery + two
  harness reworks). Mitigation: suite green at every commit step; the e2e container config
  path is the highest-risk piece (file copy + command args into a testcontainers stand).
- MinVersion duplication (registry ↔ handler literals): the internal table test pins the
  registry side; handler literals are pre-existing and already tested.
- Python-migration users: env silently ignored; the Validate error is the only signal.
  Accepted ruling.
- Operators with old scripts/flags: the flag package hard-fails on unknown flags
  (`--transport http` → usage error, exit 2). Inherent to the removal; includes the legacy
  `--mode`/`--profile` (removed per ruling — Python-era manifests fail Validate on the URL
  anyway, so the shims no longer served their purpose).
- Startup stall: against a black-hole cluster (firewall DROP, hung TLS) startup blocks up
  to `opensearch.timeout` (default 30s) before failing open — the pre-existing "startup
  never waits on the cluster" guarantee is retired by the maintainer's parity ruling
  (C.1). Connection-refused/DNS failures return immediately; healthy clusters respond in ms.
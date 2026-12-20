# Config Surface Removal + Version Gating Implementation Plan (Slice B+C)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove the env configuration layer and all CLI flags except `--config`/`--version`, and add Python's list-time version gate (startup probe → registration filter by min version) while keeping the per-call `CheckVersion`.

**Architecture:** B: config chain becomes `Defaults → TOML(--config) → Validate`; env.go and the flag machinery die; harnesses move to TOML files. C: `ToolSpec.MinVersion` data (lifted from handler literals) + `applyVersionGate` after `ApplyFilters` in `Register`; probe lives in run.go (fail-open); version flows `mcpserver.Config.Version → Register`.

**Tech Stack:** Go 1.27, mcp-go v1.5.0, testcontainers-go v0.45.0

**Spec:** `docs/superpowers/specs/2026-12-21-config-and-version-gating-design.md`

## Global Constraints

- Go 1.27, module `github.com/kacuragi87/go-opensearch-mcp`; full suite `go test ./...` green at EVERY commit (Docker available — e2e runs).
- Docs/comments in English (AGENTS.md).
- Dependency rule: domains never import `internal/tools`; `internal/tools` imports domains; `internal/mcpserver` imports `internal/tools`. No cycles.
- Python reference: `refs/opensearch-mcp-server-py` (symlinked into the worktree, read-only). Go libs: `~/go/pkg/mod` — do NOT search the filesystem.
- NEVER touch `git stash` — `stash@{0}` belongs to the maintainer.
- Pre-existing gofmt drift (~9 files) untouched; files you touch must be gofmt-clean.
- Implementer subagents do NOT write to comem — controller maintains memory.
- Bare error messages (no prefixes) — repo convention.
- Amendment pointers: ONE line each, existing `> **Superseded …**` marker convention; old spec bodies are dated records, NOT rewritten.
- `logging.ConfigLoaded(log, transport, 43, 0)` in run.go stays unchanged (registry-size semantics; the gate is filter-like).
- Error messages pinned by spec (Python parity): `Connected OpenSearch version: …` (info), `could not determine OpenSearch version; version gating is skipped for this connection` (warn).

## Review Focus

1. **`--version` precedence survives the rework**: with `--config` present (valid, missing, or malformed) `--version` prints and exits 0 WITHOUT loading/validating config (maintainer clarification, spec B.1). Pinned by test; reviewer checks the check stays before `loadConfig`.
2. **No env leaks**: after Task 2, `os.Getenv`/`os.LookupEnv`/`os.Environ` appear NOWHERE in non-test code (spec Goal 1). Grep check in-task + reviewer.
3. **e2e TOML equivalence**: the five old env values (URL, transport, host, port, enabled_categories) must be fully represented in the new TOML — `url` is the ARRAY spelling (`[]string`); the suite's 43-tool assertion and every tool-call test prove it.
4. **Gate arithmetic**: fake cluster 2.19.0 → exactly 17 of 43 listed (16 core_tools — including GetQueryInsightsTool 2.12.0 ≤ 2.19 and the three zero-MinVersion tools — plus PPLQueryTool 2.0.0); zero-MinVersion tools are NEVER dropped; probe failure → all 43 (fail-open).
5. **MinVersion ↔ handler-literal agreement**: the table test pins the registry side (Task 4); handler literals stay untouched (per-call CheckVersion unchanged). Reviewer spot-checks several entries against the handler files.

---

### Task 1: e2e harness → TOML + `--config`

**Files:**
- Modify: `tests/e2e/e2e_test.go` (SetupSuite server-container block, ~lines 70-90)
- Modify (only if it describes env-based config): `tests/e2e/README.md`

**Interfaces:**
- Consumes: existing `--config` flag + TOML loading (both already work at this commit — the harness change is GREEN against current code)
- Produces: a server-container config path that SURVIVES Task 2's env removal (ordering is mandatory: e2e must not go red mid-slice)

- [ ] **Step 1: Confirm the testcontainers API facts (already verified by controller, re-confirm at implementation)**

testcontainers-go v0.45.0: `WithFiles(files ...ContainerFile)` where `ContainerFile{HostFilePath string, Reader io.Reader, ContainerFilePath string, FileMode int64}` (Reader OR HostFilePath required); files are copied AFTER create, BEFORE start (lifecycle.go:143-145). `WithCmd(cmd ...string)` sets the container command — the Dockerfile has `ENTRYPOINT ["/mcp-opensearch"]` and no CMD, so WithCmd args flow to the binary.

- [ ] **Step 2: Rework the SetupSuite server-container block**

Replace the `WithEnv(map[string]string{...})` (five entries: OPENSEARCH_URL, MCP_TRANSPORT, MCP_HOST, MCP_PORT, OPENSEARCH_ENABLED_CATEGORIES) with:

1. Write the server TOML to a temp file (e.g. `os.CreateTemp(s.T().TempDir(), "mcp-config-*.toml")` or `filepath.Join(s.T().TempDir(), "config.toml")` + `os.WriteFile`), content (keys verified against the `internal/config` struct toml tags at implementation):

```toml
[opensearch]
url = ["http://opensearch:9200"]   # ARRAY spelling — URL is []string

[server]
transport = "http"
host = "0.0.0.0"
port = 9200

[tools]
enabled_categories = ["core_tools", "search_relevance", "agentic_memory", "observability"]
```

2. `testcontainers.WithFiles(testcontainers.ContainerFile{HostFilePath: path, ContainerFilePath: "/etc/mcp-opensearch/config.toml", FileMode: 0644})`
3. `testcontainers.WithCmd("--config", "/etc/mcp-opensearch/config.toml")`
4. Delete the `WithEnv` block. ExposedPorts/WaitStrategy/Network unchanged.
5. Keep the explanatory comment (default policy serves core_tools only; suite asserts 43 → enable all four populated categories).

- [ ] **Step 3: Run the e2e suite**

Run: `go test ./tests/e2e -v`
Expected: ALL PASS (Docker available; ~60s). The 43-tool assertion and every tool-call test prove TOML equivalence.

- [ ] **Step 4: Check tests/e2e/README.md**

If it describes env-based server-container configuration, update the description to TOML + `--config` (same task — the harness change makes it stale).

- [ ] **Step 5: Commit**

```bash
git add tests/e2e/
git commit -m "test: e2e server container configured via TOML + --config

Pre-work for the env removal: WithFiles copies the config into the
container after create/before start; WithCmd args flow to the
ENTRYPOINT binary. Equivalent to the five env vars it replaces."
```

---

### Task 2: Remove the env layer + flags down to `--config`/`--version`

**Files:**
- Delete: `internal/config/env.go`, `internal/config/env_test.go`
- Modify: `internal/cli/run.go`
- Modify: `internal/cli/run_test.go`
- Sweep: stale env/precedence comments in `internal/config` (toml.go, config.go, validate.go doc comments)

**Interfaces:**
- Consumes: Task 1's TOML-based e2e harness (must land FIRST — removing env while the harness still uses it turns the suite red)
- Produces: final config surface — `Defaults → TOML(--config) → Validate`; flags `--config` + `--version` + automatic `-h`

- [ ] **Step 1: Write the RED pinning tests (`internal/cli/run_test.go`)**

- `TestEnvNoLongerRead`: `runChild(t, map[string]string{"OPENSEARCH_URL": closedPortURL(t)}, <tools/list frame>)` — no `--config`. Current code: env supplies the URL → server starts → exit 0. Expected AFTER removal: exit 2, stderr contains `opensearch.url is required`.
- `TestRemovedFlagsRejected`: `runChild(t, nil, <frame>, "--transport", "stdio")`. Current: parses → exit 0. Expected AFTER: exit 2, stderr contains `flag provided but not defined`.
- `TestVersionWinsOverConfig` (pins the maintainer clarification; PASSES before and after — a guard, not a RED): `runChild(t, nil, "", "--version", "--config", "/nonexistent.toml")` → exit 0, stdout contains `mcp-opensearch`, stderr empty of config errors.

- [ ] **Step 2: Rework the existing cli tests to TOML**

- Every `runChild` case that configured via env map (`{"OPENSEARCH_URL": …}` etc.) → write a TOML temp file and pass `--config <path>`; values map 1:1 from the old env keys to TOML keys (verify against `internal/config` struct tags).
- Flag-based configuration cases (`-transport`, `-host`, `-port`, `-log-level`, `-log-format`, `-debug`) → become TOML keys under `[server]`.
- `TestFlagSurface`: shrink the flag list to `{config, version}` (assertions unchanged in shape — every listed flag parses).
- Delete `TestLegacyFlagsAcceptedAndWarned` (flags gone per ruling).
- Keep `hermeticEnv` (harmless isolation; its stripping becomes a no-op).

- [ ] **Step 3: Run cli tests — expect the two new pins RED**

Run: `go test ./internal/cli -v -run "TestEnvNoLongerRead|TestRemovedFlagsRejected|TestVersionWinsOverConfig"`
Expected: `TestEnvNoLongerRead` FAIL (env still read → exit 0), `TestRemovedFlagsRejected` FAIL (`--transport` still parses), `TestVersionWinsOverConfig` PASS.

- [ ] **Step 4: Delete the env layer**

Delete `internal/config/env.go` (all symbols: ApplyEnv, ApplyEnvStrict, applyAll, envBindings, envBinding, setBool, splitList, parseCategories, removedWarning, removedPrefixKeys, envAllowWrite*, envRemovedPrefix — controller-verified: splitList/parseCategories have NO non-env callers) and `internal/config/env_test.go` wholesale. Grep sweep: no references to any deleted symbol remain (`grep -rn "ApplyEnv\|splitList\|parseCategories\|envBindings" internal/ cmd/`).

- [ ] **Step 5: Slim run.go**

- `registerFlags`: keep ONLY `fs.String("config", …)` and `fs.Bool("version", …)`. Delete transport/host/port/log-level/log-format/debug + hidden legacy mode/profile.
- Delete the legacy warning loop (run.go:61-68).
- Delete the `hiddenFlags` map and the `printUsage` skip-filter (no hidden flags remain — simplify printUsage to plain `fs.PrintDefaults()` or keep the loop without the skip; either is fine).
- `loadConfig`: signature becomes `loadConfig(fs *flag.FlagSet) (config.Config, error)` — delete the `lookup` parameter, the `ApplyEnvStrict` call, the `applyFlags` call, and the warnings return. Delete `applyFlags` and `changedFlags`' non-version uses (KEEP `changedFlags` — the `--version` check at run.go:54 uses it).
- Run(): the version check stays EXACTLY where it is (before loadConfig — Review Focus 1); delete the env-warnings logging path; `os.LookupEnv` reference dies.
- Sweep comments: run.go's loadConfig doc ("precedence … file, then env, then flags") and any config-package doc comments mentioning env precedence — update to the TOML-only chain.

- [ ] **Step 6: Run cli tests → GREEN, then full suite**

Run: `go test ./internal/cli -v` → all PASS (pins now assert the removed world).
Run: `go test ./...` → GREEN (e2e rides Task 1's TOML harness; transport_test builds Config directly — unaffected).
Also verify Review Focus 2: `grep -rn "os.Getenv\|os.LookupEnv\|os.Environ" internal/ cmd/ --include="*.go" | grep -v _test` → EMPTY.

- [ ] **Step 7: Commit**

```bash
git add -A internal/config internal/cli
git commit -m "feat: remove env config layer; flags reduced to --config + --version

Env dies entirely per maintainer ruling: Validate's URL error is the
only migration signal; legacy --mode/--profile shims removed with the
rest. --version keeps short-circuiting before config load (pinned by
test). Config chain: Defaults → TOML(--config) → Validate."
```

---

### Task 3: Docs — README, amendment pointers, tests-README fix

**Files:**
- Modify: `README.md` (config section, deployment examples)
- Modify: `docs/superpowers/specs/2026-11-23-webserver-design.md`, `2026-12-14-e2e-testcontainers-design.md`, `2026-12-19-tools-agenticmemory-design.md`, `2026-12-20-tools-filtering-design.md` (amendment pointers only)
- Modify: `tests/README.md`, `tests/e2e/README.md`

**Interfaces:**
- Consumes: Tasks 1-2 (README must describe the FINAL surface)
- Produces: nothing (docs)

- [ ] **Step 1: README config section**

Rewrite to TOML + `--config` + `--version` + automatic `-h`. Delete: the env-name table, the `OPENSEARCH_ALLOW_WRITE` alias docs, the flags table. Deployment examples (docker run) move from `-e` env to a mounted TOML + `--config`. Keep the Tool-filtering section untouched (Task 5 adds the version-gate note there).

- [ ] **Step 2: Amendment pointers (one line each, existing marker convention, bodies NOT rewritten)**

- `2026-11-23-webserver-design.md`: flag surface / precedence chain / exit-code contract and the `loadConfig(fs, lookup)` seam — removed by the 2026-12-21 config-and-version-gating slice (config = TOML + `--config`/`--version` only).
- `2026-12-14-e2e-testcontainers-design.md`: server container `WithEnv` configuration — replaced by TOML file via `WithFiles` + `--config`.
- `2026-12-19-tools-agenticmemory-design.md`: `OPENSEARCH_MEMORY_CONTAINER_ID` env binding — removed (TOML `[tools.agentic_memory] memory_container_id` remains).
- `2026-12-20-tools-filtering-design.md`: §7 env bindings — removed (TOML keys remain).

- [ ] **Step 3: tests-README parked fix (slice A Minor)**

`tests/README.md:20-22` + `tests/e2e/README.md:7-10`: "all four populated categories" → "all categories needed for the full catalog" (analytics adds no members; the four listed suffice for 43).

- [ ] **Step 4: Commit**

```bash
git add README.md docs/superpowers/specs/ tests/README.md tests/e2e/README.md
git commit -m "docs: config surface docs + amendment pointers + tests-README fix

README describes TOML + --config/--version only; four older specs get
one-line amendment pointers (working agreement: fix the spec first);
slice A's parked 'all four populated categories' wording folded in."
```

---

### Task 4: ToolSpec.MinVersion lift (data only)

**Files:**
- Modify: `internal/tools/toolspec.go` (add field)
- Modify: `internal/tools/register.go` (43 entries)
- Create: `internal/tools/minversion_table_test.go` (package tools — IN-package, needs buildRegistry)

**Interfaces:**
- Consumes: nothing (pure data)
- Produces: `ToolSpec.MinVersion client.Version` populated for all 43 tools, pinned by a table test — Task 5 consumes it

- [ ] **Step 1: Write the RED table test** (`internal/tools/minversion_table_test.go`, `package tools`)

`TestRegistryMinVersions`: call `buildRegistry(nil, Config{}, nil)` (closures capture nil; NewTool never invoked), then assert `MinVersion` per tool name against the EXACT table below. Also assert the three zero tools are `client.Version{}`.

**MinVersion table (43 tools — lifted verbatim from handler `CheckVersion` literals; controller-verified against Python `TOOL_REGISTRY`):**

| MinVersion | Tools |
|---|---|
| `{}` (zero — no gate; Python has no min_version either) | IndexMappingTool, SearchIndexTool, ListClustersTool |
| 1.0.0 | ListIndexTool, GetShardsTool, GetIndexInfoTool, GetIndexStatsTool, GetSegmentsTool, GetAllocationTool, GetClusterStateTool, GetNodesTool, CatNodesTool, GetNodesHotThreadsTool, GetLongRunningTasksTool, GenericOpenSearchApiTool |
| 2.0.0 | PPLQueryTool |
| 2.12.0 | GetQueryInsightsTool |
| 3.1.0 | GetQuerySetTool, CreateQuerySetTool, SampleQuerySetTool, DeleteQuerySetTool, GetExperimentTool, CreateExperimentTool, DeleteExperimentTool, GetJudgmentListTool, CreateJudgmentListTool, CreateUBIJudgmentListTool, CreateLLMJudgmentListTool, DeleteJudgmentListTool, CreateSearchConfigurationTool, GetSearchConfigurationTool, DeleteSearchConfigurationTool |
| 3.3.0 | CreateAgenticMemorySessionTool, AddAgenticMemoriesTool, GetAgenticMemoryTool, UpdateAgenticMemoryTool, DeleteAgenticMemoryByIDTool, DeleteAgenticMemoryByQueryTool, SearchAgenticMemoryTool |
| 3.5.0 | SearchQuerySetsTool, SearchSearchConfigurationsTool, SearchJudgmentsTool, SearchExperimentsTool |

(3 zero + 12 + 1 + 1 + 15 + 7 + 4 = 43.)

- [ ] **Step 2: Run — expect compile failure (RED)**

Run: `go test ./internal/tools -run TestRegistryMinVersions`
Expected: FAIL — `spec.MinVersion undefined`.

- [ ] **Step 3: Add the field + populate the table**

`toolspec.go`: add `MinVersion client.Version` with a doc comment (zero = no gate; mirrors the handler's per-call CheckVersion literal; Python registry's min_version). `register.go`: add `MinVersion: client.Version{…}` to all 43 entries per the table (mechanical; group comments preserved).

- [ ] **Step 4: Run table test → GREEN; full suite green**

Run: `go test ./internal/tools -v -run TestRegistryMinVersions` → PASS. `go test ./...` → GREEN (field unused until Task 5 — no behavior change).

- [ ] **Step 5: Commit**

```bash
git add internal/tools/toolspec.go internal/tools/register.go internal/tools/minversion_table_test.go
git commit -m "feat: ToolSpec.MinVersion lifted from handler literals (data only)

43 entries pinned by an in-package table test; the three zero tools
match Python's no-min_version trio. Gate wiring lands next."
```

---

### Task 5: Version gate wiring (probe → registration filter)

**Files:**
- Modify: `internal/tools/filter.go` (`applyVersionGate`)
- Modify: `internal/tools/register.go` (Register signature, gate call, summary log)
- Modify: `internal/mcpserver/server.go` (Config.Version + pass-through)
- Modify: `internal/cli/run.go` (startup probe)
- Modify: `internal/tools/register_test.go` (call sites, fake bumps, gate tests)
- Modify: `README.md` (version-gate note in Tool filtering)

**Interfaces:**
- Consumes: Task 4's `ToolSpec.MinVersion`
- Produces: `Register(s, c, cfg, onWriteBlocked, version *client.Version)`; `mcpserver.Config.Version *client.Version`; the live gate

- [ ] **Step 1: Write the RED gate tests (`internal/tools/register_test.go`)**

Parameterize the fake cluster's version (extend `newTestClient` or add a helper — implementer's choice; existing default fake answers 2.19.0):
- `TestVersionGateOldCluster`: fake 2.19.0, `Register(s, c, cfg{AllowWrite:true, EnabledCategories:&allCategories}, nil, &v219)` → ListTools = **exactly 17**: the 16 core_tools + PPLQueryTool; search_relevance and agentic_memory tools absent; the three zero-MinVersion tools present.
- `TestVersionGateProbeFailure`: fake erroring on `GET /`, Register with `nil` version → **43** listed (fail-open), server still serves.
- `TestVersionGateFullCatalog`: fake 3.10.1 + `&v3101` → 43 listed (happy path: every min ≤ 3.10.1).
- Bump the existing full-catalog fakes 2.19.0 → 3.10.1 and pass a version (or nil — but prefer passing `&v3101` so the happy path is exercised through the existing assertions); update every `tools.Register` call site for the 5-arg signature (`TestSearchIndexMaxSizeLimitOverride` etc. — nil version keeps gate skipped).

- [ ] **Step 2: Run — expect compile failure / RED**

Run: `go test ./internal/tools -run TestVersionGate`
Expected: FAIL (Register still 4-arg; no gate).

- [ ] **Step 3: Implement the gate**

- `filter.go`: `func applyVersionGate(specs []ToolSpec, version *client.Version) []ToolSpec` — nil version → return specs unchanged (fail-open); otherwise drop specs whose `MinVersion` is non-zero AND `version.Less(spec.MinVersion)`. Zero-MinVersion tools never drop. Unexported (tested through Register).
- `register.go`: Register gains 5th param `version *client.Version`; after `ApplyFilters`: `before := len(filtered); filtered = applyVersionGate(filtered, version); if dropped := before - len(filtered); dropped > 0 { slog.Info("version gate: dropped tools below the cluster version", "dropped", dropped, "cluster", version.String()) }` — package-level slog.Info per the filter.go warn pattern (bypasses log_level like existing warns; accepted by spec).
- `mcpserver/server.go`: `Config` gains `Version *client.Version` (server.go already imports client); `New` passes `cfg.Version` to `tools.Register`. Zero value = nil = gate skipped (transport_test unaffected).
- `run.go`: after `client.New` (before ConfigLoaded): `v, err := c.ClusterVersion(ctx)`; success → `log.Info("Connected OpenSearch version: "+v.String())`-style via the existing logger; failure → warn `could not determine OpenSearch version; version gating is skipped for this connection` + `var version *client.Version = nil`; pass into `mcpserver.Config{… Version: version}`. Probe uses the client's configured timeout (maintainer ruling: opensearch.timeout parity; black-hole stall accepted, spec C.1).
- README Tool-filtering section: one paragraph — tools whose minimum version exceeds the probed cluster version are absent from tools/list; probe failure skips gating (fail-open); per-call checks remain as defense.

- [ ] **Step 4: Run gate tests → GREEN; full suite**

Run: `go test ./internal/tools ./internal/mcpserver ./internal/cli -v` → PASS. `go test ./...` → GREEN. Review Focus 4 arithmetic: 17 = 16 core_tools + PPLQuery at fake 2.19.0.

Known consequence (reviewer note, no action): `ClusterVersion` caches failures (sticky `lastErr`) — a failed startup probe also fail-opens every per-call CheckVersion for the client's lifetime. Pre-existing client behavior; consistent fail-open per spec.

- [ ] **Step 5: Commit**

```bash
git add internal/tools internal/mcpserver internal/cli README.md
git commit -m "feat: registration-time version gate (Python list-time parity)

Startup probe (client timeout, fail-open) → applyVersionGate drops
tools whose MinVersion exceeds the cluster version; one info summary
log; per-call CheckVersion kept as defense. tools/list now reflects
the connected cluster."
```

---

## Self-Review

**1. Spec coverage:** B.1 config chain → Task 2; B.2 removals → Task 2 (env.go symbol inventory listed); B.3 harness rework → Task 1 (e2e) + Task 2 (cli); B.4 docs → Task 3 (README, four pointers, parked fix); C.1 probe → Task 5 (run.go placement, timeout ruling, fail-open); C.2 gate → Tasks 4-5 (MinVersion data, applyVersionGate, Register signature, summary log); C.3 test impact → Tasks 4-5 (table test, fake bumps, gate tests, fail-open test). Non-goals respected: no env replacement, no new flags, no max_version, no drift detection, TOML stays.

**2. Step scan:** Each step is one action with a checkable result. The 43-entry MinVersion population is data from the pinned table (not transcribed bodies). Register/gate code shapes are pinned by signatures + existing patterns.

**3. Type consistency:** `MinVersion client.Version` (Task 4 produces / Task 5 consumes); `applyVersionGate(specs []ToolSpec, *client.Version) []ToolSpec`; `Register(..., version *client.Version)` (Task 5 signature matches Task 5 call-site updates); `mcpserver.Config.Version *client.Version`; `ClusterVersion(ctx) (Version, error)` — existing.

**4. Review Focus coverage:** 1→Task 2 Step 1 pin test + Step 5 (check stays before loadConfig); 2→Task 2 Step 6 grep + reviewer; 3→Task 1 Steps 2-3 (43 assertion proves equivalence); 4→Task 5 Steps 1+4 (17-of-43 arithmetic, zero tools, fail-open); 5→Task 4 table test + reviewer spot-check.

**5. Proportion:** 5 tasks for a removal + a gate; Tasks 1-3 are B (removal + docs), 4-5 are C (data, then wiring). Comparable to the analytics slice scaled for a larger surface.

## Execution Handoff

Execution method preserved from prior slices (maintainer ruling): **subagent-driven**, strictly sequential, controller never implements, model parameter omitted. Work happens in a fresh worktree/branch (`config-version-gating`) off master.
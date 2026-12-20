# Tool Filtering & Registration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Port the Python server's tool filtering and registration system to Go: centralized registry with category→tool mapping, write policy, enabled/disabled filters, and `_meta.category` stamping.

**Architecture:** Domains export plain constructors `NewXxx(...) (mcp.Tool, mcpgo.ToolHandlerFunc)` (no aggregator dependency — avoids an import cycle). The aggregator (`internal/tools`) owns the `ToolSpec` table, the category maps, and the filter pipeline; `register.go` applies filters and calls `s.AddTool` with category stamping. The five domain `Register` functions are deleted once the central registry replaces them.

**Tech Stack:** Go 1.27, mcp-go v1.5.0, VictoriaMetrics metrics

**Spec:** `docs/superpowers/specs/2026-12-20-tools-filtering-design.md`

## Global Constraints

- Go 1.27, module `github.com/kacuragi87/go-opensearch-mcp`
- **References**: the Python implementation lives in `refs/opensearch-mcp-server-py` (read-only input; key file `src/tools/tool_filter.py`, tool registry in `src/tools/tools.py`, runtime write block in `src/tools/generic_api_tool.py`). Go module cache with all third-party libraries (mcp-go, etc.) is in `~/go/pkg/mod` (`go env GOMODCACHE`) — do NOT search the filesystem for libraries, they are there.
- **Dependency rule (AGENTS.md)**: domains (`internal/tools/*`) → toolkit/config/opensearch_client. The aggregator (`internal/tools`) and `internal/config` may import domain packages. `internal/mcpserver` may import `internal/tools`. **No cycles** — therefore domains must NOT import the `tools` package; `ToolSpec` lives in the aggregator.
- mcp-go v1.5.0: `mcp.Tool.Meta` (`*mcp.Meta`) has `AdditionalFields map[string]any` serialized as `_meta`; `server.AddTool(tool mcp.Tool, handler ToolHandlerFunc)`.
- All 43 tools have exported `ToolName` constants (e.g., `indices.ToolNameListIndex`, `core.ToolNamePPLQuery`).
- `WriteBlocked` helper exists in `internal/opensearch_client/errors.go` (line 161), returns `*Error` with message `"write_blocked: %s is a write method and allow_write is false"`.
- Metrics: `internal/metrics.Metrics.Count(name)` takes a Prometheus label string (e.g. `` `mcp_opensearch_call_tool_total{name="X",is_error="true"}` ``); the hooks package (`internal/mcpserver/hooks/metrics`) builds those strings. No promauto, no global metric vars.
- Config fields already exist in `internal/tools/config.go`: `EnabledCategories *[]string`, `DisabledCategories []string`, `EnabledTools`, `DisabledTools`, `EnabledToolsRegex`, `DisabledToolsRegex []string`, `AllowWrite bool`, `Categories map[string]Category`.
- Default config in `internal/config/toml.go` (~line 27): `Tools: tools.Config{AllowWrite: false}` — must become `AllowWrite: true` plus `EnabledCategories: &[]string{"core_tools"}`.
- Filter order (Python parity): write → enabled → disabled; disabled wins. Unknown names in filters are logged (slog warn) and ignored.
- Rejection shape: tool error result `mcp.NewToolResultError(msg), nil`, NEVER a bare Go error.

## Review Focus

1. **Write-block rejection shape**: GenericOpenSearchApiTool with `allow_write=false` and method POST/PUT/DELETE/PATCH must return `mcp.NewToolResultError(msg), nil` — `result.IsError == true`, Go error nil. A bare `(nil, err)` becomes JSON-RPC INTERNAL_ERROR and the call_tool hook records `is_error="false"` (wrong). Test in Task 5.
2. **Category stamping**: every registered tool carries `_meta.category`. Test in Task 5: register with all categories, assert a sample tool from each category has `Meta.AdditionalFields["category"]` set.
3. **Filter order**: a tool exempted by `allow_write_categories` survives the write filter but is still removed by a later disabled filter. Test in Task 1 (pure filter unit).
4. **Default visible tools**: zero-value `tools.Config{}` must NOT be confused with `config.Default()`. The registry test with an explicit `AllowWrite:true, EnabledCategories:[core_tools]` config shows exactly 16 tools. Test in Task 5.
5. **Lenient unknown names**: `enabled_tools=["NonexistentTool"]` logs and ignores; core_tools still visible. Test in Task 1.

---

### Task 1: ToolSpec type, filter pipeline, and complete category maps

**Files:**
- Create: `internal/tools/toolspec.go`
- Create: `internal/tools/filter.go`
- Test: `internal/tools/filter_test.go`

**Interfaces:**
- Consumes: nothing (foundation)
- Produces: `tools.ToolSpec` struct; `tools.ApplyFilters(specs []ToolSpec, cfg Config) []ToolSpec`; `builtinCategoryTools map[string][]string` (complete, all 43 names); `CategoryOf(name string) string` helper if needed by Task 5

- [ ] **Step 1: Define ToolSpec in `internal/tools/toolspec.go`**

```go
package tools

import (
    mcp "github.com/mark3labs/mcp-go/mcp"
    mcpgo "github.com/mark3labs/mcp-go/server"
)

// ToolSpec is a tool declaration for the central registry. It lives in the
// aggregator package: domains must not import this package (import cycle), so
// domains export constructors returning (mcp.Tool, mcpgo.ToolHandlerFunc) and
// the aggregator wraps them here with name/category/write metadata.
type ToolSpec struct {
    Name        string
    Category    string
    WriteOnly   bool
    BypassWrite bool
    NewTool     func() (mcp.Tool, mcpgo.ToolHandlerFunc)
}
```

- [ ] **Step 2: Write the failing filter tests in `internal/tools/filter_test.go`**

Table-driven tests for `ApplyFilters` using synthetic specs (no server needed):
- `TestWriteFilterRemovesWriteOnlyTools`: specs {ReadTool(writeOnly=false), WriteTool(writeOnly=true), BypassTool(writeOnly=true,bypass=true)}; `AllowWrite:false` → ReadTool + BypassTool survive, WriteTool removed.
- `TestWriteFilterExemptCategories`: same specs; `AllowWrite:false`, `AllowWriteCategories:["exempt"]` where the exempt category maps to WriteTool's name via `Categories` → WriteTool survives. (Covers Review Focus 3.)
- `TestEnabledFilterUnion`: enabled_tools + enabled_categories + enabled_tools_regex each individually keep a tool; union semantics.
- `TestDisabledWinsOverEnabled`: tool in both enabled and disabled lists → removed.
- `TestUnknownNamesIgnored`: `EnabledTools:["NonexistentTool"]` → no panic, other tools unaffected, a warn is logged (covers Review Focus 5).
- `TestFilterOrder`: write filter runs before enabled before disabled (a write-only tool in an allow_write_exempt category but also in disabled_categories → removed).

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./internal/tools -run TestWriteFilter -v`
Expected: FAIL (`undefined: ApplyFilters`)

- [ ] **Step 4: Implement the filter pipeline in `internal/tools/filter.go`**

`ApplyFilters(specs, cfg)` runs, in order: write filter (if `!cfg.AllowWrite`), enabled filter (if any enabled source set), disabled filter (if any disabled source set). Matching is case-insensitive on tool name (Python lowercases). Regex patterns compile with Go `regexp`; an invalid pattern is logged and skipped (config validation already rejects them at startup, but be defensive). Unknown names (filter entries matching no spec) are logged via `slog.Warn` and ignored — never an error.

Category membership resolves through `builtinCategoryTools` merged with `cfg.Categories` (user categories), so `allow_write_categories` and enabled/disabled categories may name built-in OR user-defined categories (ruling: both, Python parity).

- [ ] **Step 5: Define the COMPLETE `builtinCategoryTools` map in `internal/tools/filter.go`**

All 43 tool names, using the exact strings of the domain `ToolName` constants (verify each against `internal/tools/*/register.go` / tool files):
- `core_tools` (16): ListIndexTool, IndexMappingTool, SearchIndexTool, GetShardsTool, GetIndexInfoTool, GetIndexStatsTool, GetSegmentsTool, GetAllocationTool, GetClusterStateTool, GetNodesTool, CatNodesTool, GetNodesHotThreadsTool, GetLongRunningTasksTool, GetQueryInsightsTool, ListClustersTool, GenericOpenSearchApiTool
- `search_relevance` (19): GetQuerySetTool, CreateQuerySetTool, SampleQuerySetTool, DeleteQuerySetTool, GetExperimentTool, CreateExperimentTool, DeleteExperimentTool, GetJudgmentListTool, CreateJudgmentListTool, CreateUBIJudgmentListTool, CreateLLMJudgmentListTool, DeleteJudgmentListTool, CreateSearchConfigurationTool, GetSearchConfigurationTool, DeleteSearchConfigurationTool, SearchQuerySetsTool, SearchSearchConfigurationsTool, SearchJudgmentsTool, SearchExperimentsTool
- `agentic_memory` (7): CreateAgenticMemorySessionTool, AddAgenticMemoriesTool, GetAgenticMemoryTool, UpdateAgenticMemoryTool, DeleteAgenticMemoryByIDTool, DeleteAgenticMemoryByQueryTool, SearchAgenticMemoryTool
- `observability` (1): PPLQueryTool
- `skills` (0), `analytics` (0): empty (LogPatternAnalysisTool not ported)

- [ ] **Step 6: Add a coverage test**

`TestCategoryMapsCoverAllTools`: every name in `builtinCategoryTools` (excluding empty skills/analytics) appears exactly once across categories, and the total is 43. Cross-check against the domain ToolName constants by importing them in the test (test package may import domains).

- [ ] **Step 7: Run tests**

Run: `go test ./internal/tools -v`
Expected: PASS (filter tests + coverage test). Existing `register_test.go` still passes (nothing consumed yet).

- [ ] **Step 8: Commit**

```bash
git add internal/tools/toolspec.go internal/tools/filter.go internal/tools/filter_test.go
git commit -m "feat: ToolSpec type, filter pipeline, complete category maps"
```

---

### Task 2: Config defaults, AllowWriteCategories, validation

**Files:**
- Modify: `internal/tools/config.go` (add `AllowWriteCategories []string` toml:"allow_write_categories")
- Modify: `internal/config/toml.go` (defaults: `AllowWrite: true`, `EnabledCategories: &[]string{"core_tools"}`)
- Modify: `internal/config/env.go` (add `OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES` binding; remove it from the removed-keys list)
- Modify: `internal/config/validate.go` (`builtinCategories()` → core_tools, search_relevance, agentic_memory, observability, skills, analytics; drop monitoring)
- Test: `internal/config/toml_test.go`, `internal/config/env_test.go`, `internal/config/validate_test.go`

**Interfaces:**
- Consumes: nothing (independent of Tasks 1, 3, 4 — can run in parallel)
- Produces: `Config.Tools.AllowWriteCategories`; new defaults; updated reserved-category list

- [ ] **Step 1: Update the failing default tests**

`internal/config/toml_test.go`: the test asserting `AllowWrite` defaults false (and the "allow_write must default to false" case) must flip to true; add an assertion that default `EnabledCategories` is `&["core_tools"]`. `env_test.go`: `OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES` now parses into `Tools.AllowWriteCategories` (move from the removed/forbidden expectations into the applied-bindings expectations — note `TestEnvBindingNamesAreExactlyTheSpecSet` already lists this key as allowed, so only the removed-keys entry goes away).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config -v -run "Default|AllowWrite"`
Expected: FAIL

- [ ] **Step 3: Implement config changes**

- `config.go`: add `AllowWriteCategories []string \`toml:"allow_write_categories"\`` next to `AllowWrite`.
- `toml.go` defaults: `Tools: tools.Config{AllowWrite: true, EnabledCategories: &[]string{"core_tools"}}` (build the slice once; pointer semantics per the existing comment).
- `env.go`: add binding `{key: "OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES", apply: splitList into c.Tools.AllowWriteCategories}`; delete the `remove: true` entry for that key and its "write policy is global" comment.
- `validate.go`: `builtinCategories()` returns `{"core_tools", "search_relevance", "agentic_memory", "observability", "skills", "analytics"}`.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/config -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/tools/config.go internal/config/
git commit -m "feat: allow_write defaults true, allow_write_categories config, Python category names"
```

---

### Task 3: Domain constructors — indices + cluster (15 tools)

**Files:**
- Modify: `internal/tools/indices/register.go` → rename to `internal/tools/indices/constructors.go`; export 15 constructors; KEEP the old `Register` for now (deleted in Task 5)
- Modify: `internal/tools/cluster/register.go` → same treatment, 7 constructors
- Test: `internal/tools/indices/listindex_test.go` (setup helper), new `constructors_test.go` per domain if useful

**Interfaces:**
- Consumes: nothing from Task 1 (constructors do NOT reference tools.ToolSpec — cycle avoidance)
- Produces: `indices.NewListIndex(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc)` and 7 more; `cluster.NewGetClusterState(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc)` and 6 more

**Pattern (apply uniformly, shown once):**

```go
// indices/listindex.go (or constructors.go)
func NewListIndex(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
    tool := toolListIndex() // existing unexported builder
    handler := func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        return toolListIndexHandler(ctx, c, cfg, tcr) // existing handler
    }
    return tool, handler
}
```

- [ ] **Step 1: Add the 8 indices constructors**

`NewListIndex`, `NewIndexMapping`, `NewSearchIndex`, `NewGetShards`, `NewGetIndexInfo`, `NewGetIndexStats`, `NewGetSegments`, `NewGetAllocation` — each `(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc)`, wrapping the existing `toolXxx()` builder + `toolXxxHandler`. Keep `Register` unchanged.

- [ ] **Step 2: Add a constructor test**

`TestIndicesConstructors`: build each of the 8 via the constructor, assert `tool.Name == ToolNameXxx` and the handler is non-nil. (Do not register on a server — Task 5 does that.)

- [ ] **Step 3: Add the 7 cluster constructors**

`NewGetClusterState`, `NewGetNodes`, `NewCatNodes`, `NewGetNodesHotThreads`, `NewGetLongRunningTasks`, `NewGetQueryInsights`, `NewListClusters` — each `(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc)`. Keep `Register`.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/tools/indices ./internal/tools/cluster -v`
Expected: PASS (constructor tests + all existing handler tests, which still use Register)

- [ ] **Step 5: Commit**

```bash
git add internal/tools/indices internal/tools/cluster
git commit -m "feat: export indices and cluster tool constructors"
```

---

### Task 4: Domain constructors — search + core + agenticmemory (28 tools)

**Files:**
- Modify: `internal/tools/search/register.go` → constructors for 19 tools (keep Register)
- Modify: `internal/tools/core/register.go` → 2 constructors (keep Register)
- Modify: `internal/tools/agenticmemory/register.go` → 7 constructors (keep Register)
- Test: constructor tests per domain; update `internal/tools/core/register_test.go` and `internal/tools/search/testhelpers_test.go` ONLY if they break (they test Register, which stays until Task 5)

**Interfaces:**
- Consumes: nothing from Tasks 1-3
- Produces: 19 `search.NewXxx(c) (mcp.Tool, mcpgo.ToolHandlerFunc)`; `core.NewPPLQuery(c) (...)`; `core.NewGenericOpenSearchAPI(c *client.Client, allowWrite bool, onWriteBlocked func(string)) (...)`; 7 `agenticmemory.NewXxx(c, cfg Config) (...)`

**Write classification (from Python `http_methods` in refs/opensearch-mcp-server-py/src/tools/tools.py and agentic_memory/actions.py — verify each):**
- search write-only (11): CreateQuerySet(PUT), SampleQuerySet(POST), DeleteQuerySet(DELETE), CreateExperiment(PUT), DeleteExperiment(DELETE), CreateJudgmentList(PUT), CreateUBIJudgmentList(PUT), CreateLLMJudgmentList(PUT), DeleteJudgmentList(DELETE), CreateSearchConfiguration(PUT), DeleteSearchConfiguration(DELETE). The metadata flags live in the Task 5 registry table, NOT in the domain.
- search read (8): GetQuerySet, GetExperiment, GetJudgmentList, GetSearchConfiguration (GET); SearchQuerySets, SearchSearchConfigurations, SearchJudgments, SearchExperiments (GET+POST).
- core: PPLQuery — POST but Python `bypass_write_filter=True`. GenericOpenSearchApi — has GET, but runtime-blocks writes.
- agentic_memory write-only (5): CreateAgenticMemorySession(POST), AddAgenticMemories(POST), UpdateAgenticMemory(PUT), DeleteAgenticMemoryByID(DELETE), DeleteAgenticMemoryByQuery(POST). Read (2): GetAgenticMemory(GET), SearchAgenticMemory(GET).

- [ ] **Step 1: Add the 19 search constructors**

Same pattern as Task 3. Each `(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc)`. Keep `Register`.

- [ ] **Step 2: Add the 2 core constructors**

`NewPPLQuery(c)`: plain wrap.

`NewGenericOpenSearchAPI(c, allowWrite bool, onWriteBlocked func(string))`: the handler checks the `method` argument; if `!allowWrite` and method ∈ {POST, PUT, DELETE, PATCH} (uppercase compare; HEAD and GET pass), it calls `onWriteBlocked(method)` when non-nil and returns `mcp.NewToolResultError(client.WriteBlocked(method).Error()), nil` — a tool error result, NEVER a bare error (Review Focus 1). Method extraction must tolerate a missing/non-string `method` arg (default GET behaviour is in the existing handler; the write check only fires on an explicit write-method string).

- [ ] **Step 3: Add the 7 agenticmemory constructors**

Each `(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc)`. Keep `Register`.

- [ ] **Step 4: Add constructor tests**

Per domain: each constructor returns the right `tool.Name` and non-nil handler. For GenericOpenSearchAPI add two handler-level tests with a fake client: (a) `allowWrite=false`, method POST → `result.IsError == true`, Go error nil, message contains "write_blocked"; (b) `allowWrite=true`, method POST → reaches the client (fake records the request). Also HEAD with allowWrite=false is NOT blocked.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/tools/search ./internal/tools/core ./internal/tools/agenticmemory -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/tools/search internal/tools/core internal/tools/agenticmemory
git commit -m "feat: export search, core, agenticmemory constructors; GenericApi runtime write block"
```

---

### Task 5: Central registry — rewrite register.go, delete domain Registers, wire callback, update count tests

**Files:**
- Modify: `internal/tools/register.go` (rewrite: `buildRegistry` table + `ApplyFilters` + category stamping; new signature with callback)
- Delete: `Register` functions in all five domain register.go files (constructors stay)
- Modify: `internal/mcpserver/server.go` (build the write-blocked callback from the metrics set; pass to `tools.Register`)
- Modify: `internal/tools/register_test.go` (existing MaxSizeLimit test: config now needs `AllowWrite:true` or the tool must survive; add registry tests)
- Modify: `internal/cli/run_test.go` (~line 480), `internal/mcpserver/transport_test.go` (~line 106), `tests/e2e/e2e_test.go` (~line 120): configure `EnabledCategories` with all four populated categories so the 43-tool assertions still hold
- Modify: `internal/cli/run.go` (~line 116): ConfigLoaded comment — 43 is the registry size; the filtered default is 16

**Interfaces:**
- Consumes: Task 1 (`ToolSpec`, `ApplyFilters`, `builtinCategoryTools`), Tasks 3-4 (all 43 constructors), Task 2 (`AllowWriteCategories`)
- Produces: `tools.Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string))`; `mcp_opensearch_write_blocked_total{method}` counter fed by the server callback

- [ ] **Step 1: Write the failing registry tests in `internal/tools/register_test.go`**

Using an httptest fake cluster (existing pattern in this file):
- `TestRegistryDefaultFilter`: explicit config `{AllowWrite:true, EnabledCategories:&["core_tools"]}` → exactly 16 tools, all core_tools names present, none of the others (Review Focus 4).
- `TestRegistryAllCategories`: `EnabledCategories:&["core_tools","search_relevance","agentic_memory","observability"]` → 43 tools.
- `TestRegistryCategoryStamping`: in the all-categories config, assert `ListIndexTool`, `GetQuerySetTool`, `CreateAgenticMemorySessionTool`, `PPLQueryTool` each have `Meta.AdditionalFields["category"]` equal to their category (Review Focus 2).
- `TestRegistryWriteFilter`: `{AllowWrite:false, EnabledCategories:&[all four]}` → the 16 write-only tools (11 search + 5 agentic) are absent; PPLQueryTool present (bypass); GenericOpenSearchApiTool present.
- `TestRegistryAllowWriteCategoriesExempt`: `{AllowWrite:false, AllowWriteCategories:["search_relevance"], EnabledCategories:&[all]}` → search write tools present again.
- Keep `TestSearchIndexMaxSizeLimitOverride` passing (it uses a zero-value-ish cfg; with the new filter, zero-value `EnabledCategories` is nil → no enabled filter → all tools register; SearchIndex is read → survives write filter even with AllowWrite false. Verify.)

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools -run TestRegistry -v`
Expected: FAIL (old Register has no filtering)

- [ ] **Step 3: Rewrite `internal/tools/register.go`**

```go
type WriteBlockedCallback = func(method string) // or a named type; keep it simple

func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string)) {
    filtered := ApplyFilters(buildRegistry(c, cfg, onWriteBlocked), cfg)
    for _, spec := range filtered {
        tool, handler := spec.NewTool()
        if spec.Category != "" {
            if tool.Meta == nil { tool.Meta = &mcp.Meta{} }
            if tool.Meta.AdditionalFields == nil { tool.Meta.AdditionalFields = map[string]any{} }
            tool.Meta.AdditionalFields["category"] = spec.Category
        }
        s.AddTool(tool, handler)
    }
}
```

`buildRegistry` returns all 43 ToolSpecs with Name (domain ToolName constants), Category (from the maps above), WriteOnly/BypassWrite flags (search 11 + agentic 5 write-only; PPLQuery WriteOnly+BypassWrite; everything else read), and `NewTool` closures calling the domain constructors. GenericApi's closure passes `cfg.AllowWrite` and `onWriteBlocked`.

- [ ] **Step 4: Delete the five domain `Register` functions**

Remove `Register` from indices/cluster/search/core/agenticmemory register.go files (rename files to constructors.go if cleaner). Constructors remain. Fix any compile errors in domain tests that called Register (migrate those setups to constructors or to direct AddTool).

- [ ] **Step 5: Wire the callback in `internal/mcpserver/server.go`**

```go
onWriteBlocked := func(method string) {
    m.Count(fmt.Sprintf(`mcp_opensearch_write_blocked_total{method="%s"}`, sanitise(method)))
}
tools.Register(s, client, cfg.Tools, onWriteBlocked)
```

Method values are POST/PUT/DELETE/PATCH — safe label values, but sanitise anyway if a helper exists in the hooks package; otherwise interpolate directly (closed set).

- [ ] **Step 6: Update the three count-test files**

`internal/cli/run_test.go`, `internal/mcpserver/transport_test.go`, `tests/e2e/e2e_test.go`: their servers must set `EnabledCategories` to all four populated categories (and `AllowWrite` stays default true) so 43 tools still register. Update the Errorf message text if it cites the count reasoning.

- [ ] **Step 7: Update `internal/cli/run.go` ConfigLoaded comment**

Keep the 43 (registry size) but fix the comment: the default filtered set is 16 (core_tools); 43 is the catalog size.

- [ ] **Step 8: Run the full suite**

Run: `go test ./... `
Expected: PASS (e2e skips without Docker)

- [ ] **Step 9: Commit**

```bash
git add -A
git commit -m "feat: central registry with filtering, category stamping, write-block callback"
```

---

### Task 6: write_blocked metric test + docs

**Files:**
- Modify: `internal/mcpserver/hooks/metrics/metrics.go` (doc comment listing all counters incl. write_blocked_total)
- Test: `internal/mcpserver/hooks/metrics/metrics_test.go` (counter exposition), plus one registry-level test asserting the callback fires (could live in register_test.go)

**Interfaces:**
- Consumes: Task 5's callback wiring
- Produces: documented + tested `mcp_opensearch_write_blocked_total{method}`

- [ ] **Step 1: Test the counter exposition**

`m.Count(`mcp_opensearch_write_blocked_total{method="POST"}`)` appears in the handler body (same pattern as existing counter tests).

- [ ] **Step 2: Test the callback fires end-to-end**

In `internal/tools/register_test.go` (or mcpserver test): register with AllowWrite=false, call GenericOpenSearchApiTool with method POST through the registered handler, assert the tool-error result AND (via a metrics set wired into the test, or by asserting the handler path) that the rejection happened. If wiring a full metrics set into the tools test is heavy, assert at the mcpserver level instead.

- [ ] **Step 3: Document the counter in the hooks metrics package doc comment**

- [ ] **Step 4: Run tests, commit**

```bash
go test ./internal/mcpserver/... ./internal/tools -v
git add -A && git commit -m "test: write_blocked_total metric contract + docs"
```

---

### Task 7: README and documentation

**Files:**
- Modify: `README.md` (tool table: 43 catalog / 16 default; new "Tool filtering" section)
- Modify: `tests/e2e/README.md` (coverage figures if the counts changed)

- [ ] **Step 1: Update README**

Tool groups table with categories; default visible set = core_tools (16); filtering section documenting allow_write (default true), enabled/disabled tools/categories/regex, allow_write_categories, filter order, `_meta.category`.

- [ ] **Step 2: Commit**

```bash
git add README.md tests/e2e/README.md
git commit -m "docs: tool filtering and category documentation"
```

---

## Self-Review

**1. Spec coverage:** §1 ToolSpec → Task 1; §2 central registry → Task 5; §3 filter pipeline → Task 1; §4 categories → Task 1 (maps) + Task 2 (validate); §5 defaults → Task 2; §6 runtime write block → Task 4 (constructor) + Task 5 (wiring) + Task 6 (metric); §7 config changes → Task 2; §8 metrics → Task 6; test strategy → Tasks 1, 5, 6.

**2. Step scan:** Each step is one action with a check. Constructor tasks use a single shown pattern + explicit per-tool lists instead of 43 transcribed bodies.

**3. Type consistency:** `ToolSpec` defined Task 1, consumed Task 5. Constructors return `(mcp.Tool, mcpgo.ToolHandlerFunc)` everywhere (Tasks 3-4-5). Callback type `func(string)` consistent across Task 4 (constructor param), Task 5 (Register param + server wiring). `ApplyFilters` signature stable.

**4. Review Focus coverage:** 1→Task 4 step 4 + Task 5 tests; 2→Task 5 TestRegistryCategoryStamping; 3→Task 1 TestFilterOrder + TestWriteFilterExemptCategories; 4→Task 5 TestRegistryDefaultFilter; 5→Task 1 TestUnknownNamesIgnored.

**5. Proportion:** ~7 tasks; the plan is mostly tables of names and flags — the bodies live in the spec and the existing code.

**Import-cycle guard (preflight ruling):** domains never import the `tools` package. Task 3/4 constructors return `(mcp.Tool, mcpgo.ToolHandlerFunc)` only. Task 5 is the first task where the aggregator references domains — it already did (register.go), so no new edge.

## Execution Handoff

Execution method chosen by maintainer: **Subagent-driven** (fresh implementer per task, task review after each, whole-branch review at the end). Sequential — no parallel dispatches (standing maintainer ruling). Controller never implements.
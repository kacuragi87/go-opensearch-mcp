# Tool Filtering & Registration Policy — Design

## Intent

Port the Python server's tool filtering and registration system to Go: write policy (`allow_write`), category system, enabled/disabled filters (tools, categories, regex), and `_meta.category` stamping. Replace per-domain `Register` functions with an explicit central registry where each tool is declared with its category and write classification.

## Goals

1. **Default behaviour matches Python**: `allow_write=true` default; `enabled_categories=[core_tools]` default → 16 tools visible by default (indices + cluster + GenericApi).
2. **Write policy**: when `allow_write=false`, write-only tools (no GET among their HTTP methods) are removed from registration, unless exempted via `bypass_write_filter` or `allow_write_categories`.
3. **Runtime write block**: GenericOpenSearchApiTool blocks POST/PUT/DELETE/PATCH calls when `allow_write=false`.
4. **Category system**: built-in categories (Python names, Go grouping) + user-defined categories; `_meta.category` stamped on each tool.
5. **Enabled/disabled filters**: enabled_tools + enabled_categories + enabled_tools_regex (union), then disabled (disabled wins). Unknown names in filters are logged and ignored (Python `validate_tools` behaviour).
6. **Central registry**: `internal/tools/register.go` becomes the single source of truth — explicit category→tool mapping, no per-domain Register functions.

## Non-goals

- YAML config file filtering (`filter_path`) — Go has no YAML config.
- `multi_only` / serverless / memory_tool filters — no multi-mode, no AWS memory.
- Strict validation of unknown tool names in filters — Python is lenient, we stay lenient.
- `skills` / `analytics` categories with actual tools — LogPatternAnalysisTool not ported; DataDistribution/MetricChange are future candidates.

## Constraints

- mcp-go v1.5.0: `mcp.Tool.Meta` supports `_meta` fields; `AddTool(tool mcp.Tool, handler)` is the registration point.
- Config fields already exist in `internal/tools/config.go`: `EnabledCategories`, `DisabledCategories`, `EnabledTools`, `DisabledTools`, `EnabledToolsRegex`, `DisabledToolsRegex`, `AllowWrite`, `Categories`.
- `WriteBlocked` helper exists in `opensearch_client/errors.go` but has no call site.
- All 43 tools have exported `ToolName` constants.

## Approaches

### Approach A: Gate in domain Register (rejected)

Each domain's `Register` receives `allowWrite bool` and wraps write-only tools in `if allowWrite`. Category metadata added as parameters.

**Trade-off**: Minimal diff, but the same filter logic (enabled/disabled/regex/write) is duplicated across five domains. When categories and regex are added, each domain must know the full policy matrix. Category stamping requires passing metadata through five call sites.

**Why rejected**: The maintainer wants to close the entire filtering task at once. Centralization gives one implementation, one data source, one place to test.

### Approach B: Central registry in register.go (chosen)

Domains export constructors for each tool (e.g., `indices.NewListIndex()` returns `ToolSpec`). `register.go` holds an explicit category→tool mapping, applies filters, calls `s.AddTool`.

**Trade-off**: Larger diff — all five domain `Register` functions are replaced with exported constructors. But: one filter implementation, one category map, one place to add new tools, tests can verify the entire filter matrix in one place.

**Why chosen**: The maintainer's request is to port the *entire* filtering system. A central registry is the only way to avoid duplicating policy logic across domains.

### Approach C: Full metadata registry with http_methods (rejected)

Mirror Python's `TOOL_REGISTRY` exactly: each tool has `http_methods`, `bypass_write_filter`, `category` metadata. Filter operates on this table.

**Trade-off**: Maximum Python parity, but requires storing method metadata that Go tools don't currently expose. More data to maintain.

**Why rejected**: Go tools already know their HTTP method (it's in the handler). Storing it separately is redundant. The write-only classification can be derived from the tool's purpose, not from a metadata table.

## Design

### 1. ToolSpec type (aggregator-owned)

`ToolSpec` lives in the aggregator package (`internal/tools`), NOT in the domains. The aggregator imports the domains, so a domain returning a `tools.ToolSpec` would be an import cycle (tools → domain → tools). Domains therefore export plain constructors returning `(mcp.Tool, mcpgo.ToolHandlerFunc)`; the aggregator wraps each in a `ToolSpec` and attaches the name/category/write metadata.

```go
// internal/tools/toolspec.go
// ToolSpec is a tool declaration for the central registry.
type ToolSpec struct {
    Name        string           // Tool name (matches the domain's ToolName constant)
    Category    string           // Built-in category name (e.g., "core_tools")
    WriteOnly   bool             // True if the tool has no GET method (write-only)
    BypassWrite bool             // True if the tool survives the write filter even when WriteOnly
    NewTool     func() (mcp.Tool, mcpgo.ToolHandlerFunc)
}
```

Each domain exports plain constructors returning `(mcp.Tool, mcpgo.ToolHandlerFunc)` — no dependency on the aggregator package:

```go
// indices/listindex.go
func NewListIndex(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
    tool := toolListIndex()
    handler := func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        return toolListIndexHandler(ctx, c, cfg, tcr)
    }
    return tool, handler
}
```

### 2. Central registry in register.go

The aggregator owns the ToolSpec table, attaching name/category/write metadata to each domain constructor. This is the single source of truth for category membership and write classification.

```go
// internal/tools/register.go
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked WriteBlockedCallback) {
    specs := buildRegistry(c, cfg)
    filtered := ApplyFilters(specs, cfg)

    for _, spec := range filtered {
        tool, handler := spec.NewTool()
        if spec.Category != "" {
            if tool.Meta == nil {
                tool.Meta = &mcp.Meta{}
            }
            if tool.Meta.AdditionalFields == nil {
                tool.Meta.AdditionalFields = make(map[string]any)
            }
            tool.Meta.AdditionalFields["category"] = spec.Category
        }
        s.AddTool(tool, handler)
    }
}

func buildRegistry(c *client.Client, cfg Config) []ToolSpec {
    return []ToolSpec{
        // core_tools (16): indices 8 + cluster 7 + GenericApi 1
        {Name: indices.ToolNameListIndex, Category: "core_tools", NewTool: func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
            return indices.NewListIndex(c, cfg.Indices)
        }},
        // ... one entry per tool; metadata (Category, WriteOnly, BypassWrite) on each ...
        {Name: core.ToolNameGenericOpenSearchAPI, Category: "core_tools", NewTool: func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
            return core.NewGenericOpenSearchAPI(c, cfg.AllowWrite, onWriteBlocked)
        }},
        // search_relevance (19), agentic_memory (7), observability (1: PPLQuery)
    }
}
```

### 3. Filter pipeline

Order matches Python: write → enabled → disabled.

```go
func applyFilters(specs []ToolSpec, cfg Config) []ToolSpec {
    // 1. Write filter
    if !cfg.AllowWrite {
        exempt := buildExemptSet(cfg.AllowWriteCategories, cfg.Categories)
        specs = applyWriteFilter(specs, exempt)
    }
    
    // 2. Enabled filter (union of tools, categories, regex)
    if hasEnabledFilter(cfg) {
        specs = applyEnabledFilter(specs, cfg)
    }
    
    // 3. Disabled filter (disabled wins)
    if hasDisabledFilter(cfg) {
        specs = applyDisabledFilter(specs, cfg)
    }
    
    return specs
}
```

**Write filter**: Remove tools where `WriteOnly=true` and `BypassWrite=false`, unless in exempt set.

**Enabled filter**: Tool survives if it matches any of:
- `EnabledTools` list (case-insensitive name match)
- `EnabledCategories` list (category match)
- `EnabledToolsRegex` list (regex match on name, case-insensitive)

**Disabled filter**: Remove tool if it matches any of:
- `DisabledTools` list
- `DisabledCategories` list
- `DisabledToolsRegex` list

Unknown names in filters are logged and ignored (Python `validate_tools` behaviour).

### 4. Built-in categories

*Amended 2026-12-21 by [2026-12-21-analytics-superset-design.md](2026-12-21-analytics-superset-design.md): analytics = observability ∪ skills (populated); last-wins stamping; ToolSpec.Category removed.*

```go
var builtinCategories = map[string][]string{
    "core_tools": {
        "ListIndexTool", "IndexMappingTool", "SearchIndexTool", "GetShardsTool",
        "GetClusterStateTool", "GetSegmentsTool", "CatNodesTool", "GetIndexInfoTool",
        "GetIndexStatsTool", "GetQueryInsightsTool", "GetNodesHotThreadsTool",
        "GetAllocationTool", "GetLongRunningTasksTool", "GetNodesTool",
        "ListClustersTool", "GenericOpenSearchApiTool",
    },
    "search_relevance": { /* 19 search tools */ },
    "agentic_memory":   { /* 7 agentic memory tools */ },
    "observability":    { "PPLQueryTool" },
    "skills":           {}, // LogPatternAnalysisTool not ported
    "analytics":        {}, // = observability + skills
}
```

Note: `core_tools` has 16 tools (indices 8 + cluster 7 + GenericApi 1), not Python's 9. Python's `core_tools` contains ClusterHealthTool, CountTool, ExplainTool, MsearchTool which are not ported to Go. Go's `core_tools` includes GetClusterState, GetNodes, CatNodes, etc. which Python doesn't categorize.

### 5. Default config

```go
// config/toml.go
func Default() Config {
    return Config{
        Tools: tools.Config{
            AllowWrite: true, // Changed from false
            EnabledCategories: &[]string{"core_tools"},
        },
        // ... other defaults
    }
}
```

### 6. Runtime write block in GenericOpenSearchApiTool

The domain constructor returns `(mcp.Tool, mcpgo.ToolHandlerFunc)` and takes an `onWriteBlocked func(string)` callback (no metrics dependency in the domain — the aggregator wires the callback to the metrics set, keeping the package-owned-config rule):

```go
// core/genericapi.go
func NewGenericOpenSearchAPI(c *client.Client, allowWrite bool, onWriteBlocked func(string)) (mcp.Tool, mcpgo.ToolHandlerFunc) {
    tool := toolGenericOpenSearchAPI()
    handler := func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        method, _ := tcr.GetArguments()["method"].(string)
        method = strings.ToUpper(method)
        if !allowWrite && isWriteMethod(method) {
            // Tool error result (not bare error) — matches codebase convention
            // and Python is_error:True.
            if onWriteBlocked != nil {
                onWriteBlocked(method)
            }
            return mcp.NewToolResultError(client.WriteBlocked(method).Error()), nil
        }
        return toolGenericOpenSearchAPIHandler(ctx, c, tcr)
    }
    return tool, handler
}
```

`isWriteMethod` returns true for POST, PUT, DELETE, PATCH (not HEAD, not GET).

**Rejection shape ruling**: Return `mcp.NewToolResultError(msg), nil` (tool error result), NOT `nil, err` (bare Go error). Rationale: all Go tool handlers in this repo return tool error results; mcp-go v1.5.0 treats `(nil, err)` as JSON-RPC INTERNAL_ERROR with `is_error="false"` in the call_tool_total hook — the opposite of Python's `is_error: True`. Tool error result matches codebase convention and Python parity.

**Metric ruling**: Add `mcp_opensearch_write_blocked_total{method}` counter. The domain does NOT reference metrics directly (package-owned-config rule). Instead `mcpserver.New` builds the callback `func(method string){ m.Count(fmt.Sprintf("mcp_opensearch_write_blocked_total{method=%q}", method)) }` and passes it through `tools.Register` → `buildRegistry` → `core.NewGenericOpenSearchAPI`. This fulfills the contract documented in `WriteBlocked`'s doc comment without global state.

### 7. Config changes

> **Superseded (2026-12-21):** the env binding in this section is removed
> (`2026-12-21-config-and-version-gating-design.md`); the TOML keys remain.

Add to `internal/tools/config.go`:

```go
type Config struct {
    // ... existing fields
    AllowWriteCategories []string `toml:"allow_write_categories"`
}
```

Add env binding in `internal/config/env.go`:

```go
{key: "OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES", apply: func(c *Config, raw string) error {
    c.Tools.AllowWriteCategories = splitList(raw)
    return nil
}},
```

**Scope ruling**: `allow_write_categories` may reference BOTH built-in categories (core_tools, search_relevance, agentic_memory, observability, skills, analytics) AND user-defined categories from `cfg.Categories`. This matches Python's behaviour where `allow_write_categories` exempts any category by name.

Update `validate.go` `builtinCategories()`:

```go
func builtinCategories() []string {
    return []string{"core_tools", "search_relevance", "agentic_memory", "observability", "skills", "analytics"}
}
```

Remove `monitoring` (not in Python).

### 8. Metrics

Add the `mcp_opensearch_write_blocked_total{method}` counter. The codebase's metric contract is `internal/metrics.Metrics.Count(name)` with Prometheus label strings built via `fmt.Sprintf` (VictoriaMetrics set, not promauto) — the counter follows that style, matching the existing counters in `internal/mcpserver/hooks/metrics/metrics.go`.

The counter is fed by the **server callback**, not by the hooks package and not by a package-level var in the domains (package-owned-config rule): `mcpserver.New` builds `onWriteBlocked := func(method string) { m.Count(`mcp_opensearch_write_blocked_total{method="%s"}`) }` and passes it through `tools.Register` → `buildRegistry` → `core.NewGenericOpenSearchAPI`. The gate (see §6) calls it with the upper-cased method from the closed set {POST, PUT, DELETE, PATCH}, so no label sanitisation is needed.

This fulfills the contract documented in `WriteBlocked`'s doc comment: "incremented by the handler at the rejection site".

### 9. Test strategy

- **Unit tests**: Test `applyFilters` with various configs (write filter, enabled filter, disabled filter, combinations).
- **Integration tests**: Existing e2e tests configure `EnabledCategories` to include all categories, then verify all 43 tools are visible.
- **Write policy tests**: Configure `AllowWrite=false`, verify write-only tools are removed, GenericApi blocks write methods.
- **Metric contract tests**: counter exposition (hooks/metrics) + end-to-end wiring (real server, tools/call with a blocked POST, /metrics shows the counter).

## What's left to the builder

1. Implement `ToolSpec` type and constructor pattern for all 43 tools.
2. Replace domain `Register` functions with exported constructors.
3. Implement filter pipeline in `register.go`.
4. Add `AllowWriteCategories` config field and env binding.
5. Update `builtinCategories()` in `validate.go`.
6. Change `AllowWrite` default to `true` in `config/toml.go`.
7. Implement runtime write block in GenericOpenSearchApiTool.
8. Update all tests to use new registration pattern.
9. Add e2e test that configures all categories and verifies 43 tools.

## Risk

The largest risk is the refactor itself — replacing five domain `Register` functions with 43 constructors is a large diff. Mitigation: do it incrementally, one domain at a time, keeping tests green after each domain.
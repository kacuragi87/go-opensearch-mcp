# go-opensearch-mcp

Go port of [opensearch-mcp-server-py](refs/opensearch-mcp-server-py): an MCP
server that exposes OpenSearch as tools over the Model Context Protocol.

## Tool groups

The server ships 43 tools in five populated categories (`skills` is empty).
Every tool is stamped with its category in `_meta.category` at registration.
`analytics` is the observability ∪ skills superset, and a tool in several
categories is stamped with the LAST one in resolution order (built-ins in
Python order, then user categories alphabetically) — PPLQueryTool is stamped
`analytics` while remaining a member of observability for filtering.

| Group | Package | Category | Tools |
|-------|---------|----------|-------|
| indices | `internal/tools/indices` | `core_tools` | 8 reads: ListIndex, IndexMapping, GetIndexInfo, GetIndexStats, GetShards, GetSegments, GetAllocation, SearchIndex |
| cluster | `internal/tools/cluster` | `core_tools` | 7 reads: ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights |
| core | `internal/tools/core` | `core_tools` | GenericOpenSearchApi (runtime write gate, see Tool filtering) |
| core | `internal/tools/core` | `observability` | PPLQuery (POST-only, but exempt from the write filter) |
| search | `internal/tools/search` | `search_relevance` | Search Relevance Workbench: 19 tools (query sets, search configurations, judgment lists, experiments) |
| agentic memory | `internal/tools/agenticmemory` | `agentic_memory` | CreateAgenticMemorySession, AddAgenticMemories, GetAgenticMemory, UpdateAgenticMemory, DeleteAgenticMemoryByID, DeleteAgenticMemoryByQuery, SearchAgenticMemory (7 tools, cluster min version 3.3.0) |

Catalog total: **43 tools**. Default visible set: the `core_tools` category —
**16 tools** (8 indices + 7 cluster + GenericOpenSearchApi).

Built-in categories: `core_tools` (16), `search_relevance` (19),
`agentic_memory` (7), `observability` (1: PPLQueryTool), `analytics` (1:
PPLQueryTool — the observability ∪ skills superset), plus `skills`, which is
empty in this port (LogPatternAnalysisTool is not ported). Deployments can
add user-defined categories with `[tools.categories]` or
`OPENSEARCH_TOOL_CATEGORIES`; built-in names are reserved — startup rejects
a user category that shadows one.

## Tool filtering

Which tools exist for a deployment is a policy applied at registration by the
central registry (`internal/tools`). The filter pipeline runs in a fixed
order: **write → enabled → disabled**.

### Defaults

`allow_write = true` and `enabled_categories = ["core_tools"]`: a fresh
server serves the 16 `core_tools` tools and permits writes.

### allow_write — two layers

1. **Registration-time write filter.** With `allow_write = false`, every
   write-only tool — a tool whose methods are all writes (no GET) — is
   dropped from the registry. Two exemptions: tools flagged
   `bypass_write_filter` in the registry (today: PPLQueryTool), and tools
   whose category is named in `allow_write_categories` (built-in or
   user-defined categories alike).
2. **Runtime write block.** GenericOpenSearchApiTool stays registered (it is
   a read tool in the registry), but with `allow_write = false` it rejects
   POST/PUT/DELETE/PATCH calls with a tool error (`write_blocked: ...`);
   GET and HEAD pass through. Each rejection increments the
   `mcp_opensearch_write_blocked_total{method}` counter, served on `/metrics`.

### Enabled / disabled filters

- `enabled_tools`, `enabled_categories`, `enabled_tools_regex` — a tool
  survives when it matches **any** of the three (union). Tool-name matching
  is case-insensitive; regexes are anchored at the start of the tool name and
  case-insensitive.
- `disabled_tools`, `disabled_categories`, `disabled_tools_regex` — a tool is
  removed when it matches any of the three (**disabled wins**, applied after
  the enabled filter).
- Unknown tool or category names in any filter are logged as warnings and
  ignored — they never fail startup. Startup validation does reject reserved
  category names and empty or invalid regex patterns (an empty pattern would
  match every tool).
- An explicitly empty `enabled_categories` list means "no categories at all":
  zero tools are visible. Unset means the default `["core_tools"]`.

### Configuration

TOML `[tools]` block:

```toml
[tools]
allow_write = true
allow_write_categories = ["search_relevance"]
enabled_categories = ["core_tools", "search_relevance"]
disabled_categories = ["observability"]
enabled_tools = ["GenericOpenSearchApiTool"]
disabled_tools = ["GetQueryInsightsTool"]
enabled_tools_regex = ["Get"]
disabled_tools_regex = ["SearchJudgments.*"]

[tools.categories.finops]
tools = ["GenericOpenSearchApiTool"]
```

Environment variables (comma-separated lists; env replaces the file value
wholesale, never extends it):

| TOML key | Env var |
|----------|---------|
| `allow_write` | `OPENSEARCH_SETTINGS_ALLOW_WRITE` (alias `OPENSEARCH_ALLOW_WRITE`; the long form wins when both are set) |
| `allow_write_categories` | `OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES` |
| `enabled_tools` | `OPENSEARCH_ENABLED_TOOLS` |
| `disabled_tools` | `OPENSEARCH_DISABLED_TOOLS` |
| `enabled_tools_regex` | `OPENSEARCH_ENABLED_TOOLS_REGEX` |
| `disabled_tools_regex` | `OPENSEARCH_DISABLED_TOOLS_REGEX` |
| `enabled_categories` | `OPENSEARCH_ENABLED_CATEGORIES` |
| `disabled_categories` | `OPENSEARCH_DISABLED_CATEGORIES` |
| `categories` | `OPENSEARCH_TOOL_CATEGORIES` (JSON object, e.g. `'{"finops": ["GenericOpenSearchApiTool"]}'`) |

## Known limitations

### LogPatternAnalysisTool is not implemented

The Python reference's skills group
(`SKILLS_TOOLS_REGISTRY` in `refs/opensearch-mcp-server-py/src/tools/skills_tools.py`)
contains three tools: DataDistributionTool, LogPatternAnalysisTool and
MetricChangeAnalysisTool.

LogPatternAnalysisTool clusters raw log messages with machine learning
(numpy KMeans + scipy hierarchical agglomerative clustering). Porting that
clustering logic into this server was explicitly ruled out — it would drag
scikit-learn-scale dependencies into the Go port.

**Future direction:** a small sidecar service running next to this server
that implements the clustering logic, with the server calling it. Until then
LogPatternAnalysisTool has no Go counterpart. DataDistributionTool and
MetricChangeAnalysisTool are pure client-side analysis (no ML) and remain
candidates for a future skills slice.

### Memory tools are not implemented

The Python reference's memory group
(`MEMORY_TOOLS_REGISTRY` in `refs/opensearch-mcp-server-py/src/tools/memory_tools.py`)
contains SaveMemoryTool, SearchMemoryTool and DeleteMemoryTool — persistent
agent memory over an OpenSearch index.

Implementation is deferred: the group requires AWS integration. The memory
index is created through the AWS OpenSearch Service API with
`semantic_enrichment` (an AWS-only feature; AOSS additionally needs a data
access policy), and semantic search depends on it. The Go port has no AWS
SDK, and the tools are gated behind `MEMORY_TOOLS_ENABLED` in the reference.
A future slice needs `aws-sdk-go-v2` (or a sidecar) plus a decision on the
semantic-enrichment dependency.

## Development

```bash
go test ./...        # local tests; e2e skips without Docker
go test ./tests/e2e  # e2e suite (testcontainers, needs Docker)
```

Specs and plans live in `docs/superpowers/` (English only, per AGENTS.md).
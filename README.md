# go-opensearch-mcp

Go port of [opensearch-mcp-server-py](refs/opensearch-mcp-server-py): an MCP
server that exposes OpenSearch as tools over the Model Context Protocol.

## Tool groups

The server ships 47 tools; five built-in categories are populated (`memory`
and `skills` are empty), and 11 indices/cluster reads sit in no category at
all — as in Python. Every categorized tool is stamped with its category in
`_meta.category` at registration. `analytics` is the observability ∪ skills
superset, and a tool in several categories is stamped with the LAST one in
resolution order (built-ins in Python order, then user categories
alphabetically) — PPLQueryTool is stamped
`analytics` while remaining a member of observability for filtering.

| Group | Package | Category | Tools |
|-------|---------|----------|-------|
| indices | `internal/tools/indices` | mixed | 11 reads: ListIndex, IndexMapping, SearchIndex, GetShards, Count, Explain, Msearch (core_tools) + GetIndexInfo, GetIndexStats, GetSegments, GetAllocation (uncategorized) |
| cluster | `internal/tools/cluster` | mixed | 8 reads: ClusterHealth (core_tools) + ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights (uncategorized) |
| core | `internal/tools/core` | `core_tools` | GenericOpenSearchApi (runtime write gate, see Tool filtering) |
| core | `internal/tools/core` | `observability` | PPLQuery (POST-only, but exempt from the write filter) |
| search | `internal/tools/search` | `search_relevance` | Search Relevance Workbench: 19 tools (query sets, search configurations, judgment lists, experiments) |
| agentic memory | `internal/tools/agenticmemory` | `agentic_memory` | CreateAgenticMemorySession, AddAgenticMemories, GetAgenticMemory, UpdateAgenticMemory, DeleteAgenticMemoryByID, DeleteAgenticMemoryByQuery, SearchAgenticMemory (7 tools, cluster min version 3.3.0) |

Catalog total: **47 tools**. Default visible set: the `core_tools` category —
**9 tools** (ListIndex, IndexMapping, SearchIndex, GetShards, ClusterHealth,
Count, Explain, Msearch, GenericOpenSearchApi), matching Python's
`BUILTIN_CATEGORY_TOOLS`. The 11 indices/cluster reads marked *uncategorized*
above are registered but sit in no built-in category — exactly as in Python —
so they are invisible by default and must be enabled explicitly via
`enabled_tools`, a regex, or a user category.

Built-in categories: `core_tools` (9), `search_relevance` (19),
`agentic_memory` (7), `observability` (1: PPLQueryTool), `analytics` (1:
PPLQueryTool — the observability ∪ skills superset), plus `memory` and
`skills`, both empty in this port (the memory tools need AWS integration; the
skills tools are not ported). Deployments can add user-defined categories with
`[tools.categories.<name>]` tables; built-in names are reserved — startup
rejects a user category that shadows one.

## Configuration

The server is configured by a TOML file and reads no environment variables.
The flag surface is `--config` and `--version`, plus cobra's automatic
`-h`/`--help`:

- `--config <path>` — the TOML configuration file.
- `--version` — print `mcp-opensearch <version> (<go version>)` and exit 0.
  It wins over the config: the version prints and exits 0 even when
  `--config` is present, missing or malformed, without loading or
  validating the config. (`-h`/`--help` still outranks it — cobra answers
  help during parsing, before the short-circuit.)
- `-h`/`--help` — print the usage text and exit 0.

Exit codes: 0 for a normal run or signal shutdown, 1 for a runtime failure,
2 for a usage or configuration error.

The config chain is **Defaults → TOML file (`--config`) → Validate**: the
file is decoded over the built-in defaults, so it lists only what differs
from a working server, and unknown keys are rejected at decode. Without
`--config` the defaults alone are used — and the defaults name no OpenSearch
URL, so a bare run fails validation with:

```text
opensearch.url is required: set at least one node URL, for example https://localhost:9200
```

For deployments migrating from the Python server, that error is the only
migration signal: the Python server's environment variables are silently
ignored — no deprecation warning exists. Every setting belongs in the TOML
file.

### TOML structure

```toml
[opensearch]
url = ["https://localhost:9200"]  # required; an array of node URLs
# username = "admin"              # optional cluster credentials
# password = "secret"
# ssl_verify = true               # default true; ca_cert_path for a private CA
# timeout = "30s"                 # per-request timeout; default 30s

[server]
transport = "http"   # "stdio" (default) or "http"
host = "0.0.0.0"     # http only; interface to bind (default 127.0.0.1)
port = 9200          # http only; 1-65535 (default 9900)
log_level = "info"   # debug | info | warn | error
log_format = "text"  # text | json
disable_localhost_protection = false  # http only; disable mcp-go DNS-rebinding protection (default false)

[tools]
# Tool-visibility policy — see Tool filtering below
allow_write = true
enabled_categories = ["core_tools"]

[tools.agentic_memory]
memory_container_id = "..."  # used when an agentic-memory call passes none

[tools.categories.finops]
tools = ["GenericOpenSearchApiTool"]
```

See `config.toml.example` for a fully commented copy of every available key.

### HTTP endpoints

With `transport = "http"`, a single listener carries the whole surface:
`/mcp` (the stateless streamable MCP endpoint), `/health/liveness` and
`/health/readiness` (container probes), and `/metrics` (Prometheus
exposition).

Set `disable_localhost_protection` when a reverse proxy forwards a
non-localhost `Host` header to a loopback bind — the library's default
DNS-rebinding protection then answers 403 on every request.

### Running with Docker

The image's entrypoint is the binary, so a deployment is a mounted config
file plus `--config`:

```bash
docker build -t mcp-opensearch .

docker run --rm -p 9200:9200 \
  -v "$PWD/config.toml:/etc/mcp-opensearch/config.toml:ro" \
  mcp-opensearch --config /etc/mcp-opensearch/config.toml
```

with an HTTP-serving `config.toml`:

```toml
[opensearch]
url = ["http://opensearch:9200"]

[server]
transport = "http"
host = "0.0.0.0"
port = 9200
```

## Tool filtering

Which tools exist for a deployment is a policy applied at registration by the
central registry (`internal/tools`). The filter pipeline runs in a fixed
order: **write → enabled → disabled**.

### Defaults

`allow_write = true` and `enabled_categories = ["core_tools"]`: a fresh
server serves the 9 `core_tools` tools and permits writes.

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

### Version gate

At startup the server probes the connected cluster's version once
(`GET /`). A tool whose minimum supported version exceeds the probed
version is dropped from the registry at registration, so it never
appears in `tools/list` — the list reflects the cluster you are
connected to. A probe that fails skips the gate entirely (fail-open):
the full catalog is served, and each tool's per-call version check
remains as defense (it too fail-opens while the version stays unknown).

One deliberate deviation from the Python registry: `GetShardsTool` has no
`min_version` in Python, while this server gates it at 1.0.0. The two agree
on every real cluster (there is no pre-1.0.0 OpenSearch); the gap is
paper-only, pinned by `TestRegistryMinVersions`.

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

## Known limitations

### Per-tool configuration is reduced to `max_size_limit`

Python's per-tool config (YAML `tools:` block) can override `display_name`,
`description`, `args`, and `max_size_limit` on any tool; only `SearchIndexTool`
reads `max_size_limit`. This server exposes `max_size_limit` only as
`[tools.indices.search_index]`; the override mechanism is absent by design.

### Unported Python configuration keys

Dynamic per-call connection arguments, multi-cluster mode, and
the AWS/memory tool groups are not ported (see the tool-group notes above).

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
make all             # lint + deps + test + build (the same job CI runs)
go test ./...        # local tests; e2e skips without Docker
go test ./tests/e2e  # e2e suite (testcontainers, needs Docker)
```

CI (`.github/workflows/ci.yml`) runs `make all` on every push and PR, with
the Go version pinned from `go.mod`; e2e runs inside `test` on Docker-equipped
runners.

### Mutation testing

`make mutation` runs the gremlins mutation gate on the unit packages
(`./internal/...`; e2e is excluded). It requires the `gremlins` binary on PATH
— install it with `mise use github:go-gremlins/gremlins@0.10.0`, the Homebrew
cask, or the release page. CI runs the same gate on every push and PR via
`.github/workflows/gremlins.yml` (`.gremlins.yaml` holds the shared config:
thresholds efficacy 80 / mutant-coverage 90, e2e excluded).

Specs and plans live in `docs/superpowers/` (English only, per AGENTS.md).
# Design: Go port of the OpenSearch MCP Server core

Date: 2026-11-14
Status: ready for planning
Repository: `github.com/kacuragi87/go-opensearch-mcp`

## 1. Goal

Rewrite `opensearch-mcp-server-py` in Go.

Motivation: one static binary instead of a Python stack that pulls in numpy, scipy and
scikit-learn, needs an interpreter and a virtual environment, and starts slowly. For an
MCP server that is launched on every IDE session, that is a noticeable difference.

The first iteration covers the core only. The rest is ported as the need arises.

## 2. Scope

### In scope for the core

- Transports: stdio and Streamable HTTP.
- Authentication: no-auth, basic, mTLS.
- 20 tools (see §5).
- Write protection: mutating operations are disabled by default.
- Tool filtering: by name, by regex, by category.
- Customization of tool names, descriptions, parameter descriptions, and `max_size_limit`.
- Response size limit for OpenSearch responses.
- Structured logs.
- Healthcheck (`/health/liveness`, `/health/readiness`).
- Prometheus metrics (see §7).

### Deliberately out of scope

| What | Why |
|---|---|
| Multi-mode (several clusters from YAML) | Not required. The problem is solved by one process per cluster. |
| Dynamic per-call connection | `opensearch_url` and credentials in every call are not needed; the SSRF guard and credential isolation rules go away with it. |
| AWS: SigV4, profiles, OpenSearch Serverless | Not required. |
| Header-based auth | Turns a "one client per process" design into "one client per request with a credential cache". Only needed to pass credentials through an ingress. |
| SSE transport | Superseded by Streamable HTTP in the MCP specification. Python keeps it for old clients. |
| Web landing page and UI | Not needed. |
| CLI subcommands `memory install`, `install-hooks` | Belong to the memory feature set. |

### Backlog for later iterations

Search Relevance Workbench (18 tools), skills/ML (3), memory (3), agentic memory (7),
header-auth, AWS, SSE. Ported after the core, if there is demand.

## 3. Constraints

- **Name compatibility.** Tool names and their schemas mirror the Python version so existing
  agents, prompts and client configurations keep working unchanged. Names in `snake_case`,
  as in `mcp-victoriametrics`, would be more idiomatic, but that would be a different server.
- **Output compatibility.** The response format is part of the contract (see §5, "Output
  format"): headers and pipe tables are ported verbatim, arbitrary reformatting is forbidden.
- **Schemas contain only the tool's own parameters.** Not a single connection field: neither
  `opensearch_cluster_name`, nor `opensearch_url`, nor anything else. In the normal single-mode
  path Python strips the whole `baseToolArgs` from the schema — Go reproduces exactly that
  state, not the "raw" `model_json_schema()`.
- **Static schemas.** With no multi-mode and no dynamic connection there is no need to generate
  schemas at startup or hide fields. Schemas are written as JSON literals and verified by tests.
- **Go 1.27.** Module `github.com/kacuragi87/go-opensearch-mcp`.
- **Libraries:** `mark3labs/mcp-go v1.5` for MCP, `opensearch-project/opensearch-go/v4` for the
  client, `VictoriaMetrics/metrics` for Prometheus, `pelletier/go-toml/v2` for TOML,
  `spf13/cobra` + `charm.land/fang/v2` for the command line (see §6, "Command-line surface").
  Each module enters `go.mod` in the change that first imports it. A requirement that nothing
  imports is not a dependency yet: it is a line that the next `go mod tidy` deletes, taking the
  later change that assumed it down with it.
- **One cluster per process.** The URL list is the set of nodes of a single cluster, not
  different clusters.

## 4. Architecture

### Package layout

```
cmd/mcp-opensearch/main.go     os.Exit(cli.Run(...)) and nothing else
internal/cli/                  cobra tree, flags, fang wiring, exit codes
internal/config/               Config, TOML + env, validation, tool policies
internal/logging/              slog, request middleware, events
internal/metrics/              metric registration and collection, HTTP listener
internal/opensearch/           client, TLS/mTLS, node list, cluster version,
                               response size limit, error mapping
internal/mcpserver/            server assembly, tool registry, health
internal/tools/toolkit/        shared parameters, JSON schemas, result/error,
                               formatting (JSON, CSV, table)
internal/tools/cluster/        health, state, nodes (cat + detailed), hot threads,
                               allocation, tasks, segments, query insights
internal/tools/indices/        list, mapping, info, stats, shards
internal/tools/documents/      search, count, explain, msearch, generic api
internal/tools/observability/  ppl
```

Dependencies point downward only: domains → `toolkit` → `config`, `opensearch`.
No cycles. Each domain exposes a single entry point,
`Register(s *server.MCPServer, deps *toolkit.Deps)`.

`internal/cli` sits at the very top, above `mcpserver`: it is the only package that knows cobra,
fang and pflag, exactly as `mcpserver/hooks.go` is the only one that knows mcp-go's hook types.
No package below it imports it.

Domains live in separate packages rather than one `tools/`: it isolates the logic and lets a
domain be tested on its own. Splitting further, one file per tool, is not worth it — half the
tools are "hit an endpoint and format the response", and they benefit from a shared helper
rather than from isolation.

### Tool call flow

```
MCP client
  → transport (stdio | streamable HTTP)
  → mcp-go: hooks before → handler → hooks after
  → domain: argument validation, request assembly
  → opensearch.Client (RoundTripper wrapper: metrics, size limit)
  → OpenSearch
```

## 5. Tools

20 in total. Names and schemas follow the Python version, except for the four generated ones
(see below).

| Category | Tools |
|---|---|
| `core_tools` (9) | `ListIndexTool`, `IndexMappingTool`, `SearchIndexTool`, `GetShardsTool`, `ClusterHealthTool`, `CountTool`, `ExplainTool`, `MsearchTool`, `GenericOpenSearchApiTool` |
| `monitoring` (10) | `GetClusterStateTool`, `GetSegmentsTool`, `CatNodesTool`, `GetNodesTool`, `GetIndexInfoTool`, `GetIndexStatsTool`, `GetQueryInsightsTool`, `GetNodesHotThreadsTool`, `GetAllocationTool`, `GetLongRunningTasksTool` |
| `observability` (1) | `PPLQueryTool` |

`core_tools` is enabled by default. `monitoring` and `observability` are not. In the default
configuration (`allow_write = false`) 8 of the 9 tools in `core_tools` are visible:
`GenericOpenSearchApiTool` is hidden (see "Write protection" below).

The `monitoring` category is an **addition in the Go version**. In Python these 10 tools exist
in the registry but belong to no built-in category: `BUILTIN_CATEGORY_TOOLS` contains
`core_tools`, `memory`, `search_relevance`, `agentic_memory`, `observability`, `skills` and
`analytics`, but not `monitoring`. So their `_meta.category` is absent, and they can only be
enabled by name or regex. That is inconvenient: "enable all of monitoring" is the most common
scenario after "enable the core". In Go they get a category and `_meta.category` becomes
`monitoring`. The only observable consequence is the new `_meta.category` field on these ten;
names, schemas and output do not change.

Package split (20 tools, the numbers add up):

| Package | Tools | Count |
|---|---|---|
| `cluster` | `ClusterHealthTool`, `GetClusterStateTool`, `GetSegmentsTool`, `CatNodesTool`, `GetNodesTool`, `GetQueryInsightsTool`, `GetNodesHotThreadsTool`, `GetAllocationTool`, `GetLongRunningTasksTool` | 9 |
| `indices` | `ListIndexTool`, `IndexMappingTool`, `GetShardsTool`, `GetIndexInfoTool`, `GetIndexStatsTool` | 5 |
| `documents` | `SearchIndexTool`, `CountTool`, `ExplainTool`, `MsearchTool`, `GenericOpenSearchApiTool` | 5 |
| `observability` | `PPLQueryTool` | 1 |

`GetQueryInsightsTool` lands in `cluster`, not in `observability`: it calls
`_plugins/_query_insights` and belongs to cluster diagnostics, while `observability` in Python
is exactly a category with a single `PPLQueryTool`.

### Write protection

`allow_write = false` by default: any operation that changes state is rejected. Protection has
two layers.

**Exactly one of the 20 tools mutates** — `GenericOpenSearchApiTool`. It accepts an arbitrary
method, path and body, so it can perform `DELETE /my_index`. `SearchIndexTool`, `MsearchTool`,
`CountTool`, `ExplainTool` and `PPLQueryTool` use `POST`, but for reads only (search, `_count`,
`_explain`, `_msearch`, `_ppl`); the other 14 use `GET`. So the gate concerns the generic tool
only.

**Layer 1 — visibility.** With `allow_write = false`, `GenericOpenSearchApiTool` **does not
appear in `tools/list`**. There are two ways to enable it, and both express explicit intent:

- `allow_write = true` — the tool is visible as a regular member of `core_tools`;
- an explicit entry in `enabled_tools = ["GenericOpenSearchApiTool"]` — the tool is visible but
  hits the second layer, which rejects mutating methods. That is, "I want the generic tool for
  `GET`" is expressed directly, without enabling write access for the whole server.

With the flag off and the tool off, the default set keeps **8 of the 9 `core_tools` tools**.
This is an observable difference from Python and is listed in the differences table (§8).

**Layer 2 — execution.** The method is checked on the call: if the method is not
`GET`/`HEAD`/`OPTIONS` and `allow_write = false`, the call is rejected with the `write_blocked`
error and an increment of `mcp_opensearch_write_blocked_total{tool}`. The check remains even
when the tool is visible, because visibility may have come from `enabled_tools` rather than from
`allow_write` — that is exactly the read-only generic scenario. Python checks the method in the
same place (`generic_api_tool.py`).

**Something Python does not have, and we do not port:** `apply_write_filter` drops tools whose
`http_methods` string does not contain the substring `GET`. `GenericOpenSearchApiTool` has
`"GET, POST, PUT, DELETE, HEAD, PATCH"` there, and the substring `GET` is present — so the
filter never touches it. That is, in Python `allow_write=false` does not protect against writes
at all. In Go visibility is governed by a separate explicit rule (`allow_write` or
`enabled_tools`), not by a substring test over a list of methods.

`allow_write_categories` from Python is not ported: once the model is "fixed endpoint = does not
mutate", a category is meaningless as a unit of write policy. `allow_write` is global.

### Notes on individual tools

- **`ListIndexTool`** is more complex than the rest: it has an `include_detail` flag; on a 403
  from `_cat/indices` it falls back to `GET /_resolve/index/*` and marks the response as lacking
  health, size and doc count. The behavior is ported as is — it is useful on clusters with
  restricted permissions.
- **`PPLQueryTool`** is included in the core: a single HTTP call, no ML, and the only convenient
  way to do aggregations without a zoo of DSL. It supports the `jdbc`, `csv` and `raw` formats;
  for the text formats the response is not JSON and must be returned as is.

- **`max_size_limit`** is ported: the setting lives under `[tools.overrides.<Tool>]` with the
  key `max_size_limit`, default 100. It applies to `SearchIndexTool`: `size` from the arguments
  is clamped to the limit, and `size = null` means 10. The value is not rewritten into the
  description of the `size` parameter — that is a static schema, and substituting the limit into
  the description would make the schema depend on configuration.

- **`query_timeout`** applies to `SearchIndexTool` only, as in Python: it is passed as
  `cancel_after_time_interval` and does not time anything out on the client.
  `msearch`, `count`, `_ppl` and the generic API do not receive it: Python does not pass it to
  them either, and a "global request timeout" is already `opensearch.timeout`, which applies to
  all calls. A value of `0` means the parameter is **omitted**, not sent as `0s`: the cluster
  interprets `0s` as "cancel immediately", so a zero must never be rendered into the request.
- **Cluster version gating.** In Python every tool call first does `GET /` to check
  `min_version`. Of the 20 tools only `GetQueryInsightsTool` has a constraint (2.12.0). In Go
  the version is determined lazily, once per process, and cached; if the probe fails the tool
  is not blocked (fail-open, as in Python when `current_version = None`). `tools/list` returns
  the tool immediately, without touching the cluster — so startup is instant and works without
  network. The version check happens on the call: if the version is known and below 2.12.0, the
  tool returns an `unsupported_cluster_version` error with the current and minimum version; if
  the version is unknown, the request runs and the real error comes from OpenSearch. This keeps
  the tool list independent of cluster availability and comparable across runs.

- **The four tools Python generates from the OpenAPI spec** (`ClusterHealthTool`, `CountTool`,
  `ExplainTool`, `MsearchTool`) are written by hand in Go, like the other 16.
  Python downloads `cluster.yaml` and `_core.yaml` from GitHub on every startup; on a network
  error those four tools silently disappear. In Go there is no network request at startup at
  all — a static binary that needs no internet to run. The source of truth for parameters is
  the table from the Python `README.md`, which matches what the call examples actually use:

  | Tool | Parameters |
  |---|---|
  | `ClusterHealthTool` | `index` (optional) |
  | `CountTool` | `index` (optional), `body` (optional, JSON) |
  | `ExplainTool` | `index` (required), `id` (required), `body` (required, JSON) |
  | `MsearchTool` | `index` (optional), `body` (required, NDJSON) |

  The long tail of spec parameters (`?pretty`, `?human`, `?filter_path` and the like) is not
  exposed in the schemas: it bloats the agent's context and is almost never used. If an
  arbitrary parameter is needed, `GenericOpenSearchApiTool` is there for that.

  `body` types: `CountTool` and `ExplainTool` take a JSON object (schema `{"type": "object"}`,
  described as "query DSL"); `MsearchTool` takes a string, because NDJSON is not a JSON document
  and cannot be expressed as an object.

  Request method: `POST` when there is a body, otherwise `GET`. Python sends `GET` with a body
  on some paths — that is discarded as an implementation accident, not a contract.

  **There is no parity baseline for these four** and there cannot be: Python builds their
  schemas from an external spec on every startup, so a "same as Python" baseline does not exist
  in principle. Instead of comparing against Python, these four schemas are pinned by their own
  golden files (regression) and checked by a test that "required fields match the table above".
  This is the only exception to the "schema parity with Python" rule, and it is documented so
  nobody goes looking for a baseline that does not exist.

### Output format

Output parity is not byte-for-byte; it is split into three groups.

**Raw response.** Most tools return the OpenSearch response body as is, sometimes with a header
prefix. Prefixes are ported verbatim, because the agent reads them as part of the response:

| Tool | Header / peculiarity |
|---|---|
| `ListIndexTool` (`include_detail=false`) | `Indices:\n` + JSON array of names |
| `ListIndexTool` (`include_detail=true`) | `Index information for <index>:\n` or `All indices information:\n`; on fallback, a note about unavailable health/size/doc count |
| `IndexMappingTool` | `Mapping for <index>:\n` |
| `SearchIndexTool` (`format=csv`) | `Search results from <index> (CSV format):\n` + CSV; when aggregations are present, `SEARCH HITS:` / `AGGREGATIONS:` blocks |
| `SearchIndexTool` (`format=json`) | `Search results from <index> (JSON format):\n` + JSON |
| `GetNodesHotThreadsTool` | `Hot threads information from /_nodes/hot_threads endpoint:\n` + raw text (the response is not JSON) |

**Text tables.** Five tools build a pipe table instead of JSON: `GetShardsTool`,
`GetSegmentsTool`, `CatNodesTool`, `GetAllocationTool`, `GetLongRunningTasksTool`. The format is
ported verbatim, including the header line and column order. The reason is not aesthetics: a
table is more compact than JSON and saves the agent's context, and eval sets are already built
on these outputs. The formats are pinned by golden files and compared line by line.

**Everything else** is ordinary JSON. It is checked for JSON equivalence, not for key order.

The boundary is hard in one direction: if Python returns a table, Go returns the same table. If
Python returns raw JSON, Go has no right to "improve" it into a table.

### Schema parity: what exactly is compared

The baseline is the schema the client actually sees in Python single-mode, that is, **after**
`baseToolArgs` has been removed, not the raw `model_json_schema()`. The comparison is
structural: identical property names, types, `required`, `enum`, `default` values and
`description` texts. Key order, presence of `title`, formatting and other pydantic artifacts are
not compared — they do not affect agent behavior, and a line-by-line match would require
reproducing the pydantic generator.

The baselines live in `testdata/schemas/*.json`, captured once from the Python version and
committed. The test does not require Python in CI.

## 6. Configuration

Sources: a TOML file (`--config`), environment variables, CLI flags. **Env beats the file**
(standard practice, convenient in containers, secrets need not live in the file). CLI flags beat
env. The flag surface itself is described in "Command-line surface" below.

The file expresses the entire configuration.

```toml
[server]
transport  = "stdio"          # stdio | http
host       = "127.0.0.1"
port       = 9900
log_level  = "info"           # debug | info | warn | error
log_format = "text"           # text | json

[metrics]
listen_addr = "127.0.0.1:9090" # empty — metrics in memory only

[opensearch]
url               = ["https://node1:9200", "https://node2:9200"]
discover_nodes    = false
username          = "admin"
password          = ""
no_auth           = false
ssl_verify        = true
ca_cert_path      = "/etc/certs/ca.crt"
client_cert_path  = "/etc/certs/tls.crt"
client_key_path   = "/etc/certs/tls.key"
timeout           = "30s"
query_timeout     = "10s"      # SearchIndexTool only, cancel_after_time_interval
max_response_size = 10485760   # 0 — no limit
version_probe_timeout = "5s"

[tools]
enabled_categories     = ["core_tools", "monitoring"]   # core_tools only by default
disabled_categories    = []
disabled_tools         = []
enabled_tools          = []
disabled_tools_regex   = []
enabled_tools_regex    = []
allow_write            = false

[tools.categories.finops]          # user-defined category
tools = ["GetIndexStatsTool", "GetAllocationTool"]

[tools.overrides.ListIndexTool]
display_name = "list_indices"
description  = "Lists indices..."
args.index   = "Index name or pattern"

[tools.overrides.SearchIndexTool]
max_size_limit = 50
```

`args.*` in TOML reads noticeably better than `--ListIndexTool.args.index="..."` on the command
line — that is the main reason the file exists. The example above shows every key; a real file
only lists the ones that differ from the defaults.

### Environment variables

**The prefix names what is configured, not what the server talks to.** Two prefixes exist:

- `OPENSEARCH_*` — a setting of the cluster connection or of the tool set that acts on it:
  URL, credentials, TLS, timeouts, the response size cap, tool filters.
- `MCP_*` — a setting of this MCP server itself: which transport it runs, where it listens, how
  it logs, where it publishes metrics. None of these has anything to do with OpenSearch, and
  calling them `OPENSEARCH_HOST` would be actively misleading — that name reads as "the cluster's
  host", while it actually means "the address this server binds to".

Where a name already exists in the Python version, it is preserved verbatim regardless of the
prefix rule: that is a compatibility contract, and existing IDE configs and container manifests
keep working. The Python server has exactly these `OPENSEARCH_*` variables and nothing else.
Transport, host, port, and log format are **flags only** there:

```
--transport, --host, --port, --log-format, --debug, --mode, --profile, --config
```

So `OPENSEARCH_TRANSPORT`, `OPENSEARCH_HOST`, `OPENSEARCH_PORT`, `OPENSEARCH_LOG_LEVEL` and
`OPENSEARCH_LOG_FORMAT` do **not** exist in Python and must not be presented as compatibility
names. They are new, and they take the `MCP_` prefix.

| TOML | Env | Source |
|---|---|---|
| `opensearch.url` | `OPENSEARCH_URL` (comma-separated) | Python |
| `opensearch.username` / `password` | `OPENSEARCH_USERNAME` / `OPENSEARCH_PASSWORD` | Python |
| `opensearch.no_auth` | `OPENSEARCH_NO_AUTH` | Python |
| `opensearch.ssl_verify` | `OPENSEARCH_SSL_VERIFY` | Python |
| `opensearch.ca_cert_path` | `OPENSEARCH_CA_CERT_PATH` | Python |
| `opensearch.client_cert_path` / `client_key_path` | `OPENSEARCH_CLIENT_CERT_PATH` / `OPENSEARCH_CLIENT_KEY_PATH` | Python |
| `opensearch.timeout` / `query_timeout` | `OPENSEARCH_TIMEOUT` / `OPENSEARCH_QUERY_TIMEOUT` | Python |
| `opensearch.max_response_size` | `OPENSEARCH_MAX_RESPONSE_SIZE` | Python |
| `tools.allow_write` | `OPENSEARCH_SETTINGS_ALLOW_WRITE`, alias `OPENSEARCH_ALLOW_WRITE` | Python (long form); the short alias is a convenience, Python never read it |
| `tools.enabled_tools` / `disabled_tools` | `OPENSEARCH_ENABLED_TOOLS` / `OPENSEARCH_DISABLED_TOOLS` | Python |
| `tools.enabled_tools_regex` / `disabled_tools_regex` | `OPENSEARCH_ENABLED_TOOLS_REGEX` / `OPENSEARCH_DISABLED_TOOLS_REGEX` | Python |
| `tools.enabled_categories` / `disabled_categories` | `OPENSEARCH_ENABLED_CATEGORIES` / `OPENSEARCH_DISABLED_CATEGORIES` | Python |
| `tools.categories` | `OPENSEARCH_TOOL_CATEGORIES` (JSON object) | Python |
| `opensearch.discover_nodes` | `OPENSEARCH_DISCOVER_NODES` | new, cluster |
| `opensearch.version_probe_timeout` | `OPENSEARCH_VERSION_PROBE_TIMEOUT` | new, cluster |
| `server.transport` | `MCP_TRANSPORT` (`stdio` / `http`) | new, server |
| `server.host` | `MCP_HOST` | new, server |
| `server.port` | `MCP_PORT` | new, server |
| `server.log_level` | `MCP_LOG_LEVEL` | new, server |
| `server.log_format` | `MCP_LOG_FORMAT` | new, server |
| `metrics.listen_addr` | `MCP_METRICS_LISTEN_ADDR` | new, server |

The three `server.*` names that are new in Go get the `MCP_` prefix even though their flags
(`--transport`, `--host`, `--port`) keep the Python spelling. A user migrating from Python passes
flags and never notices; a user writing a Compose file gets a name that says what it does.

Lists in env are comma-separated. If a key is set both in the file and in env, **env replaces
the value entirely** rather than extending it: otherwise "env beats the file" turns into an
unpredictable merge. Tool names in env are matched case-insensitively against the registry.

The `MCP_` names must be checked for collisions with the MCP ecosystem before release: the
protocol has no reserved environment namespace, but a client that sets `MCP_HOST` for its own
purposes would silently reconfigure this server. If that turns out to be a real risk, the escape
hatch is the `--config` file, which is the reason the file expresses the entire configuration.

### Command-line surface

The binary is a small cobra tree executed through `charm.land/fang/v2`. fang is a cobra decorator:
it installs the styled help renderer, the styled error renderer and `--version` on an existing
`*cobra.Command`, and can add a `completion` command and a `man` command, both of which this server
switches off (see below). There is no fang API that accepts a `flag.FlagSet`, so the standard
library `flag` package is not used anywhere in the binary; the flag surface is `pflag`.

All of it lives in `internal/cli`:

```
internal/cli/root.go      NewRootCommand(deps) *cobra.Command — the tree and its flags
internal/cli/flags.go     Flags(*pflag.FlagSet) *FlagValues, Apply(*config.Config)
internal/cli/execute.go   Run(ctx, args) int — fang wiring, error handler, exit codes
```

`cmd/mcp-opensearch/main.go` keeps one job: `os.Exit(cli.Run(context.Background(), os.Args[1:]))`.
`Run` is a two-liner over `Execute`, and the error-to-exit-code mapping lives in the unexported
`exitCodeOf`, so tests and `main` cannot disagree about what a failure means.

Flag binding lives in `cli`, not in `config`. `config` stays the pure layer — struct, TOML, env,
validation — and knows nothing about cobra or pflag. The precedence rule (`flags > env > file`) is
still a property of the call order in `RunE`, and `Apply` uses `pflag`'s `Changed(name)` rather
than `flag.FlagSet.Visit`: `Changed` answers "did the user set this flag?" directly.

**The root command runs the server; there is no `serve` subcommand.** Python has none either
(`opensearch-mcp-server-py --transport stream` starts the server), and adding one would break every
existing client configuration for no gain. The root command carries `RunE` and the server flags, and
its `Args` is a closure around `cobra.NoArgs` that wraps the error in the exit-2 type: cobra returns
an `Args` error without passing it through `SetFlagErrorFunc`, so bare `cobra.NoArgs` would make
`mcp-opensearch extra` exit 1 while every other usage error exits 2.

The flag surface:

| Flag | Value | Maps to |
|---|---|---|
| `--config` | path | selects the TOML file; not a `Config` field |
| `--transport` | `stdio` \| `http` | `server.transport` |
| `--host` | string | `server.host` |
| `--port` | int | `server.port` |
| `--log-level` | `debug` \| `info` \| `warn` \| `error` | `server.log_level` |
| `--log-format` | `text` \| `json` | `server.log_format` |
| `--debug` | bool | alias for `--log-level debug` |
| `--mode`, `--profile` | string | accepted and deprecated; no effect |
| `--version`, `--help` | — | provided by cobra and fang |

`metrics.listen_addr` deliberately has no flag: it is a deployment setting, and §6's table already
gives it an env name. Adding a flag would create a third place to document the same value for no
benefit.

**Exit codes:**

| Code | Meaning |
|---|---|
| 0 | success, `--help`, `--version` |
| 1 | runtime failure (transport failed, listener bind failed, startup failed) |
| 2 | usage or configuration error (bad flag, unreadable TOML, invalid config) |

Errors are classified with handles cobra provides, not by matching strings: `SetFlagErrorFunc`
wraps every flag-parsing error, and config load and validation failures are wrapped at the call
site in `RunE`. Both produce an `ExitError{Code: 2}` type that `Run` reads.

**Errors print as one bare line when stderr is not a terminal.**
`fang.DefaultErrorHandler` decides whether to style by testing its writer for a terminal, and that
test never fires: fang wraps stderr in a `*colorprofile.Writer`, which has no `Fd()` method. Left
alone, a CI log would receive the styled multi-line error block with margins and blank lines. The
custom handler therefore inspects `root.ErrOrStderr()` — the real stderr — and prints one plain
line when it is not a terminal, delegating to `fang.DefaultErrorHandler` otherwise. ANSI stripping
in non-TTY output needs no help from us: `colorprofile.Writer` already downsamples to a no-color
profile, so the styled help also degrades to plain text when piped.

**Signals.** `fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM)` installs the
`signal.NotifyContext` and passes that context to the command; `RunE` hands `cmd.Context()` to
`mcpserver.Run`. Nothing else in the binary installs signal handling.

**Two fang features are switched off.** `fang.WithoutManpage()`: the generated `man` command writes
to `os.Stdout` directly instead of `cmd.OutOrStdout()`, so it bypasses the output discipline every
other command follows and cannot be captured in a test, and nobody reads a man page for an MCP
server. `fang.WithoutCompletions()`: a server binary advertising shell completion is noise in
`--help`, and nothing about the primary `stdio` mode benefits from it.

**`--debug` is a `--log-level debug` alias, not a deprecated no-op.** Python has
`--debug` as `action=store_true`. Reproducing it as an alias keeps a manifest that passes `--debug`
working *and* doing what it says; a warning-only stub would leave the flag accepted but inert.
`--mode` and `--profile`, by contrast, belong to features moved out of scope and have no
equivalent, so they are registered with `pflag`'s `MarkDeprecated`: accepted, one warning on stderr,
otherwise ignored, and hidden from `--help`. Anything genuinely unknown still fails with exit 2 —
cobra errors where Python's `parse_known_args` silently discarded, which is the intended trade.

**Test traps.** `fang` caches the help width in `sync.OnceValue`, so the first help render in the
process fixes the width for good; help assertions must set `__FANG_TEST_WIDTH` in `TestMain` before
any other test renders help. And the error-handler branch is invisible on a developer's terminal —
it must be tested through a buffer, which is exactly where CI runs.

**Output discipline.** In `stdio` mode stdout is the JSON-RPC channel: nothing but the protocol may
be written there, which is why all logging goes to stderr (§4) and why the styled help and the
styled errors cannot ever land on stdout in that mode. The command's own output streams travel into
`mcpserver` through `Deps`, so a test can drive a whole session through buffers and assert that
`stdout` contains nothing but JSON-RPC. The logger is built with the command's stderr writer
(`cmd.ErrOrStderr()`), not `os.Stderr`: one ownership rule covers logging and the styled errors, and
a test that installs a buffer with `root.SetErr` sees both.

### What is not ported from the Python config

Keys that belong to features moved out of scope are absent: `mode` (`single`/`multi`),
`profile`, `serverless`, `aws_*`, `dynamic_connection`, `header_auth`, `ssrf_guard`,
`allow_ambient_aws_fallback`, `allow_write_categories`, `memory_*`. If they appear in env, the
server ignores them and logs a warning once per key: configs copied from the old server keep
starting, but do not pretend these settings work. An unknown key **in TOML** is a startup error:
the file is written by hand, and a typo in it must be caught immediately.

The warning is keyed on the spec's `OPENSEARCH_`-prefixed spelling of each feature, not on the
names Python happened to use. Python read some of them under ambient names (`AWS_REGION`,
`AWS_PROFILE`, `AWS_OPENSEARCH_SERVERLESS`, `MEMORY_*`); warning on those would fire in any pod
that sets them for other reasons, which is noise rather than help.

`no_auth = true` disables sending `Authorization`; `username`/`password` are ignored in that
case. If `no_auth = false` and the password is empty, basic auth is not sent (anonymous access),
which is not an error: managed clusters sometimes allow anonymous reads. mTLS is enabled only
when both paths are set, `client_cert_path` and `client_key_path`; one without the other is a
configuration error.

`version_probe_timeout` limits only the `GET /` used to determine the version, not working
requests.

### Categories and filters

Built-in categories and their contents:

| Category | Contents | Default |
|---|---|---|
| `core_tools` | 9 core tools | enabled |
| `monitoring` | 10 monitoring tools | disabled |
| `observability` | `PPLQueryTool` | disabled |

- Built-in category names are reserved. `[tools.categories.<builtin>]` is a configuration
  error, not a silent override. In Python a user category silently shadowed a built-in one;
  this is exactly the case where failing at startup beats silently changing the tool set.
- User categories are added to the built-ins, not substituted for them.
- The final set is (`enabled_tools` ∪ `enabled_categories` ∪ `enabled_tools_regex`) if at least
  one of the three is set; then (`disabled_tools` ∪ `disabled_categories` ∪
  `disabled_tools_regex`) is subtracted. Disabling always wins over enabling.
- Absent `enabled_categories` means `["core_tools"]` (as in Python). An explicit empty list
  `[]` means "no categories" — then only `enabled_tools`/`enabled_tools_regex` apply. The
  "unset" vs "empty" distinction is implemented with pointers in the config struct.
- A tool may belong to several categories (built-in + user-defined). `_meta.category` gets the
  first one in order: built-in categories in the order of the table above, then user categories
  alphabetically. This is needed so that `_meta.category` and `tools_listed{category}` are
  deterministic. In Python the category was stamped from a single map; with user categories an
  explicit order is required.
- Every entry in `enabled_tools_regex` / `disabled_tools_regex` must compile, and none may be
  empty after trimming: the empty pattern matches every tool name, so a single trailing comma in
  `OPENSEARCH_DISABLED_TOOLS_REGEX` would disable the whole registry, and in the enabled variant
  it would expose every write tool. Both are startup errors, like a reserved category name.

### Node list

Working without a load balancer: `url` is the list of nodes of one cluster, and the client
spreads its own requests over that list round-robin. Every request goes to the next node in
order; node selection takes one atomic snapshot, so a list swap never makes a request read a
stale index.
In env, comma-separated: `OPENSEARCH_URL=https://node1:9200,https://node2:9200`.

**There is no failover in the core, and that is deliberate.** A request that fails at the chosen
node returns its error to the caller; the next request simply moves to the next node. Nothing
marks a node dead, nothing retries on another node, and nothing backs off. This is a known gap
against `opensearch-go`, which tracks live and dead nodes by default, and it is recorded here
rather than implied away:

- The cost of not having it: a cluster with one dead node out of N loses ~1/N of requests until
  an operator removes that node from `url`, or until discovery replaces the list.
- Why it is not in stages 0–2: retry changes what an error *means*. §7 classifies errors by
  cause, `upstream_requests_total` counts wire requests, and a retry multiplies the latter while
  masking the former. Retrying belongs in one task with its own metrics label and its own tests,
  not bolted onto `Do` alongside them.
- Owner: a dedicated task after the metrics stage, where the retry attempt count can be a metric
  from the start. Until it lands, this table's "no failover" is the contract.

Discovery is a one-shot refresh, not a periodic one: `discover_nodes = true` learns the node list
once, after the listener is up, and replaces the round-robin set. It does not re-poll, so a
cluster that grows later is not seen until the process restarts.

`discover_nodes` is an option, disabled by default: the client learns the full node list via
`_nodes/http`. Enabling it implies permissions on that endpoint; on a 403 we do not fail, we
keep working on the seeds and log a warning. When connecting to nodes directly, the TLS
certificate must cover each node's hostname — a discovered `publish_address` is trusted as-is,
so a certificate that names only the seed hostname fails on every other node.

### Transports

**stdio** is the primary mode for IDEs. One process = one session. Metrics are available only if
`[metrics] listen_addr` is set, because there is no other HTTP port in this mode.

**Streamable HTTP** — as in Python: **stateless**, endpoint `/mcp`. `stateless` means the server
keeps no session state between requests and needs no stickiness on a load balancer — which is
exactly why Python uses it. Consequence in `mcp-go`: in stateless mode POST requests do not
register a session, `AddOnRegisterSession` does not fire, and `SessionWithClientInfo` is empty.
That is why client metrics come from the `AddAfterInitialize` hook (the `initialize` parameters
arrive in the request itself), and there is no session-count metric at all (see §7).

The `/mcp` path is chosen for parity with Python: clients configured for the existing server
keep working. `mcp-go` also serves `/mcp` by default.

In HTTP mode `server.host` must be non-empty; an empty or whitespace-only value is a configuration
error, not a request to bind the default interface. Go's `http.Server` turns an empty host into
`:port`, which listens on every interface, so `--host "$BIND_ADDR"` with an unset variable would
publish the server instead of keeping it on loopback. The same check does not apply to `stdio`,
which binds nothing.

**Health.** `/health/liveness` returns 200 while the process is alive. `/health/readiness`
returns 200 when the configuration is valid and the transport is up; **it does not call the
cluster**. Otherwise an unreachable cluster marks the pod unready and the orchestrator starts
restarting it — exactly the opposite of what is wanted: the server is alive, the problem is in an
external dependency. Cluster state is visible in the backend metrics, not in readiness.

In HTTP mode health and `/metrics` are served on the main port. In stdio they are served only on
`[metrics] listen_addr`, if it is set. For a k8s deployment with stdio this means probes must
target that separate listener; the README states this explicitly.

## 7. Metrics

Labels come only from closed sets. Index names, query texts and error texts never appear in
labels: with the first agent iterating over indices, that would kill Prometheus.

### Adoption

| Metric | Type | Labels |
|---|---|---|
| `mcp_opensearch_session_starts_total` | counter | `client_name`, `client_version` |
| `mcp_opensearch_tools_listed` | gauge | `category` |
| `mcp_opensearch_initializations_total` | counter | `result` |

`client_name` / `client_version` come from `InitializeRequest.Params.ClientInfo` in the
`AddAfterInitialize` hook. This is exactly what Python tried to collect via the
`X-MCP-Client-Name` HTTP header, but in MCP it is already part of the protocol. `result` on
`initializations_total` is the closed set `ok` / `error`.

`client_name` comes from the client and is formally unbounded, so only a known value from the
list (`claude-code`, `cursor`, `codex`, `opencode`, `kiro`, `vscode`, …) goes into the label;
everything else is collapsed to `other`. `client_version` is normalized to `major.minor`,
without the patch: otherwise every IDE update creates a new series.

There is **no** `sessions_active` gauge in the set. In stateless HTTP there are no sessions, and
in stdio the process always serves one session, so the metric degenerates into a constant. The
number of live clients in stateless mode is not measurable: every POST is self-contained and a
"session" does not exist as an object.

`tools_listed{category}` is set once when the registry is built, not on every `tools/list`. It
is configuration state, not a request stream.

### Usage

| Metric | Type | Labels |
|---|---|---|
| `mcp_opensearch_tool_calls_total` | counter | `tool`, `category`, `status` |
| `mcp_opensearch_tool_duration_seconds` | histogram | `tool` |
| `mcp_opensearch_tool_response_bytes` | histogram | `tool` |
| `mcp_opensearch_tool_calls_in_flight` | gauge | `tool` |

The main business answer here is which tools nobody calls. After a month of operation that is a
list of removal candidates.

### Quality

| Metric | Type | Labels |
|---|---|---|
| `mcp_opensearch_tool_errors_total` | counter | `tool`, `error_type` |
| `mcp_opensearch_validation_errors_total` | counter | `tool` |
| `mcp_opensearch_tool_empty_results_total` | counter | `tool` |
| `mcp_opensearch_write_blocked_total` | counter | `tool` |
| `mcp_opensearch_tool_repeat_calls_total` | counter | `tool` |

`error_type` is a closed set: `validation`, `auth`, `not_found`, `timeout`, `upstream`,
`too_large`, `unsupported_version`.

`validation_errors` is the most valuable metric in the block: the agent sent arguments that
failed the schema, which means the tool description is unclear. It leads directly to description
fixes.

`tool_empty_results` means the query returned zero documents. It is counted only where "zero
results" is unambiguously determined from the response: `SearchIndexTool`
(`hits.total.value == 0`), `MsearchTool` (all sub-queries empty), `PPLQueryTool` (empty
`datarows`). For tools returning cluster state the metric is not incremented: an empty response
is normal there, not a signal. A single occurrence is normal; a systematic one means the agent
does not know the mapping or confuses the time format.

`tool_repeat_calls` means the same tool with the same arguments within 30 seconds. The "agent is
stuck" metric. The key is the canonical JSON of the arguments (keys sorted, whitespace removed).
The window is per process, not per session: in stateless HTTP there is no session, and otherwise
the metric would not work in the primary HTTP mode. Memory is bounded: the last N
(tool, argument hash) pairs with timestamps, N = 1024. Arguments are not logged, only the
SHA-256 hash. A repeat increments the counter; the first occurrence in the window does not. The
arguments of `GenericOpenSearchApiTool` may contain headers with credentials, hence a hash
rather than text.

### Backend

| Metric | Type | Labels |
|---|---|---|
| `mcp_opensearch_upstream_requests_total` | counter | `method`, `status_class` |
| `mcp_opensearch_upstream_duration_seconds` | histogram | `method` |
| `mcp_opensearch_upstream_bytes_total` | counter | — |
| `mcp_opensearch_fanout_per_tool_call` | histogram | `tool` |

`status_class` is the closed set `2xx`, `3xx`, `4xx`, `5xx`, `error` (no response).
`method` is `GET`, `POST`, `PUT`, `DELETE`, `HEAD`, `PATCH`.

`fanout` is how many requests to OpenSearch one tool call makes. For `ListIndexTool` it is
`_cat/indices` plus possibly `_resolve/index`; for `GetQueryInsightsTool` it is `GET /` (the
version probe) plus the request itself. The metric intentionally includes the version probe: it
shows that a "cheap" call actually costs two round trips, even though in Go the probe happens
once per process rather than on every call as in Python. Growing fanout means a silent cost
regression.

### Service metrics

`mcp_opensearch_build_info{version,go_version}`, `mcp_opensearch_cluster_version_info{version}`.
Both are gauges with value 1; the second appears once the version has been determined for the
first time. There is no separate `tools_enabled`: `tools_listed` already publishes the same
thing with the same labels.

### Collection points

- `mcp-go` hooks (`AddBeforeCallTool` / `AddAfterCallTool`, `AddAfterInitialize`) — tool calls
  and initialization. Duration is measured in before/after.
- The `RoundTripper` wrapper in `internal/opensearch/` — all cluster calls, response sizes,
  status codes.
- Decision points — `write_blocked` and `validation_errors` are counted where the decision is
  made, not after the fact from the error text.

### Metrics transport

HTTP `/metrics` exists only in HTTP mode, and stdio is the primary way to connect from an IDE.
Therefore `[metrics] listen_addr` starts a separate HTTP listener with only `/metrics` and
`/health/*`, independent of the transport. If it is not set, metrics live in memory.

### Implementation constraints

- `fanout` is computed from a request counter on the `context`: the `RoundTripper` increments
  it, and the hook reads and resets it after the call. The context is the only place both
  layers see.
- `error_type` for `tool_errors_total` comes from a typed domain error, not from text. Mapping:
  `os.ErrDeadlineExceeded`/`context.DeadlineExceeded` → `timeout`; HTTP 401/403 → `auth`;
  404 → `not_found`; 408 → `timeout` (a proxy or cluster giving up on a slow request is a
  timeout, not an unknown upstream failure); exceeding `max_response_size` → `too_large`;
  cluster version below `min_version` → `unsupported_version`; other non-2xx → `upstream`;
  argument parse failure → `validation`. A write method rejected by the write gate (§5) is
  `validation` too: the closed set has no `write_blocked` member, and the dedicated
  `write_blocked_total` counter carries that signal separately.
- `validation_errors` and `write_blocked` are incremented in the same places where the error is
  produced, so they cannot diverge from an actual rejection.
- The scrape carries the tables above and nothing else. `VictoriaMetrics/metrics` can also publish
  `go_*` and `process_*` series; that is turned off, because those rows appear in no table here, so
  a scrape carrying them cannot be checked against this section. Turning them on is a change to
  this section, not a flag flip in one call site.

## 8. Decisions

### Three decisions that change the contract

They are stated explicitly because they diverge from the Python version or from an earlier
revision of this document.

1. **`GenericOpenSearchApiTool` is hidden when `allow_write = false`.** The intermediate variant
   ("always visible, gated only on the call") was rejected. Hiding is the first layer:
   `tools/list` in the default configuration shows 8 of the 9 `core_tools` tools. The second
   layer remains: if the tool is enabled explicitly via `enabled_tools`, mutating methods are
   still rejected, so a read-only generic tool is available without enabling write access for
   the whole server. `allow_write=false` **does not** block `POST` reads (`_search`, `_count`,
   `_msearch`, `_ppl`).
2. **Env names `OPENSEARCH_*` are preserved as they are.** This is a compatibility contract: IDE
   configs and container manifests keep working. The price is that some names do not match the
   TOML paths (`OPENSEARCH_SETTINGS_ALLOW_WRITE` versus `tools.allow_write`), and this is
   documented in the mapping table.
3. **Output text is part of the contract.** Headers (`Indices:`, `Mapping for …:`) and pipe
   tables are ported verbatim, with golden files. It is more work than free-form JSON, but it
   preserves behavior for agents and eval sets.

If any of the three is unwanted, it is better to know before planning rather than after
implementation: all three reach into the domains and the tests.

### Decision table

| Decision | Rationale |
|---|---|
| `allow_write = false` by default | Mutating operations are enabled explicitly. Diverges from Python, where writes are allowed. |
| Write protection: hiding the generic tool when `allow_write = false` **and** an explicit method allowlist on the call | In Python the filter does not protect against writes at all: the string `"GET, POST, ..."` contains `GET`. |
| URL list with round-robin | Working without a load balancer. |
| No failover between nodes in the core | A retry changes what an error means and multiplies `upstream_requests_total`; it lands as its own task with its own metric label. Until then a dead node costs its share of requests. |
| `discover_nodes` disabled | Requires permissions on `_nodes/http`, often closed on managed clusters. |
| Discovery is one-shot, after the listener is up | Spec §7 requires instant, network-free startup, so it cannot run before serving; re-polling is not in the core. |
| Cluster version lazily and cached | In Python it is an extra `GET /` on every call. |
| Version: do not filter `tools/list`, check on the call | `tools/list` stays deterministic and works when the cluster is unreachable. |
| `max_response_size` = 10 MB by default, `0` disables | The Python code has no limit, the documentation claims 10 MB. The discrepancy is resolved in favor of the documentation. |
| mTLS in the core | Pure `tls.Config` configuration, almost no code. |
| Tool names as in Python; `_meta.category` as in Python, except the new `monitoring` category | Replacing the server without retraining agents; the 10 monitoring tools get group enablement. |
| Static schemas as JSON literals, with parity tests | No generation needed, parity is verified explicitly. |
| Schema parity is structural; the baseline is the schema after removing `baseToolArgs` | That is what the client sees; key order and pydantic artifacts do not affect agent behavior. |
| Text output of table tools is ported verbatim | Tables are more context-efficient than JSON, and agents are already trained on these formats. |
| Env names `OPENSEARCH_*` are preserved | Existing IDE configs and container manifests keep working. |
| Env replaces a list from the file rather than extending it | Otherwise "env beats the file" becomes a merge. |
| HTTP transport is stateless, path `/mcp` | As in Python; needs no stickiness on a load balancer. |
| Readiness without calling the cluster | An unreachable cluster must not cause a restart of a live server. |
| `allow_write_categories` is not ported | With fixed endpoints a category is unnecessary as a unit of write policy. |
| `query_timeout` only for `SearchIndexTool` | Parity with Python; the general timeout is `opensearch.timeout`. |
| `max_size_limit` in config, default 100 | In Python it is a setting; without it control over search response size is lost. |
| Built-in category names are reserved, a conflict is a startup error | A silent override in Python changed the tool set unnoticed. |
| Both transports (stdio + HTTP), no SSE | SSE is superseded by Streamable HTTP. |
| CLI is cobra + fang, flag binding in `internal/cli` | Styled help, errors, `--version` and one exit-code contract without hand-written code; `config` stays free of CLI-framework knowledge. |
| No `serve` subcommand | Python starts the server from the root command; adding one breaks existing client configurations. |
| `--debug` is an alias for `--log-level debug` | Python's flag means "turn on debug logging"; an inert deprecated stub would accept it without doing what it says. |
| `man` and `completion` are off | The generated `man` bypasses `cmd.OutOrStdout()`, and shell completion is noise for a server binary. |

### Differences from the Python version: summary

Everything below changes observable behavior. The list is kept explicit so that comparing the
two servers does not require reading the whole document.

| What | Python | Go | Why |
|---|---|---|---|
| `allow_write` default | `true` | `false` | Safe default for a tool with an arbitrary `DELETE`. |
| Write protection | Substring `GET` filter test (does not work) + method check in the generic tool | Hiding the generic tool when `allow_write=false` + method check on the call | The first does not protect at all; the second protects twice and allows a read-only generic tool. |
| `tools/list` with `allow_write=false` | 9 `core_tools` tools | 8 `core_tools` tools (no generic) | The generic tool is enabled explicitly: `allow_write=true` or `enabled_tools`. |
| `allow_write_categories` | present | absent | With fixed endpoints a category is unnecessary as a unit of write policy. |
| Generation of 4 tools from OpenAPI | Spec downloaded at startup; on failure the tools disappear | Static schemas | Startup without network; the tool set does not depend on GitHub. |
| Cluster version | `GET /` on every call | Lazily, once, with caching | An extra network round trip on every call. |
| Version gating | Filtering at startup | Error on the call | `tools/list` is deterministic and does not depend on the cluster. |
| Response size limit | Absent in code, 10 MB in docs | 10 MB, `0` disables | Documentation and code were brought to one behavior. |
| HTTP transport | stateless | stateless | Same; only the source of client metrics differs. |
| Source of `client_name` | HTTP header `X-MCP-Client-Name` | `InitializeRequest.Params.ClientInfo` | In MCP it is already part of the protocol. |
| Categories: name conflict | Silent override | Configuration error | Silently replacing the tool set is the worst kind of breakage. |
| Env: list in file + env | Merge | Env replaces | "Env beats" must mean winning, not merging. |
| `max_size_limit` in the `size` description | Substituted into the text | Not substituted | A static schema cannot depend on configuration. |
| `query_timeout` | `SearchIndexTool` only | `SearchIndexTool` only | Same. |
| `monitoring` category | No category, `_meta.category` empty | Category present | The 10 monitoring tools need group enablement. |
| Flag parsing | `argparse`, unknown flags silently discarded | cobra + pflag, unknown flags exit 2 | A typo in a client manifest must not look like a working configuration. `--mode`, `--profile` are accepted-and-deprecated; `--debug` maps to `--log-level debug`. |
| `--transport stream` becomes `--transport http` | Python's `stream` meant Streamable HTTP | Reusing the word `stream` for a renamed transport would be ambiguous; the renamed value fails loudly at startup with the accepted list, so a copied manifest is corrected rather than silently served. |
| Help and errors | Plain, one line | Styled on a terminal, one plain line when piped | No ANSI escapes ever reach a log or a pipe. |

## 9. Testing

- **Unit tests** — always, `go test ./...`, no network.
- **CLI tests** — through `root.SetOut`/`SetErr` buffers and `cli.Run`: `--version` prints the
  build version, `--help` lists every documented flag, an unknown flag produces exactly one plain
  line with no ANSI escape and exit code 2, a config error exits 2, a transport failure exits 1,
  and `--debug` behaves as `--log-level debug`.
- **Domain tests** — through `httptest.Server` with the real `opensearch-go`: URL assembly,
  request bodies, response formatting and error mapping (403, 404, timeout, size overflow) are
  verified. Hermetic and fast.
- **Integration tests** — against a real cluster, gated on `IT_OPENSEARCH_URL`. If the variable
  is not set, the tests skip rather than fail. That keeps `make all` green without Docker.
- **`docker-compose.yml`** in the repository: a single-node OpenSearch with the security plugin
  disabled for a quick start, and a profile with basic auth + TLS to verify authentication and
  mTLS.
- **Schema parity** — a test compares the JSON schemas of 16 tools structurally against the
  baselines in `testdata/schemas/*.json` captured from the Python version. For the four
  generated tools (`ClusterHealthTool`, `CountTool`, `ExplainTool`, `MsearchTool`) no parity
  baseline exists — they are verified by their own golden files (see §5).
- **Output golden files** — text tools are compared line by line against the captured Python
  output.
- **Filter matrix** — a table test over all combinations of enabled/disabled/regex/categories,
  including "unset" vs "empty", built-in category conflict, and visibility of
  `GenericOpenSearchApiTool` with `allow_write=false` / `allow_write=true` / explicit
  `enabled_tools`.
- **Registry consistency test** — the sum of tools across categories must equal 20, each tool
  must be in exactly one built-in category, and each must have `_meta.category`. Separately, with
  `allow_write=false` there must be exactly 8 `core_tools` tools in `tools/list`, and with
  `allow_write=true` exactly 9.

## 10. Stages

| Stage | Content | Definition of done |
|---|---|---|
| 0. Skeleton | `go.mod`, `internal/cli` (cobra tree, flags, fang), config (TOML + env + flags), logger, server assembly, `/health/*`, both transports, graceful shutdown | the server starts, `tools/list` works, the config validates, tests cover config parsing and env-over-file precedence, `--help`/`--version` work, an unknown flag exits 2 and piped errors carry no ANSI escapes |
| 1. OpenSearch client | client factory, no-auth/basic/mTLS, TLS verification, node list, timeout, response size limit, User-Agent, cached version, error mapping, `RoundTripper` wrapper | `httptest` tests for every branch |
| 2. Metrics | metric registration, hooks, `/metrics` listener, `build_info`, backend metrics in the `RoundTripper` | metrics are visible in `/metrics` in both transports |
| 3. Toolkit | shared parameters, static JSON schemas, result/error, JSON/CSV/table formatting | schema parity with Python, unit tests for the formatters |
| 4. Domains | `cluster` (9), `indices` (5), `documents` (5), `observability` (1), with a `Register()` in each | domain tests through `httptest.Server`, golden files for text output |
| 5. Policies | filters by name/regex/categories, write protection, overrides and `max_size_limit` | the filter matrix is covered by tests |
| 6. Packaging | Dockerfile, goreleaser, README generated from the registry, CI (test, lint, govulncheck), `make all` | `make all` is green |

Stage 2 follows stage 1 because the metric collection points live in the client and in the
hooks; there is nothing to instrument before that.

### Delivery model: vertical slices (supersedes the stage sequence)

Stages 3–5 are delivered as **vertical slices**, not as horizontal layers: one slice = the
minimal piece of infrastructure plus one tool, end to end, with `make all` green after each
slice. The `2026-11-15-core-stages-0-2` plan (tasks 1–19) is superseded by this model; its
stages 0–1 content is already merged, and its tasks 12–17 (metrics) are deferred to the first
slice that needs a metric they own.

- **Slice 1 — ListIndexTool, no metrics.** Wires the client into the binary (the former
  deferred "wire the client into the binary" task: `runServer` builds `opensearch.New`,
  `mcpserver.Deps.Client`, discovery after readiness), adds a minimal tool registry
  (`tools/list` returns registered tools; category filters are stubbed to "always enabled",
  the full filter matrix stays a later slice), and implements `ListIndexTool` with its 403
  fallback and the output formats of §"Output format".
- Metrics hooks, `write_blocked`/`validation_errors` counters and `/metrics` land in a later
  slice — after at least one tool exists to observe, so the recorder methods get their
  consumers in the same slice that defines them.
- Tool-filter policies (categories, regex, overrides, `max_size_limit`) land as their own
  slice once a second tool exists to filter against.

## 11. Left to the implementer's judgment

- File layout inside a domain package and helper names.
- The log record format (field set, beyond the mandatory `event_type`, `tool`, `duration_ms`).
  The `event_type` vocabulary chosen in the core stages is `tool_call`, `config_loaded` and
  `startup_error`. They are constants, not literals per call site: dashboards and alerts query
  these strings, and a typo produces a record that no query matches — indistinguishable from the
  event never firing.
- The specific histogram buckets.
- Dockerfile and goreleaser details.
- The specific TOML reader (the standard library cannot read TOML;
  `github.com/BurntSushi/toml` or `pelletier/go-toml/v2`).
- Wording of tool descriptions where the Python text refers to removed fields.

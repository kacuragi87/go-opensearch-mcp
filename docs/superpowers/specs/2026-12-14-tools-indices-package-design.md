# Design: `internal/tools/indices` package — indices tools group

Date: 2026-12-14. Status: proposed. Supersedes the package-layout sections of
`2026-11-23-webserver-design.md` (the flattened `internal/tools` single-package
layout). ListIndexTool behaviour stays as specified there; this spec adds the
rest of the group.

## Intent and why

The Python reference groups tools by domain (`src/tools/tools.py` core tools,
`skills_tools.py`, `memory_tools.py`, `agentic_memory/actions.py`). The Go port
flattened everything into `internal/tools` (commit `46ae2c7`), which is fine for
one tool but not for the ~40-tool target: each OpenSearch domain (indices,
cluster, documents, observability, search-relevance, memory) brings its own
handlers, helpers, and tests. A flat directory becomes hard to navigate and
merges collide across unrelated domains.

This slice creates the per-domain package structure and implements the whole
indices group in it:

- `ListIndexTool` — ported already; moves unchanged.
- `IndexMappingTool`, `SearchIndexTool`, `GetIndexInfoTool`, `GetIndexStatsTool`,
  `GetShardsTool`, `GetSegmentsTool`, `GetAllocationTool` — implemented now,
  porting the Python `TOOL_REGISTRY` entries and `src/opensearch/helper.py`.

## Goals

- One package per domain under `internal/tools/`, first: `internal/tools/indices`.
- `internal/tools` becomes a thin aggregator: `Register(s, c)` delegates to each
  domain package's `Register`.
- Every tool ports its Python counterpart exactly: schema (names, defaults,
  descriptions from `tool_params.py`), registry metadata (description,
  min_version, http_methods), handler output format (`format_json` / tables),
  error message format.
- Version gates use the existing fail-open `CheckVersion` pattern.

## Non-goals

- Other domains (cluster, documents, observability, search-relevance, memory).
- Wiring the visibility policy filtering (enabled/disabled tools, categories,
  regex, allow_write) — a later slice. The config plumbing down to the tools
  lands now (see "Config chain" below); the policy slice then filters at the
  aggregator without re-plumbing.
- Per-connection args (host/port/username/ssl/timeout per call) — the Go client
  is configured once from config, so tools take only their domain params.

## Approaches

1. **`internal/tools` stays the aggregator (chosen).** `Register(s, c)` in
   `internal/tools` calls `indices.Register(s, c)` (and later each domain's).
   Keeps the binding rulings intact: registration call site is `mcpserver.New`,
   and `tools.Register` remains the single exported entry it calls.
2. **`mcpserver.New` calls `indices.Register` directly.** Rejected: moves the
   call site away from the binding ruling and forces `mcpserver` to know every
   domain package.
3. **Split `config.go` out too.** Rejected: `Config` is the cross-cutting
   visibility policy, not indices logic; `internal/config` imports
   `internal/tools` for it, and splitting now would churn that import for no
   behavioural gain.

Per-tool implementation shape (from the binding tool-layout ruling,
refs/mcp-victoriametrics style):

- one file per tool inside `internal/tools/indices/` (the "not per-tool files"
  ruling predates the domain split; with a domain package per tool-group, a
  file per tool keeps handlers reviewable and matches the Python tool-per-tool
  layout);
- tool definition: `mcp.NewTool(name, mcp.WithDescription(...), mcp.WithString/WithBoolean/WithNumber(...))`;
- handler: `func(ctx, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error)`,
  errors as `mcp.NewToolResultError(err.Error()), nil`;
- raw-body helpers go to `internal/client` (domain wrappers, e.g.
  `CatShardsRaw`, `IndexStatsRaw`) following `ListIndicesRaw`/`IndexDetail`;
  formatting stays in the tool layer.

## The how, as decided

### Package layout

- Move to `internal/tools/indices/`: `listindex.go`, `listindex_test.go`,
  `testhelpers_test.go` (unchanged behaviour).
- `internal/tools` keeps `config.go` and gains `register.go`:

  ```go
  func Register(s *server.MCPServer, c *client.Client) {
      indices.Register(s, c)
  }
  ```

- `formatJSON` moves with the domain package; a second domain that needs it
  triggers extraction then — not now.
- `internal/mcpserver/server.go` untouched: still `tools.Register(s, client)`.

### Config chain (maintainer ruling, 2026-12-14)

The chain is tool → tools aggregator → cfg: each tool receives its effective
configuration (max size limit, later overrides) as a value passed into
`Register`; `internal/tools.Register` owns the chain from `cfg` down. The
visibility-policy slice then filters at the aggregator without re-plumbing.

Concretely:

- `internal/tools.Register(s *server.MCPServer, c *client.Client, cfg Config)`
  — the aggregator gains the config parameter; `mcpserver.New` passes the
  loaded `tools.Config` (wired from `config.Config.Tools`).
- `indices.Register(s, c, cfg)` receives the same `Config` and hands each tool
  what it needs. Today only SearchIndexTool reads it:
  `effective size limit = Override.MaxSizeLimit` when set for the tool, else
  the default 100 (Python `helper.py:131` semantics).
- No tool reads global config directly; tools take their slice as a value.

### Tools, in implementation order

Each tool: schema fields from `tool_params.py` (name, type, default,
description verbatim), registry description and min_version from Python
`TOOL_REGISTRY`, handler output matching the Python `*_tool` functions.

1. **IndexMappingTool** — `GET /{index}/_mapping` via new client wrapper
   `IndexMappingRaw` (`Indices.Mapping.Get` + `HijackBody`). Output:
   `Mapping for <index>:\n<compact JSON>`. min_version: none (Python has no
   gate). Required param: `index` (string).
2. **GetIndexInfoTool** — reuses existing `client.IndexDetail`
   (`GET /{index}`, raw body). Output:
   `Detailed information for index: <index>:\n<compact JSON>`. Wildcards pass
   through as-is. min_version 1.0.0. Required: `index`.
3. **GetIndexStatsTool** — `GET /{index}/_stats` with optional `metric` param
   (comma-separated, passed through). New client wrapper `IndexStatsRaw`.
   Output: `Statistics for index: <index>` + ` (metrics: <metric>)` when set,
   then `:\n<compact JSON>`. min_version 1.0.0. Required: `index`; optional
   `metric`.
4. **GetShardsTool** — `GET /_cat/shards/<index>?format=json`. New client
   wrapper `CatShardsRaw`. Output: fixed pipe table, header
   `index | shard | prirep | state | docs | store | ip | node\n`, one row per
   shard with fields `index shard prirep state docs store ip node` (empty when
   absent, as Python's `shard["..."]` on a missing key would be — see Open
   questions). No message prefix (Python returns the table as the text).
   min_version 1.0.0. Required: `index`.
5. **GetSegmentsTool** — `GET /_cat/segments/<index>?format=json`, index
   optional. New client wrapper `CatSegmentsRaw`. Output: fixed pipe table,
   header
   `index | shard | prirep | segment | generation | docs.count | docs.deleted | size | memory.bookkeeping | memory.vectors | memory.docvalues | memory.terms | version\n`,
   rows use `segment.get(key, "N/A")` semantics; message
   `Segment information for index: <index>` or `Segment information for all
   indices`. min_version 1.0.0. Optional: `index`.
6. **GetAllocationTool** — `GET /_cat/allocation?format=json`. New client
   wrapper `CatAllocationRaw`. No params. Empty result: `No allocation
   information found in the cluster.` Otherwise a pipe table whose header is
   the keys of the first row in cluster order — decoded with
   `github.com/iancoleman/orderedmap` (`[]orderedmap.OrderedMap`; `Keys()`
   gives the header, `Get` the cells; stdlib-only, established, chosen over a
   hand-rolled `json.Decoder.Token()` walk and over `aybabtme/orderedjson`
   which drags a `flatjson` transitive dependency), values `N/A` when absent;
   message `Allocation information from /_cat/allocation endpoint`. min_version
   1.0.0. GetShardsTool/GetSegmentsTool have fixed columns and need no ordered
   decode — plain `map[string]any` suffices there.
7. **SearchIndexTool** — the complex one.
   - Params: `index` (string, required), `query_dsl` (any: JSON string or
     object), `format` (string, default `json`), `size` (number, default 10).
   - `query_dsl` as a string is validated first (Python
     `validate_json_string`: error
     `query is not valid JSON: <msg> (line L, col C)`); as an object it is used
     directly.
   - Scientific-notation normalization (Python `normalize_scientific_notation`
     + `plain_float`): floats are re-serialized without exponent form
     (`1.000E3` → `1000`, `1.234E2` → `123.4`); NaN/inf become null. In Go the
     body arrives as `json.RawMessage`; walk it and rewrite float literals via
     `json.Number` → `strconv.FormatFloat(v, 'f', -1, 64)`.
   - `size`: effective = min(size, maxSizeLimit); maxSizeLimit default 100,
     later overridable via the visibility-policy `Override.MaxSizeLimit`.
   - `GET /{index}/_search` with body. Output:
     `Search results from <index> (JSON format):\n<compact JSON>` or
     `(CSV format):\n<csv>`.
   - CSV mode (Python `convert_search_results_to_csv`): aggregations-only →
     compact JSON of `aggregations`; hits-only → CSV with header from the union
     of flattened `_source` fields plus `_index`, `_id`, `_score` (sorted,
     Python `csv.DictWriter` quoting), rows from metadata + flattened source
     (nested objects dotted; arrays-of-objects: first object flattened into
     dotted columns, whole array kept as compact JSON in its own column);
     both → `SEARCH HITS:\n<csv>\n\nAGGREGATIONS:\n<json>`; empty →
     `No search results to convert`.
   - min_version: none. `format` values other than `csv` take the JSON path
     (Python: only `csv` is special-cased).

### Registration and counts

- `indices.Register(s, c, cfg)` adds all eight tools (ListIndexTool + seven new).
- `internal/cli/run.go`'s tool-count comment and any e2e count assertions
  (mcpserver `transport_test.go` wants exactly 1 tool; cli expects the mcpserver
  count) update to 8.

## What's left to the builder

- Exact Go port of the Python table renderers (row field extraction, missing
  key handling) — pin with httptest fixtures mirroring real cat output shapes.
- The scientific-notation walk over `json.RawMessage` — one test with
  `1.0e3`, nested floats, strings untouched.
- CSV conversion — one test with hits, nested source, aggregation-only case.
- Integration tests stay gated on `IT_OPENSEARCH_URL` (working agreement).

## Resolved questions (maintainer rulings, 2026-12-14)

1. **GetShardsTool missing-key behaviour.** Do NOT copy Python's KeyError path:
   unreachable in practice, and "work within Go's structures" — decode into
   typed slices, missing key → empty string, no invented error branches.
2. **SearchIndexTool size limit.** Wire the config chain now (tool →
   aggregator → cfg): `Override.MaxSizeLimit` when set, else default 100.
   Filtering by the visibility policy stays out of scope for this slice.
3. **query_dsl.** Accept both string and object via `GetArguments()` (never
   `GetString` alone — an object argument would be silently dropped); string is
   the primary path with Python's validation error message.
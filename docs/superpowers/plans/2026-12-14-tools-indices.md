# Indices Tools Group Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create `internal/tools/indices` and implement the full indices tools group (8 tools) ported from the Python reference, with the config chain tool → tools aggregator → cfg.

**Architecture:** `internal/tools` becomes a thin aggregator (`Register(s, c, cfg)` delegating to `indices.Register(s, c, cfg)`); each domain package holds one file per tool. Raw cluster bodies come from `internal/client` domain wrappers (`HijackBody` pattern); formatting stays in the tool layer.

**Tech Stack:** Go 1.27, mcp-go v1.5.0 (`mcp.NewTool`, `CallToolRequest`), opensearch-go/v4 v4.8.1 SDK.

**Spec:** `docs/superpowers/specs/2026-12-14-tools-indices-package-design.md`

## Global Constraints

- Tool names, schemas, descriptions, output formats, min_version: port exactly from `refs/opensearch-mcp-server-py/src/tools/tools.py` (TOOL_REGISTRY) and `src/tools/tool_params.py`.
- Handlers: `func(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error)`; errors as `mcp.NewToolResultError(err.Error()), nil`; never a Go error, never a panic.
- Raw bodies via `internal/client` wrappers using the existing `do[T]` + `HijackBody` pattern (`ListIndicesRaw`/`IndexDetail` in `internal/client/client.go:188-200`, `version.go:208-219`).
- Version gates: `c.CheckVersion(ctx, client.Version{...})` fail-open, as in `listindex.go:48`.
- Tests: httptest + direct handler call (`mcp.CallToolRequest{Params: mcp.CallToolParams{Name, Arguments}}`); no stdio driving. Integration tests gated on `IT_OPENSEARCH_URL`.
- Config chain: tools receive their config slice as a value; no tool imports `internal/config`.
- Error messages keep the `<type>: HTTP <status>: <body-preview>` format via the existing `client.Error`.

## Review Focus

- **SearchIndexTool query_dsl as object** — `GetString` silently drops non-string args; handler must read `GetArguments()` and accept both string and object. Test: object arg → search executes; string arg → same result.
- **SearchIndexTool scientific notation** — naive float64 re-encode loses precision (epoch millis > 2^53) and can re-introduce exponent form. Test: `{"range":{"ts":{"gte":1735689600123456789}}}` survives byte-exact; `1.0e3` → `1000`.
- **SearchIndexTool size clamp** — `size: 500` must be clamped to the limit; override must beat the default. Test: override 20 → body has `"size":20`.
- **Table tools with empty cat response** — GetShardsTool/GetSegmentsTool/GetAllocationTool must not panic on `[]` and must print the message/empty-table branch Python defines. Test: `[]` body per tool.
- **GetAllocationTool column order** — header comes from the first row's keys in cluster order; a re-sorted map would drift. Test: rows with keys in a non-alphabetical order → header preserves it.

---

### Task 1: Move ListIndexTool into `internal/tools/indices` (mechanical)

**Files:**
- Create: `internal/tools/indices/` (package `indices`)
- Move: `internal/tools/listindex.go` → `internal/tools/indices/listindex.go` (package renamed)
- Move: `internal/tools/listindex_test.go` → `internal/tools/indices/listindex_test.go`
- Move: `internal/tools/testhelpers_test.go` → `internal/tools/indices/testhelpers_test.go`
- Modify: `internal/tools/register.go` (new, 3-line aggregator)
- Modify: `internal/mcpserver/server.go:75` (passes nothing new yet — signature unchanged in this task)

**Interfaces:**
- Consumes: nothing.
- Produces: `indices.Register(s *server.MCPServer, c *client.Client)` (2-arg for now; Task 6 adds cfg); `internal/tools.Register(s, c)` delegates to it; `indices.formatJSON` (unexported, used by later tasks); `indices.fakeCluster`/`opensearchConfigFor` test helpers.

- [ ] **Step 1: Move the files**

```bash
mkdir internal/tools/indices
git mv internal/tools/listindex.go internal/tools/indices/listindex.go
git mv internal/tools/listindex_test.go internal/tools/indices/listindex_test.go
git mv internal/tools/testhelpers_test.go internal/tools/indices/testhelpers_test.go
```

Change `package tools` → `package indices` in all three files. Fix imports of `internal/tools` inside the moved tests (none — they import `internal/client` and mcp-go only).

- [ ] **Step 2: Create the domain Register and the aggregator**

`internal/tools/indices/register.go` (domain entry):

```go
package indices

import (
	"context"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires the indices-domain tools into the server.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	s.AddTool(toolListIndex(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListIndexHandler(ctx, c, tcr)
	})
}
```

`internal/tools/register.go` (aggregator):

```go
package tools

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires every domain's tools into the server. It is the single call
// site mcpserver.New uses, so a future tool-visibility policy has one obvious
// home and the tool list is one list to reason about.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	indices.Register(s, c)
}
```

Remove the old `Register` from `indices/listindex.go` (moved above); the file keeps `toolListIndex`, `toolListIndexHandler`, `listIndices`, `listIndicesRaw`, `formatJSON`.

- [ ] **Step 3: Verify**

Run: `go build ./... && go vet ./... && go test ./internal/tools/... ./internal/mcpserver/... -count=1`
Expected: PASS (tests moved verbatim; mcpserver transport_test still wants 1 tool).

- [ ] **Step 4: Commit**

```bash
git add internal/tools/
git commit -m "refactor(tools): move ListIndexTool into internal/tools/indices package"
```

---

### Task 2: Client wrappers — mapping, stats, shards, segments, allocation, search

**Files:**
- Modify: `internal/client/client.go` (or a new `internal/client/indices.go` if client.go grows unwieldy — prefer the new file, matching the existing split of `version.go`)
- Test: `internal/client/indices_test.go`

**Interfaces:**
- Consumes: `do[T]`, `client.Error` (existing).
- Produces (all return `([]byte, error)`, raw body via `HijackBody`, exactly like `ListIndicesRaw`):
  - `IndexMappingRaw(ctx, index string)` — `Indices.Mapping.Get`, `GET /{index}/_mapping`
  - `IndexStatsRaw(ctx, index, metric string)` — `Indices.Stats`, `GET /{index}/_stats`, metric optional (comma string → `Metrics []string`)
  - `CatShardsRaw(ctx, index string)` — `Cat.Shards`, `GET /_cat/shards/{index}?format=json`
  - `CatSegmentsRaw(ctx, index string)` — `Cat.Segments`, index optional
  - `CatAllocationRaw(ctx)` — `Cat.Allocation`, `GET /_cat/allocation?format=json`
  - `SearchRaw(ctx, index string, body []byte)` — `Client.Search` (POST `/{index}/_search`), raw request body, raw response body

- [ ] **Step 1: Write failing tests**

For each wrapper, one test: httptest server asserting method+path+query (e.g. `GET /_cat/shards/my-index?format=json`) and returning a fixed body; assert the wrapper returns those bytes. For `SearchRaw`, assert `POST /{index}/_search` with the request body passed through and the response body returned.

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/client/ -run TestIndicesWrappers -count=1`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement the six wrappers**

Follow `ListIndicesRaw` (`client.go:188`) exactly: build req, `do(ctx, ...)`, `resp.Inspect().Response.HijackBody()`. For `SearchRaw`, wrap `body` in `strings.NewReader`.

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/client/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/client/
git commit -m "feat(client): raw-body wrappers for the indices group"
```

---

### Task 3: IndexMappingTool + GetIndexInfoTool + GetIndexStatsTool

**Files:**
- Create: `internal/tools/indices/indexmapping.go`, `getindexinfo.go`, `getindexstats.go`
- Test: `internal/tools/indices/indexmapping_test.go`, `getindexinfo_test.go`, `getindexstats_test.go`

**Interfaces:**
- Consumes: `indices.Register(s, c)` (Task 1), `client.IndexMappingRaw`/`IndexStatsRaw` (Task 2), `client.IndexDetail` (existing), `indices.formatJSON`.
- Produces: three tools registered by `indices.Register`; each file has `toolX()` + `toolXHandler(ctx, c, tcr)`.

Per-tool contract (Python `tools.py` + `tool_params.py`):

- **IndexMappingTool** — schema: `index` (string, required, description verbatim from `tool_params.py:132`). Handler: `CheckVersion` NOT called (Python has no min_version for this tool); `IndexMappingRaw`; output `"Mapping for " + index + ":\n" + formatJSON(raw)`.
- **GetIndexInfoTool** — schema: `index` (string, required, "The name of the index to get detailed information for. Wildcards are supported."). `CheckVersion(1.0.0)`; `IndexDetail`; output `"Detailed information for index: " + index + ":\n" + formatJSON(raw)`.
- **GetIndexStatsTool** — schema: `index` (string, required), `metric` (string, optional, "Limit the information returned to the specified metrics. Options include: _all, completion, docs, ..."). `CheckVersion(1.0.0)`; `IndexStatsRaw(index, metric)`; message `"Statistics for index: " + index` + `" (metrics: " + metric + ")"` when metric set; output `message + ":\n" + formatJSON(raw)`.

All three: nil client → tool error (pattern from `listindex.go:41`).

- [ ] **Step 1: Failing tests**

One test per tool: fakeCluster-style httptest serving the endpoint body; call handler directly with `mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "IndexMappingTool", Arguments: map[string]any{"index": "my-index"}}}`; assert `IsError == false` and `Content[0].Text` equals the exact expected string (message + `:\n` + compact JSON of the served body). For GetIndexStatsTool add the metric-set variant asserting `(metrics: search)` in the message.

- [ ] **Step 2: Run to verify failure** — `go test ./internal/tools/indices/ -count=1` → FAIL.

- [ ] **Step 3: Implement** the three files per the contract above.

- [ ] **Step 4: Run to verify pass** — same command → PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/indices/
git commit -m "feat(tools/indices): IndexMappingTool, GetIndexInfoTool, GetIndexStatsTool"
```

---

### Task 4: GetShardsTool + GetSegmentsTool + GetAllocationTool (table renderers)

**Files:**
- Create: `internal/tools/indices/getshards.go`, `getsegments.go`, `getallocation.go`
- Test: `internal/tools/indices/getshards_test.go`, `getsegments_test.go`, `getallocation_test.go`

**Interfaces:**
- Consumes: `client.CatShardsRaw`/`CatSegmentsRaw`/`CatAllocationRaw` (Task 2); `indices.Register`.
- Produces: three tools; shared unexported helper `pipeTable(rows [][]string, columns []string) string` (header `strings.Join(columns, " | ") + "\n"`, each row `strings.Join(values, " | ") + "\n"`; missing key → `""` for shards/segments per ruling, `"N/A"` for allocation per Python `.get(col, 'N/A')`). GetAllocationTool decodes rows with `github.com/iancoleman/orderedmap` (`[]orderedmap.OrderedMap`; `Keys()` → columns, `Get` → cells); the other two use plain `map[string]any` (fixed columns). Add the dependency: `go get github.com/iancoleman/orderedmap`.

Per-tool contract:

- **GetShardsTool** — schema: `index` (string, required). `CheckVersion(1.0.0)`; `CatShardsRaw`; decode `[]map[string]any`; output is the table ONLY (no message prefix): header `index | shard | prirep | state | docs | store | ip | node`, columns in that fixed order, values as strings (`fmt.Sprint` on the decoded value; numbers via `strconv` to avoid float formatting).
- **GetSegmentsTool** — schema: `index` (string, optional). `CheckVersion(1.0.0)`; `CatSegmentsRaw`; message `Segment information for index: <index>` or `Segment information for all indices`; table header `index | shard | prirep | segment | generation | docs.count | docs.deleted | size | memory.bookkeeping | memory.vectors | memory.docvalues | memory.terms | version`; missing key → `"N/A"` (Python `.get(key, "N/A")`).
- **GetAllocationTool** — schema: none. `CheckVersion(1.0.0)`; `CatAllocationRaw`; empty array → `"No allocation information found in the cluster."`; otherwise decode `[]orderedmap.OrderedMap` (preserves first-row key order — the spec's contract), header = `rows[0].Keys()`, cells via `Get(col)` with `"N/A"` when absent. Message `Allocation information from /_cat/allocation endpoint`.

- [ ] **Step 0: Add the dependency**

```bash
go get github.com/iancoleman/orderedmap
```

- [ ] **Step 1: Failing tests**

- GetShardsTool: serve `[{"index":"i","shard":"0","prirep":"p","state":"STARTED","docs":"2","store":"1kb","ip":"1.2.3.4","node":"n"}]` → assert exact table text; empty array → header-only table.
- GetSegmentsTool: same shape with its 13 columns, one row with a missing key → `"N/A"` cell; no index → "all indices" message.
- GetAllocationTool: rows with keys in order `["disk.percent","shards","ip"]` (non-alphabetical) → header preserves that order; empty array → the "No allocation information found" text.

- [ ] **Step 2: Run to verify failure** → FAIL.

- [ ] **Step 3: Implement** the three files; allocation decodes with `orderedmap.Unmarshal` into `[]orderedmap.OrderedMap` (dependency added in Step 0 below).

- [ ] **Step 4: Run to verify pass** → PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/indices/
git commit -m "feat(tools/indices): GetShardsTool, GetSegmentsTool, GetAllocationTool"
```

---

### Task 5: SearchIndexTool

**Files:**
- Create: `internal/tools/indices/searchindex.go`, `internal/tools/indices/normalize.go` (scientific-notation walk), `internal/tools/indices/csv.go` (CSV conversion)
- Test: `internal/tools/indices/searchindex_test.go`, `internal/tools/indices/normalize_test.go`, `internal/tools/indices/csv_test.go`

**Interfaces:**
- Consumes: `client.SearchRaw` (Task 2); `indices.Register`; `formatJSON`.
- Produces: SearchIndexTool; `normalizeScientificNotation(body json.RawMessage) (json.RawMessage, error)`; `hitsToCSV(result any) string` (unexported).

Contract (Python `helper.py:118-143`, `tools.py:187-210`, `tool_params.py:135-147`):

- Schema: `index` (string, required), `query_dsl` (any — accept string and object via `tcr.GetArguments()["query_dsl"]`; string path: validate with `validateJSONString` semantics — error `query is not valid JSON: <msg> (line L, col C)`, use `json.Unmarshal` error and reformat with line/col from `json.SyntaxError`+`json.UnmarshalTypeError`… simplest: parse with `json.Decoder` and report its error message; object path: `json.Marshal` back), `format` (string, default `"json"`), `size` (number, default 10).
- Body assembly: `query["size"] = effectiveSize` where `effectiveSize = min(size, maxLimit)`, `maxLimit = 100` default, override via config (Task 6 wires it; this task reads a package-level `maxSizeLimit` var set from config — Task 6 replaces with the cfg param; to keep Task 5 self-contained, implement `searchIndexBody(tcr, maxLimit int)` and have the handler call it with 100; Task 6 threads cfg through).
- Scientific notation: `UseNumber` decoder walk; rewrite literals containing `e`/`E` via `strconv.FormatFloat(f, 'f', -1, 64)`; NaN/inf → null (Python `plain_float`); strings untouched.
- Search: `SearchRaw(ctx, index, body)`; output `Search results from <index> (JSON format):\n` + `formatJSON(raw)` or `(CSV format):\n` + CSV when `format == "csv"` (case-insensitive per Python `.lower()`).
- CSV (`helper.py:647-760`): aggregations-only → compact JSON of `aggregations`; hits-only → CSV (header: sorted union of flattened `_source` fields + `_index`, `_id`, `_score`; rows: metadata + flattened source; nested objects dotted; arrays-of-objects: first object flattened into dotted columns + whole array as compact JSON in its own column; `csv.Writer` quoting); both → `SEARCH HITS:\n<csv>\n\nAGGREGATIONS:\n<json>`; empty → `No search results to convert`.

- [ ] **Step 1: Failing tests**

- `normalize_test.go`: `{"a":1.0e3,"b":{"c":1735689600123456789},"s":"1.0e3"}` → `{"a":1000,"b":{"c":1735689600123456789},"s":"1.0e3"}` (string untouched, big int untouched); `1.234E2` → `123.4`; NaN not representable in JSON — skip.
- `csv_test.go`: hits with nested `_source` → dotted columns; array-of-objects row; aggregations-only; empty → `No search results to convert`.
- `searchindex_test.go`: string query_dsl executes search (assert POST body contains `"size":10` default); object query_dsl same; `size: 500` → body has `"size":100` (default limit); invalid JSON string → tool error containing `query is not valid JSON`; `format: "csv"` → CSV text output; `format: "CSV"` (uppercase) → CSV too.

- [ ] **Step 2: Run to verify failure** → FAIL.

- [ ] **Step 3: Implement** the three files.

- [ ] **Step 4: Run to verify pass** → PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/indices/
git commit -m "feat(tools/indices): SearchIndexTool with DSL validation and CSV output"
```

---

### Task 6: Config chain — `Register(s, c, cfg)` and size-limit override

**Files:**
- Modify: `internal/tools/register.go` (aggregator gains `cfg tools.Config`)
- Modify: `internal/tools/indices/register.go` (domain Register gains cfg; passes `MaxSizeLimit` for SearchIndexTool)
- Modify: `internal/tools/indices/searchindex.go` (handler reads limit from cfg instead of the 100 constant)
- Modify: `internal/mcpserver/server.go:75` (`tools.Register(s, client, cfg.Tools)` — mcpserver.Config gains `Tools tools.Config`)
- Modify: `internal/cli/run.go:118` (maps `cfg.Tools` into `mcpserver.Config`; tool count comment 1 → 8)
- Test: `internal/tools/indices/searchindex_test.go` (override case), `internal/mcpserver/transport_test.go` (count 8), `internal/cli/run_test.go` (count 8)

**Interfaces:**
- Consumes: everything from Tasks 1-5; `tools.Config` (existing, `internal/tools/config.go`).
- Produces: `tools.Register(s, c, cfg)`; `indices.Register(s, c, cfg)`; `mcpserver.Config.Tools`.

- [ ] **Step 1: Failing tests**

- SearchIndexTool with `cfg.Overrides["SearchIndexTool"].MaxSizeLimit = 20` and `size: 500` → request body has `"size":20`.
- transport_test: `len(*tools.Result.Tools) != 8` → update expectation to 8 and list names.
- cli run_test tools/list expectation → 8.

- [ ] **Step 2: Run to verify failure** → FAIL (2-arg Register doesn't take cfg).

- [ ] **Step 3: Implement** the signature change through the chain; `indices.Register` computes `maxLimit` per tool: `if o, ok := cfg.Overrides["SearchIndexTool"]; ok && o.MaxSizeLimit != nil { maxLimit = *o.MaxSizeLimit } else { maxLimit = 100 }`.

- [ ] **Step 4: Run full suite** — `go build ./... && go vet ./... && go test ./... -count=1` → PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/
git commit -m "feat(tools): config chain tool->aggregator->cfg; SearchIndexTool max_size_limit override"
```

---

### Task 7: Whole-group integration pass + docs

**Files:**
- Modify: `internal/cli/run.go:113-116` (comment) — done in Task 6 if not already
- Create (if not present): `tests/integration/` gated test for the indices group? — NO: working agreement says integration tests live gated on `IT_OPENSEARCH_URL`; the existing `tests/` dir has docker-compose only. Add one gated integration test file `internal/tools/indices/integration_test.go` (skip unless `IT_OPENSEARCH_URL` set) exercising ListIndexTool + IndexMappingTool against a real cluster.
- Modify: spec — mark implementation status.

- [ ] **Step 1: Gated integration test** — `os.Getenv("IT_OPENSEARCH_URL") == ""` → `t.Skip`.

- [ ] **Step 2: Run without env** — `go test ./internal/tools/indices/ -count=1` → PASS (skipped).

- [ ] **Step 3: Commit**

```bash
git add internal/tools/indices/integration_test.go
git commit -m "test(tools/indices): gated integration test for the indices group"
```

---

## Execution order

Tasks 1 → 2 → 3 → 4 → 5 → 6 → 7, strictly sequential: each task's Interfaces block names what the previous produced. Task 2 can run in parallel with 3-5 only if 3-5 stub the wrappers; keep it sequential for simplicity.
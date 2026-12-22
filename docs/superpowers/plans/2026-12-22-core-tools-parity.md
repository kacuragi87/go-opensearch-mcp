# Core-Tools Parity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the four generated `core_tools` (ClusterHealthTool, CountTool, ExplainTool, MsearchTool) and realign every built-in category with the Python reference, so the Go catalog matches Python's `BUILTIN_CATEGORY_TOOLS` for the tools this port ships.

**Architecture:** The four tools are pinned static ports of Python's runtime OpenAPI generator (`tool_generator.py`): thin client wrappers over the existing `coreReq`/`coreRaw` raw-request path (GET, body rides on GET), one tool file per tool in its domain package, exported constructors wired into the central `buildRegistry`. Category realignment edits the two category tables in `internal/tools/filter.go` plus the reserved-name list in `internal/config/validate.go`; the catalog-size change (43→47) ripples into every count-pinning test and doc.

**Tech Stack:** Go 1.27, `github.com/mark3labs/mcp-go` v1.5.0, `github.com/opensearch-project/opensearch-go/v4`, testify (e2e only), httptest fake clusters (unit).

**Spec:** `docs/superpowers/specs/2026-12-22-core-tools-parity-design.md`

## Global Constraints

- Specs/plans in English only (repo AGENTS.md). `refs/` is read-only.
- Package direction: domains → `internal/tools/format` → `internal/config`, `internal/opensearch_client`; the aggregator `internal/tools` owns the registry + category tables. No cycles.
- Tests local by default; e2e gated on Docker (skip when unset) so `go test ./...` stays green.
- The four tools: exact names `ClusterHealthTool`, `CountTool`, `ExplainTool`, `MsearchTool`; `MinVersion: 1.0.0` + per-call `CheckVersion(ctx, client.Version{Major:1,Minor:0,Patch:0})`; all reads → `WriteOnly:false, BypassWrite:false`; category `core_tools`.
- Tool descriptions verbatim from the spec §Schemas. Body-validation error verbatim: `Invalid JSON in body parameter: <first 100 chars>...`.
- `go test ./...` green; `go vet ./...` and `gofmt -l .` clean (only files this plan touches).
- **Response format decision (pinned, flagged):** the four tools return the raw response bytes with **no message prefix** — `mcp.NewToolResultText(string(resp))`. This matches Python `tool_generator.py` (`text=json.dumps(response)`, bare). It deliberately diverges from the prefixed house style of hand-written tools (GetClusterState, GenericApi); do NOT add a prefix. Reversible in one line per tool if the maintainer overrides.

## Review Focus

The five input classes most likely to bite, each pinned by a test in the owning task:

1. **GET-with-body on a live cluster** — the spec lists `requestBody` on the GET `_count`/`_msearch`/`_explain` endpoints, and the generator always selects GET; if OpenSearch rejects a body on GET the tool fails. Unit tests use httptest (accepts GET bodies) and cannot catch a server-side rejection. → Pinned by e2e (Task 7) against a live cluster; if rejected, report to the maintainer, do not diverge.
2. **Empty/absent `index` falls back to the no-index endpoint** — `index:""` or missing must hit `GET /_count` / `GET /_msearch` / `GET /_cluster/health`, never `GET //_count`. → Pinned by wrapper tests (Task 1) and handler tests (Tasks 3–4).
3. **Exact-byte body preservation** — the raw-envelope pattern must not round-trip body integers above 2^53 through float64 (the `bodyBytes`/`queryBodyBytes` rationale). → Pinned by a handler test sending a big-integer body and asserting byte-exact capture (Tasks 3–4).
4. **The 11 uncategorized tools stay registered and explicitly enable-able** — they leave `core_tools` but must remain in the catalog and appear when enabled by name/regex. → Pinned by register_test (Task 5): regex sees 47, default `core_tools` sees 9, an explicitly-enabled uncategorized tool (GetClusterState) appears.
5. **Default-visible drops 16→9 with no config change** — a default deployment serves Python's 9. → Pinned by `TestRegistryDefaultFilter` (→9, Task 5) and `cli/run.go` `ConfigLoaded(...,47,0)` (Task 5).

## File Structure

**Create:**
- `internal/tools/cluster/clusterhealth.go` — ClusterHealthTool schema + handler.
- `internal/tools/cluster/clusterhealth_test.go` — handler tests.
- `internal/tools/indices/count.go`, `explain.go`, `msearch.go` — the three tools.
- `internal/tools/indices/generatedbody.go` — shared raw-body extraction + the count/explain JSON and msearch NDJSON finalizers.
- `internal/tools/indices/count_test.go`, `explain_test.go`, `msearch_test.go`, `generatedbody_test.go` — tests.

**Modify (source):**
- `internal/opensearch_client/cluster_group.go` — `+ClusterHealthRaw`.
- `internal/opensearch_client/indices_group.go` — `+CountRaw`, `+ExplainRaw`, `+MsearchRaw`.
- `internal/tools/cluster/constructors.go` — `+NewClusterHealth`.
- `internal/tools/indices/constructors.go` — `+NewCount`, `+NewExplain`, `+NewMsearch`.
- `internal/tools/register.go` — `+4` buildRegistry entries; header/group comments 43→47.
- `internal/tools/filter.go` — `BuiltinCategoryTools` realignment, `builtinCategoryOrder` +memory, comments.
- `internal/config/validate.go` — `builtinCategories()` +`memory`.
- `internal/cli/run.go:133-139` — `ConfigLoaded(...,47,0)` + comment.
- `internal/tools/doc.go:1` — 43→47.

**Modify (tests):** `internal/opensearch_client/cluster_group_test.go`, `indices_group_test.go`; `internal/tools/register_test.go`, `filter_test.go`, `minversion_table_test.go`; `internal/config/validate_test.go`; `internal/mcpserver/transport_test.go`; `internal/cli/run_test.go`; `tests/e2e/e2e_test.go`.

**Modify (docs):** `README.md`, `config.toml.example`, `tests/README.md`, `tests/e2e/README.md`.

## Count-Change Table (the ripple — every value below is pinned)

| Quantity | Old | New | Where |
|---|---|---|---|
| Catalog (buildRegistry) | 43 | **47** | register.go, doc.go, cli/run.go, all catalog tests |
| `core_tools` membership | 16 | **9** | filter.go, register_test, filter_test |
| Distinct tools across category maps | 43 | **36** | filter_test `TestCategoryMapsCoverAllTools` |
| `memory` category | absent | **0 (empty)** | filter.go, filter_test wantSizes |
| Built-in category names (reserved) | 6 | **7** (+memory) | validate.go, validate_test |
| Default-visible (core_tools only) | 16 | **9** | register_test `TestRegistryDefaultFilter` |
| All-categories (4 populated cats) | 43 | **36** | (tests switch to regex — see below) |
| Write filter `AllowWrite:false` | 27 | **31** (47−16) | register_test `TestRegistryWriteFilter` |
| `allow_write_categories` exempt | 38 | **42** (47−5) | register_test `TestRegistryAllowWriteCategoriesExempt` |
| Version gate @2.19.0 (regex) | 17 | **21** (47−26) | register_test `TestVersionGateOldCluster` |
| Version gate fail-open / full catalog | 43 | **47** | register_test, transport_test, run_test, e2e |
| `ConfigLoaded` tool count | 43 | **47** | cli/run.go |

**Full-catalog test config decision (pinned):** every register_test that previously enabled `allCategories` to see the whole catalog switches to `EnabledToolsRegex: []string{".*"}` (Python's fixture approach, spec decision 6), because the 11 uncategorized tools belong to no category. The `allCategories` package var becomes unused → delete it. `TestRegistryDefaultFilter` keeps `EnabledCategories:&["core_tools"]` (it is the default-visibility test) → 9.

---

### Task 1: Client wrappers for the four endpoints

**Files:**
- Modify: `internal/opensearch_client/cluster_group.go` (add `ClusterHealthRaw`)
- Modify: `internal/opensearch_client/indices_group.go` (add `CountRaw`, `ExplainRaw`, `MsearchRaw`)
- Test: `internal/opensearch_client/cluster_group_test.go`, `internal/opensearch_client/indices_group_test.go`

**Interfaces:**
- Produces (all `([]byte, error)`, all issue **GET** via `c.coreRaw(ctx, http.MethodGet, coreReq{...})`; `coreReq`/`coreRaw` live in `core_group.go`, same package):
  - `func (c *Client) ClusterHealthRaw(ctx context.Context, index string) ([]byte, error)` — path `/_cluster/health`; if `index != ""` → `/_cluster/health/`+`url.PathEscape(index)`. No body.
  - `func (c *Client) CountRaw(ctx context.Context, index string, body []byte) ([]byte, error)` — path `/_count`; if `index != ""` → `/`+`url.PathEscape(index)+`/`_count`. `body` attached (sent on GET).
  - `func (c *Client) ExplainRaw(ctx context.Context, index, id string, body []byte) ([]byte, error)` — path `/`+`url.PathEscape(index)+`/`_explain/`+`url.PathEscape(id). `body` attached.
  - `func (c *Client) MsearchRaw(ctx context.Context, index string, body []byte) ([]byte, error)` — path `/_msearch`; if `index != ""` → `/`+`url.PathEscape(index)+`/`_msearch`. `body` attached.
- The wrappers do NOT use `GenericAPIRaw` (it drops GET bodies). They build `coreReq{path: ..., body: ...}` and call `coreRaw`. Comment each: "GET per the generator's endpoint selection (spec §Endpoint selection); body rides on the GET request."

- [ ] **Step 1: Write the failing wrapper tests**

In `indices_group_test.go` add a table test `TestIndicesGeneratedWrappers` modeled on `TestIndicesWrappers` (same httptest harness), but the harness must read `r.Body` for **every** method (the existing one reads only for POST) and assert the request body when a `wantBody` field is set. Cases:
  - `CountRaw no index` → path `/_count`, method GET, body empty.
  - `CountRaw with index` → path `/my-index/_count`, method GET, body `{"query":{"term":{"x":{"value":12345678901234567890}}}}` (assert byte-exact — Review Focus 3).
  - `ExplainRaw` → path `/my-index/_explain/1`, method GET, body present.
  - `MsearchRaw no index` → path `/_msearch`, method GET, NDJSON body.
  - `MsearchRaw with index` → path `/my-index/_msearch`, method GET.
  - An index needing escaping (e.g. `my index` → `my%20index` in the path) — Review Focus 2/path-escape.

In `cluster_group_test.go` add `ClusterHealthRaw` cases (follow that file's existing table pattern): no index → `/_cluster/health`; with index → `/_cluster/health/my-index`; method GET; no body.

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/opensearch_client/ -run 'TestIndicesGeneratedWrappers|ClusterHealth' -v`
Expected: FAIL — `c.CountRaw undefined` (or similar).

- [ ] **Step 3: Implement the four wrappers**

Add the four methods exactly per the Interfaces block. Path construction: `index != ""` selects the indexed path. Use `url.PathEscape` on each path segment (house ruling; Python interpolates raw — noted deviation). Attach `body` via `coreReq{path: p, body: body}`; call `c.coreRaw(ctx, http.MethodGet, req)`.

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/opensearch_client/ -run 'TestIndicesGeneratedWrappers|ClusterHealth' -v`
Expected: PASS. Then `go test ./internal/opensearch_client/` green.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/cluster_group.go internal/opensearch_client/indices_group.go internal/opensearch_client/cluster_group_test.go internal/opensearch_client/indices_group_test.go
git commit -m "feat(client): raw GET wrappers for count/explain/msearch/cluster-health"
```

---

### Task 2: ClusterHealthTool

**Files:**
- Create: `internal/tools/cluster/clusterhealth.go`
- Modify: `internal/tools/cluster/constructors.go`
- Test: `internal/tools/cluster/clusterhealth_test.go`

**Interfaces:**
- Consumes: `client.ClusterHealthRaw` (Task 1); the cluster package's `fakeCluster`/`startCluster(t, version, bodies map[string]string)`/`call(t, handler, c, args)`/`textOf` helpers (testhelpers_test.go); `format.ToolError`; `require`-style nil-client check.
- Produces:
  - `const ToolNameClusterHealth = "ClusterHealthTool"`
  - `func toolClusterHealth() mcp.Tool`
  - `func toolClusterHealthHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error)`
  - `func NewClusterHealth(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc)` (cluster group takes only the client — see constructors.go).

- [ ] **Step 1: Write the failing tests** (`clusterhealth_test.go`, package `cluster`)

Use `startCluster(t, "", map[string]string{"/_cluster/health": `{"status":"green"}`, "/_cluster/health/my-index": `{"status":"green","index":"my-index"}`})` and `call(t, toolClusterHealthHandler, fc.client(t), args)`:
  - `TestClusterHealthNoIndex`: args `{}` → hits `/_cluster/health`, text == `{"status":"green"}` (bare — Global Constraints). Assert `fc.lastRequest(t).Path == "/_cluster/health"` and `.Method == "GET"`.
  - `TestClusterHealthWithIndex`: args `{"index":"my-index"}` → path `/_cluster/health/my-index`, text == that body.
  - `TestClusterHealthNilClientIsToolError`: `call(t, toolClusterHealthHandler, nil, ...)` → isError.
  - `TestClusterHealthOldVersion`: `startCluster(t, "0.9.0", ...)` → CheckVersion message (mirror `getclusterstate_test.go`'s version-rejection test).

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/tools/cluster/ -run TestClusterHealth -v`
Expected: FAIL — `toolClusterHealthHandler undefined`.

- [ ] **Step 3: Implement** (`clusterhealth.go`, mirror `getclusterstate.go` structure)

`toolClusterHealth()`: `mcp.NewTool(ToolNameClusterHealth, mcp.WithDescription("Returns basic information about the health of the cluster."), mcp.WithString("index", mcp.Description("Limit the health information to the specified indices")))`.
`toolClusterHealthHandler`: nil-client check → `NewToolResultError("no cluster client")`; `CheckVersion(ctx, 1.0.0)` → `format.ToolError("", err)`; `index := tcr.GetString("index", "")`; `body, err := c.ClusterHealthRaw(ctx, index)`; on err → `format.ToolError("", err)`; **return `mcp.NewToolResultText(string(body))` — bare, no prefix** (Global Constraints).

`constructors.go`: add `NewClusterHealth` following `NewGetClusterState` exactly.

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/tools/cluster/ -run TestClusterHealth -v` → PASS; `go test ./internal/tools/cluster/` green.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/cluster/clusterhealth.go internal/tools/cluster/clusterhealth_test.go internal/tools/cluster/constructors.go
git commit -m "feat(cluster): ClusterHealthTool (generated core-tool parity)"
```

---

### Task 3: CountTool + ExplainTool (shared body finalizer)

**Files:**
- Create: `internal/tools/indices/generatedbody.go`, `count.go`, `explain.go`
- Modify: `internal/tools/indices/constructors.go`
- Test: `internal/tools/indices/generatedbody_test.go`, `count_test.go`, `explain_test.go`

**Interfaces:**
- Consumes: `client.CountRaw`/`ExplainRaw` (Task 1); the indices `fakeCluster`/`startCluster`/`setCatExtra`/`requests` helpers (listindex_test.go) — **extended in Step 1 below with a `lastBody` capture**; `requireIndex` (require.go); `format.ToolError`.
- Produces (in `generatedbody.go`):
  - `func rawBodyField(tcr mcp.CallToolRequest) (json.RawMessage, bool)` — extracts `"body"` from the raw envelope (`GetRawArguments`, the `bodyBytes` pattern in core/genericapi.go); returns `(nil,false)` when absent/null. Falls back to `GetArguments` for direct in-process calls.
  - `func jsonBody(raw json.RawMessage, present bool) ([]byte, error)` — the count/explain finalizer: `!present` → `(nil,nil)`; raw is a JSON string → decode; `strings.TrimSpace(s)==""` → `(nil,nil)`; else `json.Valid([]byte(s))` must hold, otherwise `fmt.Errorf("Invalid JSON in body parameter: %s...", truncate(s,100))`; return `[]byte(s)`. Raw is an object/array → return `raw` byte-exact.
  - `const toolNameCount = "CountTool"` lives in count.go; `ToolNameCount`, `ToolNameExplain` exported.
- Tool constants/handlers/constructors: `ToolNameCount`, `ToolNameExplain`; `toolCountHandler`, `toolExplainHandler`; `NewCount(c *client.Client, cfg Config)`, `NewExplain(c *client.Client, cfg Config)` (indices constructors take `cfg Config` uniformly even when unused — see NewListIndex).

- [ ] **Step 1: Extend the indices test helpers (additive)**

(a) **Body capture** — in `listindex_test.go`'s `fakeCluster.handle`: read `r.Body` once at the top into `reqBody`, store `fc.lastBody = string(reqBody)` (mutex), and change the existing POST `_search` branch to set `fc.lastSearchBody = string(reqBody)` from the same read (remove its own `buf.ReadFrom`, which would otherwise see an empty body). Add field `lastBody string` + accessor `func (fc *fakeCluster) body() string`. Additive — existing indices tests are unaffected (lastSearchBody still populated identically).

(b) **Raw-envelope call helper** — add `callRaw(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) (string, bool)` to the indices testhelpers, copying the core package's `call` (core/testhelpers_test.go:105): marshal `args` into `tcr.Params.RawArguments` AND unmarshal into `tcr.Params.Arguments`. The generated tools read the body via `GetRawArguments` (the production wire path); the map-only `call`/`callShards` helpers would exercise the fallback and lose byte-exactness for integers above 2^53 (Review Focus 3), so the count/explain/msearch tests use `callRaw`.

Verify `go test ./internal/tools/indices/` still green before continuing.

- [ ] **Step 2: Write the failing tests**

`generatedbody_test.go` (pure, no HTTP) — table for `jsonBody`:
  - absent → `(nil,nil)`; empty string `""` → `(nil,nil)`; whitespace `"  "` → `(nil,nil)`;
  - valid JSON string `"{\"query\":{\"match_all\":{}}}"` → those bytes;
  - object `{"query":{"x":1}}` → byte-exact passthrough;
  - invalid JSON string `"{not json"` → error containing `Invalid JSON in body parameter:`;
  - **big integer** `"{\"value\":12345678901234567890}"` → output bytes contain the exact digit run (Review Focus 3).

`count_test.go` / `explain_test.go` (package `indices`, use `startCluster` + `setCatExtra` + `callRaw`):
  - Count no index → `setCatExtra("/_count", `{"count":2}`)`, args `{}` → path `/_count`, text == `{"count":2}` (bare).
  - Count with index + body → `setCatExtra("/my-index/_count", ...)`, args `{"index":"my-index","body":"{\"query\":{\"match_all\":{}}}"}` → path `/my-index/_count`, `fc.body()` contains `match_all`.
  - Count invalid body → args body `"{oops"` → isError, message contains `Invalid JSON in body parameter:`.
  - Count nil client → isError.
  - Explain (index+id+body required) → `setCatExtra("/my-index/_explain/1", ...)`; missing `id` → isError; missing `body` → isError (`'body' field is required`); full args → path `/my-index/_explain/1`, body captured.
  - Explain old version (0.9.0) → CheckVersion message.

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/tools/indices/ -run 'TestCount|TestExplain|TestJsonBody|TestRawBodyField' -v` → FAIL (undefined).

- [ ] **Step 4: Implement**

`generatedbody.go`: `rawBodyField` + `jsonBody` per Interfaces (raw-envelope pattern from core/genericapi.go `bodyBytes`; `truncate` = first 100 runes/bytes).
`count.go`: `const ToolNameCount = "CountTool"`; `toolCount()` schema — description `"Returns number of documents matching a query."`, `index` (string, optional, description "The name or pattern of the index to count documents in"), `body` (`mcp.WithAny`, optional, description "Request body"). `toolCountHandler`: nil check; `CheckVersion(1.0.0)`; `rawBodyField` → `jsonBody` (on err → `format.ToolError("", err)`); `index := tcr.GetString("index","")`; `c.CountRaw(ctx, index, body)`; **return bare `string(resp)`**.
`explain.go`: `const ToolNameExplain = "ExplainTool"`; schema — description `"Returns information about why a specific document matches (or doesn't match) a query."`, `index` (required), `id` (required), `body` (`WithAny`, required, description "Request body containing the query to explain."). Handler: nil check; `CheckVersion`; `requireIndex`; `id` via `tcr.RequireString("id")` (error → tool result); body required — if `!present` → `NewToolResultError("'body' field is required: the request body")`; `jsonBody`; `c.ExplainRaw(ctx, index, id, body)`; bare return.
`constructors.go`: add `NewCount`/`NewExplain` following `NewSearchIndex`'s shape (cfg unused).

- [ ] **Step 5: Run to verify pass**

Run: `go test ./internal/tools/indices/ -run 'TestCount|TestExplain|TestJsonBody|TestRawBodyField' -v` → PASS; `go test ./internal/tools/indices/` green.

- [ ] **Step 6: Commit**

```bash
git add internal/tools/indices/generatedbody.go internal/tools/indices/generatedbody_test.go internal/tools/indices/count.go internal/tools/indices/count_test.go internal/tools/indices/explain.go internal/tools/indices/explain_test.go internal/tools/indices/constructors.go internal/tools/indices/listindex_test.go
git commit -m "feat(indices): CountTool + ExplainTool with shared JSON body finalizer"
```

---

### Task 4: MsearchTool (NDJSON body)

**Files:**
- Create: `internal/tools/indices/msearch.go` (+ NDJSON finalizer in `generatedbody.go`)
- Modify: `internal/tools/indices/constructors.go`, `internal/tools/indices/generatedbody.go`
- Test: `internal/tools/indices/msearch_test.go` (+ cases in `generatedbody_test.go`)

**Interfaces:**
- Consumes: `client.MsearchRaw` (Task 1); `rawBodyField` (Task 3); indices fake cluster.
- Produces:
  - `func ndjsonBody(raw json.RawMessage, present bool) ([]byte, error)` in `generatedbody.go` — the msearch finalizer (algorithm below).
  - `const ToolNameMsearch = "MsearchTool"`; `toolMsearchHandler`; `NewMsearch(c *client.Client, cfg Config)`.

- [ ] **Step 1: Write the failing tests**

`generatedbody_test.go` — table for `ndjsonBody` (the pinned algorithm):
  - JSON-array string `"[{\"index\":{\"_index\":\"i\"}},{\"query\":{\"match_all\":{}}}]"` → two NDJSON lines each ending `\n`: `{"index":{"_index":"i"}}\n{"query":{"match_all":{}}}\n`.
  - NDJSON string (not JSON-parseable as a whole, e.g. `"{\"a\":1}\n{\"b\":2}"`) → returned with a trailing `\n` ensured (already ends with `\n` → unchanged; missing → appended).
  - JSON string that parses to a non-array (e.g. `"{\"a\":1}"`) → treated as NDJSON text, trailing `\n` ensured.
  - raw array (object form, starts `[`) → NDJSON lines.
  - raw object (starts `{`) → byte-exact passthrough (no NDJSON conversion).
  - **big integer inside an array element** preserved byte-exact (Review Focus 3).

`msearch_test.go` (package `indices`, use `startCluster` + `setCatExtra` + `callRaw`):
  - Msearch no index + array body → path `/_msearch`, `fc.body()` == expected NDJSON.
  - Msearch with index → path `/my-index/_msearch`.
  - Msearch missing body → isError (`'body' field is required`).
  - Msearch invalid → still sends (NDJSON path never "validates" — an unparseable string is NDJSON text); assert it reaches the server.
  - Msearch nil client → isError; old version → CheckVersion message.

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/tools/indices/ -run 'TestMsearch|TestNdjsonBody' -v` → FAIL.

- [ ] **Step 3: Implement**

`ndjsonBody(raw, present)` (mirror Python `process_body` for MsearchTool, tool_generator.py:144-169):
  - `!present` → `(nil,nil)` (handler enforces required separately).
  - If `raw` is a JSON string (first byte `"`): decode to `s`; `var arr []json.RawMessage; if json.Unmarshal([]byte(s), &arr) == nil` → build NDJSON: `bytes.Buffer`, for each element `w.Write(element); w.WriteByte('\n')` (elements byte-exact); return. Else (not an array, or parse failed) → return `s` with trailing `\n` ensured.
  - Else if `raw` starts with `[` (array object form): `json.Unmarshal(raw, &arr)`; same NDJSON build.
  - Else (object form): return `raw` byte-exact.

`msearch.go`: `const ToolNameMsearch = "MsearchTool"`; schema — description `"Allows to execute several search operations in one request."`, `index` (string, optional), `body` (`WithAny`, **required**, description = the verbatim `BODY_DESCRIPTIONS['msearch']` string from the spec §Schemas). Handler: nil check; `CheckVersion(1.0.0)`; `rawBodyField`; if `!present` → `NewToolResultError("'body' field is required: the request body")`; `ndjsonBody` (err → `format.ToolError`); `index := tcr.GetString("index","")`; `c.MsearchRaw(ctx, index, body)`; bare return.
`constructors.go`: add `NewMsearch`.

- [ ] **Step 4: Run to verify pass**

Run: `go test ./internal/tools/indices/ -run 'TestMsearch|TestNdjsonBody' -v` → PASS; `go test ./internal/tools/indices/` green.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/indices/msearch.go internal/tools/indices/msearch_test.go internal/tools/indices/generatedbody.go internal/tools/indices/generatedbody_test.go internal/tools/indices/constructors.go
git commit -m "feat(indices): MsearchTool with NDJSON body conversion"
```

---

### Task 5: Register the four tools + realign all categories

**Files:**
- Modify: `internal/tools/register.go`, `internal/tools/filter.go`, `internal/config/validate.go`, `internal/cli/run.go`, `internal/tools/doc.go`
- Test: `internal/tools/register_test.go`, `filter_test.go`, `minversion_table_test.go`, `internal/config/validate_test.go`, `internal/mcpserver/transport_test.go`, `internal/cli/run_test.go`, `tests/e2e/e2e_test.go` (config + TestListTools only)

**Interfaces:**
- Consumes: `indices.ToolNameCount/Explain/Msearch`, `cluster.ToolNameClusterHealth`, `indices.NewCount/NewExplain/NewMsearch`, `cluster.NewClusterHealth` (Tasks 2–4).
- Produces: the corrected catalog (47) and category tables.

- [ ] **Step 1: Realign the category tables** (`filter.go`)

Replace `BuiltinCategoryTools` (lines 23-48) with:
```go
"core_tools": {
    "ListIndexTool", "IndexMappingTool", "SearchIndexTool", "GetShardsTool",
    "ClusterHealthTool", "CountTool", "ExplainTool", "MsearchTool",
    "GenericOpenSearchApiTool",
},
"memory":          {},
"search_relevance": { /* unchanged 19 */ },
"agentic_memory":  { /* unchanged 7 */ },
"observability":   builtinObservabilityTools,
"skills":          builtinSkillsTools,
"analytics":       append(append([]string{}, builtinObservabilityTools...), builtinSkillsTools...),
```
and `builtinCategoryOrder` (lines 54-56) to `"core_tools", "memory", "search_relevance", "agentic_memory", "observability", "skills", "analytics"`. Update the two doc comments: `memory`/`skills` are empty because their tools are not ported (memory needs AWS; skills not ported); the order is Python's full `BUILTIN_CATEGORY_TOOLS` iteration order (no longer "minus memory").

- [ ] **Step 2: Reserve `memory`** (`validate.go:15-17`)

`builtinCategories()` → `[]string{"core_tools", "memory", "search_relevance", "agentic_memory", "observability", "skills", "analytics"}`.

- [ ] **Step 3: Register the four tools** (`register.go` buildRegistry)

Add four entries in the core_tools groups, each `MinVersion: client.Version{Major:1,Minor:0,Patch:0}`, no `WriteOnly`/`BypassWrite`:
```go
{Name: indices.ToolNameCount,    MinVersion: client.Version{Major:1,Minor:0,Patch:0}, NewTool: bindIndices(indices.NewCount)},
{Name: indices.ToolNameExplain,  MinVersion: client.Version{Major:1,Minor:0,Patch:0}, NewTool: bindIndices(indices.NewExplain)},
{Name: indices.ToolNameMsearch,  MinVersion: client.Version{Major:1,Minor:0,Patch:0}, NewTool: bindIndices(indices.NewMsearch)},
{Name: cluster.ToolNameClusterHealth, MinVersion: client.Version{Major:1,Minor:0,Patch:0}, NewTool: bindClient(cluster.NewClusterHealth)},
```
Update the header comment (line 17: "all 43 tools" → 47) and the indices/cluster group comments.

- [ ] **Step 4: Update the count-pinning tests**

- `minversion_table_test.go`: add the four names to the `1.0.0` group (the `{client.Version{Major:1,...}, []string{...}}` entry). The `len(specs)==len(want)` check follows automatically.
- `register_test.go`: delete the `allCategories` var; switch `TestRegistryAllCategories` (rename `TestRegistryFullCatalog`), `TestRegistryCategoryStamping`, `TestRegistryWriteFilter`, `TestRegistryAllowWriteCategoriesExempt`, `TestVersionGateOldCluster`, `TestVersionGateProbeFailure`, `TestVersionGateFullCatalog` to `EnabledToolsRegex: []string{".*"}`. Expected counts per the Count-Change Table: FullCatalog 47, WriteFilter 31, AllowWriteCategoriesExempt 42, VersionGateOldCluster 21, ProbeFailure 47, FullCatalog 47. `TestRegistryDefaultFilter`: keep `EnabledCategories:&["core_tools"]`, expect **9**. Add a case to `TestCategoryStampResolution` (filter_test.go): an uncategorized tool (e.g. `cluster.ToolNameGetClusterState`) with `Config{}` stamps `""`.
- `filter_test.go` `TestCategoryMapsCoverAllTools`: distinct count `43`→`36`; `domainTools` list += the four new constants (`indices.ToolNameCount/Explain/Msearch`, `cluster.ToolNameClusterHealth`) and `len(domainTools)` `43`→`47`; the per-tool `want` becomes **0** for the 11 uncategorized tools (GetClusterState, GetNodes, CatNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights, ListClusters, GetIndexInfo, GetIndexStats, GetSegments, GetAllocation), **1** for the rest, **2** for PPLQuery; `wantSizes` → `core_tools:9, memory:0, search_relevance:19, agentic_memory:7, observability:1, skills:0, analytics:1`. The `analytics == observability ∪ skills` check is unchanged.
- `validate_test.go` `TestValidateReservedCategoriesTrackBuiltInNames`: add `"memory"` to the reserved list (line 74).
- `transport_test.go:116`, `run_test.go:458`: `43`→`47`; switch their config to `EnabledToolsRegex: []string{".*"}` if they used categories; update the error messages' "(all four enabled categories...)" wording.
- `cli/run.go:139`: `ConfigLoaded(log, cfg.Server.Transport, 47, 0)`; update the comment (indices 11 + cluster 8 + search 19 + core 2 + agentic 7 = 47; default core_tools set is 9; "built-in six"→"seven").
- `doc.go:1`: "all 43 tools" → "all 47 tools".
- `tests/e2e/e2e_test.go`: config TOML (line 89-90) → replace `enabled_categories = [...]` with `enabled_tools_regex = [".*"]`; `TestListTools` `43`→`47`; update the SetupSuite comment (lines 77-79).

- [ ] **Step 5: Run to verify pass**

Run: `go test ./internal/tools/ ./internal/config/ ./internal/mcpserver/ ./internal/cli/ -v` → PASS. Then `go test ./...` → GREEN (e2e skips without Docker). `go vet ./...` clean.

- [ ] **Step 6: Commit**

```bash
git add internal/tools/register.go internal/tools/filter.go internal/config/validate.go internal/cli/run.go internal/tools/doc.go internal/tools/register_test.go internal/tools/filter_test.go internal/tools/minversion_table_test.go internal/config/validate_test.go internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools): register four core tools + realign categories with Python reference"
```

---

### Task 6: Documentation

**Files:**
- Modify: `README.md`, `config.toml.example`, `tests/README.md`, `tests/e2e/README.md`

**Interfaces:** consumes nothing; updates prose to the new counts.

- [ ] **Step 1: Update README.md**

Package table: indices row → "11 reads: … + Count, Explain, Msearch"; cluster row → "8 reads: … + ClusterHealth". "Catalog total: 43" → 47. "Default visible set … core_tools" → 9. Built-in categories line → `core_tools` (9), `search_relevance` (19), `agentic_memory` (7), `observability` (1), `analytics` (1), `memory` (0), `skills` (0). Add a sentence: the 11 indices/cluster reads (GetClusterState, GetNodes, …) are registered but in no built-in category — enable them explicitly via `enabled_tools`/regex. Update any "16 core_tools" / "43" mentions (grep `43` and `16`).

- [ ] **Step 2: Update config.toml.example**

The built-in-names comment (lines 73-75) → include `memory`. Any category-count comment → 9/47.

- [ ] **Step 3: Update tests/README.md + tests/e2e/README.md**

"the default policy serves only the 16 core_tools" → 9; "full 43-tool catalog" → 47; the suite config now enables via regex (matches e2e_test.go).

- [ ] **Step 4: Verify + commit**

Run: `grep -rn "43 tools\|16 core_tools\|core_tools (16)" README.md tests/ config.toml.example` → no stale hits.
```bash
git add README.md config.toml.example tests/README.md tests/e2e/README.md
git commit -m "docs: core-tools parity counts and category list"
```

---

### Task 7: e2e coverage for the four tools

**Files:**
- Modify: `tests/e2e/` (add the four tools' calls to the appropriate suite file — `indices_test.go` for Count/Explain/Msearch, `cluster_test.go` for ClusterHealth, or a new `coregenerated_test.go`)

**Interfaces:** consumes the registered tools + the seeded dev index (`seedDevIndex`, registry-servers.csv) + `s.callTool`/`resultText` helpers.

- [ ] **Step 1: Write the e2e tests** (Docker-gated; skip when Docker absent)

- `ClusterHealthTool`: call `{}` → response contains `"status"`. (Validates Review Focus 1: GET with no body.)
- `CountTool`: call `{"index":"<seeded>"}` → contains `"count"`. Also `{"index":"<seeded>","body":"{\"query\":{\"match_all\":{}}}"}` → **validates GET-with-body against the live cluster** (Review Focus 1) — if the cluster rejects a body on GET, this fails; capture the error and report to the maintainer, do not switch to POST silently.
- `ExplainTool`: seed a known doc id (or use `_search` to fetch one), call with index+id+body → contains `"explanation"` or `"matched"`.
- `MsearchTool`: call with an NDJSON array body (two queries) → response is an array of two results.

Use bare-JSON assertions (the tools return raw bytes, no prefix): assert with `strings.Contains(text, "\"count\"")` etc., not a message prefix.

- [ ] **Step 2: Run (requires Docker)**

Run: `IT_OPENSEARCH_URL=... go test ./tests/e2e/ -run 'TestCount|TestExplain|TestMsearch|TestClusterHealth' -v` (or the suite's env). Expected: PASS against a live 3.x cluster. Without Docker: suite skips, `go test ./...` stays green.

- [ ] **Step 3: Commit**

```bash
git add tests/e2e/
git commit -m "test(e2e): cover the four generated core tools against a live cluster"
```

---

## Self-Review Notes

- **Spec coverage:** four tools (Tasks 1–4), category realignment + memory + reserved name (Task 5), all count ripple (Task 5), docs (Task 6), e2e + GET-with-body risk (Task 7), default-visible 16→9 (Task 5 Step 4), Review Focus 1–5 each mapped to a test. No spec section without a task.
- **Type consistency:** wrapper signatures, `ToolName*` constants, constructor shapes (`NewClusterHealth(c)`; `NewCount/Explain/Msearch(c, cfg Config)`), and `coreReq`/`coreRaw` usage are consistent across tasks. `ndjsonBody`/`jsonBody`/`rawBodyField` defined in Task 3/4 and consumed by the handlers.
- **Known builder freedom:** exact helper-internal naming in `generatedbody.go` (beyond the pinned signatures), e2e file placement, and the precise house phrasing of the required-body error (must contain `'body' field is required`).
- **Flagged for maintainer at handoff:** the bare-response decision (Global Constraints) and the `memory` empty-category decision (spec decision 4) — both reversible, both pinned here so the implementer does not guess.
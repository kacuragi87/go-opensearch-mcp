# Core Tools Group (PPL + Generic API) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the `core` tool domain — `PPLQueryTool` and `GenericOpenSearchApiTool` — with client wrappers, handler unit tests, and e2e wire tests; registered tool count 34 → 36.

**Architecture:** Mirror the cluster/search slices exactly: raw-request client wrappers in `internal/opensearch_client/core_group.go` (the SDK has no typed method for `/_plugins/_ppl`, and the generic tool must send arbitrary method/path), one file per tool in `internal/tools/core/`, `Register(s, c)` wired from the aggregator `internal/tools/register.go`. No new config keys; no write policy (deferred per standing ruling).

**Tech Stack:** Go 1.27, `github.com/mark3labs/mcp-go` (server + client), `github.com/opensearch-project/opensearch-go/v4`, testify (e2e), httptest (unit), testcontainers (e2e).

**Spec:** `docs/superpowers/specs/2026-12-19-tools-core-design.md`

## Global Constraints

- Tool names are a contract and must be exported as constants used by every test (binding ruling 2026-12-15): `ToolNamePPLQuery = "PPLQueryTool"`, `ToolNameGenericOpenSearchAPI = "GenericOpenSearchApiTool"`.
- No new TOML/config keys; `core.Register(s, c)` takes no cfg (the group has no settings).
- Write policy (`allow_write`) is NOT implemented — both tools register unconditionally (binding ruling; the CLI policy slice owns it).
- Version gates: PPL 2.0.0, generic API 1.0.0, via `CheckVersion` (fail-open on probe error).
- Raw bytes verbatim in messages (indices/cluster precedent); errors through `format.ToolError("", err)`.
- Live-cluster tests live ONLY in `tests/e2e/` — no gated integration tests (ruling 2026-12-19: IT_OPENSEARCH_URL scaffolding was removed).
- Tool count 34 → 36 in `internal/mcpserver/transport_test.go`, `internal/cli/run_test.go`, `tests/e2e/e2e_test.go` — fix BOTH the comparison and the Errorf message in each (cluster-slice lesson).
- Pre-existing unformatted files (e.g. `internal/config/toml.go`, `internal/mcpserver/server.go`) stay untouched.

## Review Focus

The spec implies these failure modes; each gets its test in the owning task:

1. **PPL `format` param**: `format=jdbc` (the default) must NOT send `?format=`; `csv`/`raw` must send `?format=csv`/`?format=raw` — pinned by the Task 1 table test.
2. **PPL version gate**: a cluster below 2.0.0 is rejected with the CheckVersion message — pinned by Task 2.
3. **Generic tool method/path validation**: an invalid method or a path not starting with `/` is a tool error, not a panic or silent success — pinned by Task 3.
4. **Generic tool body only for POST/PUT/PATCH**: a body given with GET must not be sent — pinned by Task 1 (wire-level).
5. **Unreachable/missing client**: nil client → `no cluster client` error — pinned by Task 2/3 (nil-client test) per the established pattern.

---

### Task 1: Client wrappers `core_group.go` + table test

**Files:**
- Create: `internal/opensearch_client/core_group.go`
- Create: `internal/opensearch_client/core_group_test.go`

**Interfaces:**
- Consumes: `doRaw` (client.go), `Error`/`ErrNotFound`/`ErrUpstream` (errors.go) — all existing.
- Produces: `func (c *Client) PPLQueryRaw(ctx context.Context, query, format string) ([]byte, error)` and `func (c *Client) GenericAPIRaw(ctx context.Context, method, path string, query url.Values, body []byte, headers map[string]string) ([]byte, error)`, used by Tasks 2–3.

- [ ] **Step 1: Write the failing test** `internal/opensearch_client/core_group_test.go`

Table-driven (cluster_group_test.go pattern): an httptest server records method/path/query/body and answers a fixed body; each case asserts method, path, query, body-bytes-verbatim. Cases:

- `PPLQueryRaw("source=dev | head 1", "jdbc")` → POST `/_plugins/_ppl`, no query param (jdbc is the default and must not be sent), body `{"query":"source=dev | head 1"}`.
- `PPLQueryRaw("source=dev | head 1", "csv")` → POST `/_plugins/_ppl`, query `format=csv`, same body.
- `GenericAPIRaw(GET, "/_cat/indices", nil, nil, nil)` → GET `/_cat/indices`, no body.
- `GenericAPIRaw(POST, "/dev/_doc", url.Values{"q":{"a"}}, []byte(`{"title":"x"}`), map[string]string{"X-Test":"1"})` → POST `/dev/_doc`, query `q=a`, body sent, header `X-Test: 1`.
- `GenericAPIRaw(GET, "/dev/_search", nil, []byte(`{"query":{"match_all":{}}}`), nil)` → GET, body NOT sent (GET must not carry a body — Review Focus 4).

Plus `TestCoreWrappersErrorMapping` (cluster_group_test.go pattern): 404 error body → `errors.As` → `*Error` with `Type == ErrNotFound`, `Status == 404`, for both wrappers.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/opensearch_client/ -run TestCoreWrappers -v`
Expected: build failure — `c.PPLQueryRaw`/`c.GenericAPIRaw` undefined.

- [ ] **Step 3: Implement `internal/opensearch_client/core_group.go`**

A `coreReq` type (path + body + headers + query) implementing `opensearch.Request` (the `searchReq`/`insightsReq` pattern): `GetRequest(method)` builds `http.NewRequest`, sets `Content-Type: application/json`, appends `?` + query string when query is non-empty, copies headers. Two wrappers, both through `doRaw` + `io.ReadAll(resp.Body)`:

- `PPLQueryRaw`: body `{"query":<query>}` JSON-encoded (query is a string; `json.Marshal` of `map[string]any{"query": query}`); `?format=<format>` appended ONLY when `format != "jdbc"` (Python helper.py:1301-1304 — jdbc is the default and sends no param).
- `GenericAPIRaw`: path and query used as given; body attached only when non-nil (the wrapper sends whatever the tool hands it; the tool decides GET-vs-body).

Doc comments in the cluster_group.go style (one line of why).

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/opensearch_client/ -run TestCoreWrappers -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/core_group.go internal/opensearch_client/core_group_test.go
git commit -m "feat(opensearch_client): core group wrappers PPLQueryRaw + GenericAPIRaw"
```

---

### Task 2: `internal/tools/core` package — PPLQueryTool

**Files:**
- Create: `internal/tools/core/testhelpers_test.go` (copy of cluster's fakeCluster + call/textOf/clientNewVersionBroken, package `core`)
- Create: `internal/tools/core/pplquery.go`
- Create: `internal/tools/core/pplquery_test.go`
- Modify: `internal/tools/register.go` (add `core.Register(s, c)`)
- Modify: `internal/tools/register.go` import block

**Interfaces:**
- Consumes: `c.PPLQueryRaw` (Task 1), `format.ToolError`, `client.CheckVersion`, `mcp.WithString/DefaultString/Required/Description`.
- Produces: `const ToolNamePPLQuery = "PPLQueryTool"`, `func Register(s *mcpgo.MCPServer, c *client.Client)` (Task 4 wires it; e2e Task 5 uses the constant).

- [ ] **Step 1: Write the failing tests** `internal/tools/core/pplquery_test.go` (cluster getclusterstate_test.go pattern):

- `TestPPLQueryTool`: fake cluster answers `/_plugins/_ppl` with `{"schema":[],"datarows":[["a"]]}`; call handler with `{"query":"source=dev | head 1"}` → text `PPL query results:\n{"schema":[],"datarows":[["a"]]}`, not isError; last request path `/_plugins/_ppl`, method POST, query empty (jdbc default sends no param).
- `TestPPLQueryToolFormatCSV`: same with `{"format":"csv"}` → last request query `format=csv`.
- `TestPPLQueryToolVersionGate`: fake cluster version `1.9.0` → isError containing `below the required 2.0.0`.
- `TestPPLQueryToolNilClient`: nil client → `no cluster client`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/core/ -run TestPPLQuery -v`
Expected: build failure — package/`ToolNamePPLQuery` undefined.

- [ ] **Step 3: Implement `internal/tools/core/pplquery.go` + `testhelpers_test.go`**

Copy `internal/tools/cluster/testhelpers_test.go` verbatim into package `core` (fakeCluster, startCluster, call, textOf, clientNewVersionBroken, opensearchConfigFor — the cluster helpers are self-contained).

`pplquery.go`: `const ToolNamePPLQuery = "PPLQueryTool"`; `toolPPLQuery()` with description ported from the Python registry (PPL pipe syntax, filtering/aggregation/sorting/dedup/fields), `query` (string, required), `format` (string, default `jdbc`); handler: nil-client guard → `CheckVersion(ctx, client.Version{Major: 2, Minor: 0, Patch: 0})` → `query := tcr.GetString("query", "")` → `format := tcr.GetString("format", "jdbc")` → `c.PPLQueryRaw(ctx, query, format)` → `mcp.NewToolResultText("PPL query results:\n" + string(body))`. Errors via `format.ToolError("", err)`. Register wires `toolPPLQuery` → `toolPPLQueryHandler` (register.go in this task).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/core/ -run TestPPLQuery -v`
Expected: PASS.

- [ ] **Step 5: Wire the aggregator + bump counts (34 → 36)**

- `internal/tools/register.go`: add import `"github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"` and `core.Register(s, c)` after `search.Register(s, c)`.
- `internal/mcpserver/transport_test.go`: `!= 34` → `!= 36` AND the Errorf message (`want 36 (indices + cluster + search + core groups)`).
- `internal/cli/run_test.go`: same two changes.
- `tests/e2e/e2e_test.go` `TestListTools`: `s.Len(..., 34, ...)` → `36` and the comment.

- [ ] **Step 6: Run the whole suite**

Run: `go test ./...`
Expected: green (e2e skips without Docker; counts now 36 everywhere).

- [ ] **Step 7: Commit**

```bash
git add internal/tools/core internal/tools/register.go internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools/core): PPLQueryTool + aggregator wiring (count 34→36)"
```

---

### Task 3: GenericOpenSearchApiTool

**Files:**
- Create: `internal/tools/core/genericapi.go`
- Create: `internal/tools/core/genericapi_test.go`
- Modify: `internal/tools/core/register.go` (wire the second tool)

**Interfaces:**
- Consumes: `c.GenericAPIRaw` (Task 1), `ToolNamePPLQuery` wiring pattern from Task 2.
- Produces: `const ToolNameGenericOpenSearchAPI = "GenericOpenSearchApiTool"` (Task 5 e2e uses it).

- [ ] **Step 1: Write the failing tests** `internal/tools/core/genericapi_test.go`:

- `TestGenericOpenSearchAPITool`: fake answers `/_cat/indices` → call `{"path":"/_cat/indices"}` → text `OpenSearch API Response (GET /_cat/indices):\n<body>`, not isError; last request path/method GET.
- `TestGenericOpenSearchAPIQueryParams`: call `{"path":"/dev/_search","method":"GET","query_params":{"size":5}}` → message contains ` with query params: map[size:5]` (Python: `message += f' with query params: {args.query_params}'` — Go: `fmt.Sprint(params)` of the decoded map); wire query `size=5`.
- `TestGenericOpenSearchAPIPOSTBody`: call `{"path":"/dev/_doc","method":"POST","body":{"title":"x"}}` → last request method POST, body `{"title":"x"}` on the wire.
- `TestGenericOpenSearchAPIInvalidMethod`: `{"path":"/x","method":"FETCH"}` → isError containing `Invalid HTTP method`.
- `TestGenericOpenSearchAPIInvalidPath`: `{"path":"x"}` → isError containing `API path must start with "/"`.
- `TestGenericOpenSearchAPINilClient`: nil client → `no cluster client`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/core/ -run TestGenericOpenSearchAPI -v`
Expected: build failure — `ToolNameGenericOpenSearchAPI` undefined.

- [ ] **Step 3: Implement `internal/tools/core/genericapi.go`**

`const ToolNameGenericOpenSearchAPI = "GenericOpenSearchApiTool"`; `toolGenericOpenSearchAPI()`: description ported from the Python registry; `path` (string, required), `method` (string, default `GET`), `query_params` (`mcp.WithObject`), `body` (`mcp.WithAny` — Python accepts any JSON), `headers` (`mcp.WithObject`).

Handler: nil-client guard → `CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0})` → method validation (upper, one of GET/POST/PUT/DELETE/HEAD/PATCH → else tool error `Invalid HTTP method "<m>". Valid methods are: GET, POST, PUT, DELETE, HEAD, PATCH`) → path validation (must start with `/`) → `query_params` decoded from arguments (`map[string]any`; absent/nil → nil; encode via `url.Values` — numbers via `fmt.Sprint`) → `body` decoded (raw envelope preferred, search querybody.go pattern; only sent for POST/PUT/PATCH — GET/DELETE/HEAD send no body) → `headers` decoded (`map[string]string`) → `c.GenericAPIRaw(...)` → message `OpenSearch API Response (<METHOD> <path>)` + ` with query params: <params>` when present + `:\n` + verbatim body.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/core/ -run TestGenericOpenSearchAPI -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/core/genericapi.go internal/tools/core/genericapi_test.go internal/tools/core/register.go
git commit -m "feat(tools/core): GenericOpenSearchApiTool"
```

---

### Task 4: Whole-group review gate

**Files:** none (review only)

- [ ] **Step 1: Dispatch the go-reviewer subagent** on the whole slice (client wrappers, core package, register wiring, count bumps) against the spec.

- [ ] **Step 2: Fix findings, re-run `go test ./...` + `go vet ./...` + `gofmt -l` (must be empty on touched files).**

- [ ] **Step 3: Commit fixes if any.**

---

### Task 5: E2E wire tests

**Files:**
- Create: `tests/e2e/core_test.go`
- Modify: `tests/e2e/README.md` (only if it enumerates coverage)

**Interfaces:**
- Consumes: `core.ToolNamePPLQuery`, `core.ToolNameGenericOpenSearchAPI`, `s.callTool` (e2e_test.go), the seeded `dev` index.

- [ ] **Step 1: Write `tests/e2e/core_test.go`** (cluster_test.go pattern):

- `TestPPLQueryTool`: `callTool(core.ToolNamePPLQuery, map[string]any{"query": "source=dev | head 5"}, "PPL query results:\n")`. The vanilla OpenSearch image has no SQL/PPL plugin — like GetQueryInsights, accept the error form: if `result.IsError`, the message must name a 4xx/5xx status (assert with the GetQueryInsights e2e pattern: `s.Contains(text, "404")`-style status check); otherwise require the prefix + non-empty body.
- `TestGenericOpenSearchAPIGET`: `callTool(core.ToolNameGenericOpenSearchAPI, map[string]any{"path": "/_cluster/health"}, "OpenSearch API Response (GET /_cluster/health):\n")` + `s.Contains(text, "cluster_name")`.

- [ ] **Step 2: Run the e2e suite** (Docker available in this environment):

Run: `go test ./tests/e2e/ -run TestE2ESuite -v`
Expected: all tests pass (suite ~35+ tests), including the two new ones.

- [ ] **Step 3: Final verification**

Run: `go test ./...` and `go vet ./...` — green.

- [ ] **Step 4: Commit**

```bash
git add tests/e2e/core_test.go
git commit -m "test(e2e): core group wire tests (PPL + generic API)"
```

---

## Self-review notes

- Spec coverage: client wrappers (Task 1), PPL tool + version gate (Task 2), generic tool + validation (Task 3), review gate (Task 4), e2e + counts (Tasks 2/5). Review Focus 1–5 each has a named test.
- Type consistency: `PPLQueryRaw(ctx, query, format string)`, `GenericAPIRaw(ctx, method, path string, query url.Values, body []byte, headers map[string]string)` — identical in Tasks 1/2/3.
- Message wording matches Python exactly (`PPL query results:`, `OpenSearch API Response (METHOD path)` + ` with query params: ...`).
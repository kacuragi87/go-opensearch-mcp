# Search tools group Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the search domain (Search Relevance Workbench, 19 tools) to the Go server, registered through the same chain as indices/cluster, with unit tests, gated integration tests, and e2e coverage.

**Architecture:** New domain package `internal/tools/search` (one file per tool, exported `ToolName` constants, `Register(s, c)` wiring); raw-request client wrappers in `internal/opensearch_client/search_group.go` following the `insightsReq` pattern (Go SDK v4.8.1 has no typed methods for the Search Relevance plugin).

**Tech Stack:** Go 1.27, mcp-go v1.5.0, opensearch-go/v4 v4.8.1, testify, testcontainers-go, orderedmap.

**Spec:** `docs/superpowers/specs/2026-12-15-tools-search-design.md`

## Global Constraints

- **OpenSearch 3.10.1** for integration tests (`IT_OPENSEARCH_URL`) and e2e tests (testcontainers, bumped from 2.19.0).
- Version gates: 3.1.0 for the 15 plugin tools, 3.5.0 for the 4 search tools (Python `TOOL_REGISTRY` min_version), enforced via fail-open `CheckVersion`.
- Write policy (allow_write) **DEFERRED** — all 19 tools register unconditionally.
- Raw-request pattern: custom request type with `GetRequest`, `c.api.Client.Do(ctx, method, req, nil)`.
- Validation lives in the tool handlers (Python keeps it in helpers — mirror that).
- Messages mirror Python's f-strings exactly (e.g., `"Query set created:\n"`).
- Count updates 15 → 34 in three files: `internal/mcpserver/transport_test.go`, `internal/cli/run_test.go`, `tests/e2e/e2e_test.go`.

## Review Focus

1. **Version gate fail-open:** A cluster below 3.1.0 (or 3.5.0 for search tools) must return an error; a broken probe must not block the request. Pinned by unit tests with a fake cluster answering an old version.
2. **Validation errors:** Bad JSON (queries, context_fields, search_configuration_ids), wrong config counts (PAIRWISE≠2, POINTWISE/HYBRID≠1), missing judgment_list_ids — all must return tool errors, not panic. Pinned by unit tests per tool.
3. **Raw request body:** PUT/POST bodies must be valid JSON with the exact field names the plugin expects (`querySetQueries`, `searchConfigurationList`, `judgmentRatings`, etc.). Pinned by client wrapper table tests asserting the request body.
4. **Write tools on a cluster without the plugin:** The e2e testcontainer runs 3.10.1, so the plugin is present; if a future downgrade removes it, write tools must fail with the plugin's error, not panic. Pinned by the e2e suite's error-shape assertions.
5. **Nil-client guard:** Every handler must return `"no cluster client"` error when `c == nil`, matching indices/cluster. Pinned by unit tests.

---

### Task 1: Client wrappers — raw request types and search_group.go

**Files:**
- Create: `internal/opensearch_client/search_group.go`
- Create: `internal/opensearch_client/search_group_test.go`

**Interfaces:**
- Consumes: `doRaw` from `client.go`, `insightsReq` pattern from `cluster_group.go`.
- Produces: 19 wrapper methods on `*Client`:
  - `GetQuerySet(ctx, id string) ([]byte, error)` — GET `/_plugins/_search_relevance/query_sets/{id}`
  - `CreateQuerySet(ctx, body []byte) ([]byte, error)` — PUT `/_plugins/_search_relevance/query_sets`
  - `SampleQuerySet(ctx, body []byte) ([]byte, error)` — POST `/_plugins/_search_relevance/query_sets`
  - `DeleteQuerySet(ctx, id string) ([]byte, error)` — DELETE `/_plugins/_search_relevance/query_sets/{id}`
  - `GetExperiment(ctx, id string) ([]byte, error)` — GET `/_plugins/_search_relevance/experiments/{id}`
  - `CreateExperiment(ctx, body []byte) ([]byte, error)` — PUT `/_plugins/_search_relevance/experiments`
  - `DeleteExperiment(ctx, id string) ([]byte, error)` — DELETE `/_plugins/_search_relevance/experiments/{id}`
  - `GetJudgmentList(ctx, id string) ([]byte, error)` — GET `/_plugins/_search_relevance/judgments/{id}`
  - `CreateJudgmentList(ctx, body []byte) ([]byte, error)` — PUT `/_plugins/_search_relevance/judgments`
  - `DeleteJudgmentList(ctx, id string) ([]byte, error)` — DELETE `/_plugins/_search_relevance/judgments/{id}`
  - `CreateSearchConfiguration(ctx, body []byte) ([]byte, error)` — PUT `/_plugins/_search_relevance/search_configurations`
  - `GetSearchConfiguration(ctx, id string) ([]byte, error)` — GET `/_plugins/_search_relevance/search_configurations/{id}`
  - `DeleteSearchConfiguration(ctx, id string) ([]byte, error)` — DELETE `/_plugins/_search_relevance/search_configurations/{id}`
  - `SearchQuerySets(ctx, body []byte) ([]byte, error)` — POST `/_plugins/_search_relevance/query_sets/_search`
  - `SearchSearchConfigurations(ctx, body []byte) ([]byte, error)` — POST `/_plugins/_search_relevance/search_configurations/_search`
  - `SearchJudgments(ctx, body []byte) ([]byte, error)` — POST `/_plugins/_search_relevance/judgments/_search`
  - `SearchExperiments(ctx, body []byte) ([]byte, error)` — POST `/_plugins/_search_relevance/experiments/_search`

- [ ] **Step 1: Write the failing test**

Create `internal/opensearch_client/search_group_test.go` with a table test covering all 19 wrappers: each asserts method, path, and (for body wrappers) the request body bytes; each asserts the response body is returned verbatim. Use the `cluster_group_test.go` pattern (httptest server, record method/path/body).

```go
func TestSearchWrappers(t *testing.T) {
    type call struct {
        name   string
        path   string
        method string
        body   string // expected request body (for POST/PUT); "" for GET/DELETE
        run    func(c *Client) ([]byte, error)
        want   string // expected response body
    }
    // 19 entries, one per wrapper.
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/opensearch_client/ -run TestSearchWrappers -v`
Expected: FAIL — methods not defined.

- [ ] **Step 3: Implement the request types and wrappers**

Create `internal/opensearch_client/search_group.go`. Each wrapper builds a custom request type (like `insightsReq`) with `GetRequest(method string) (*http.Request, error)` that sets the method, path, and (for bodies) a `bytes.Reader` body. Use `doRaw` for error normalization. The 15 plugin tools use version gate 3.1.0; the 4 search tools use 3.5.0 — but the gate lives in the tool handler, not the wrapper.

Request type pattern (one per method+path combination, or a parameterised type — builder's choice, but the test pins the exact method/path/body):

```go
type searchReq struct {
    method string
    path   string
    body   []byte
}

func (r searchReq) GetRequest(method string) (*http.Request, error) {
    req, err := http.NewRequest(method, r.path, bytes.NewReader(r.body))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Content-Type", "application/json")
    return req, nil
}
```

Each wrapper calls `doRaw(ctx, func(ctx context.Context) (*opensearch.Response, error) { return c.api.Client.Do(ctx, method, req, nil) })`, then `io.ReadAll(resp.Body)`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/opensearch_client/ -run TestSearchWrappers -v`
Expected: PASS — all 19 wrappers assert method/path/body/response.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/search_group.go internal/opensearch_client/search_group_test.go
git commit -m "feat(client): add search group raw wrappers"
```

---

### Task 2: Domain package — search tools (19 files + register.go)

**Files:**
- Create: `internal/tools/search/register.go`
- Create: `internal/tools/search/getqueryset.go` + `getqueryset_test.go`
- Create: `internal/tools/search/createqueryset.go` + `createqueryset_test.go`
- Create: `internal/tools/search/samplequeryset.go` + `samplequeryset_test.go`
- Create: `internal/tools/search/deletequeryset.go` + `deletequeryset_test.go`
- Create: `internal/tools/search/getexperiment.go` + `getexperiment_test.go`
- Create: `internal/tools/search/createexperiment.go` + `createexperiment_test.go`
- Create: `internal/tools/search/deleteexperiment.go` + `deleteexperiment_test.go`
- Create: `internal/tools/search/getjudgmentlist.go` + `getjudgmentlist_test.go`
- Create: `internal/tools/search/createjudgmentlist.go` + `createjudgmentlist_test.go`
- Create: `internal/tools/search/createubijudgmentlist.go` + `createubijudgmentlist_test.go`
- Create: `internal/tools/search/createllmjudgmentlist.go` + `createllmjudgmentlist_test.go`
- Create: `internal/tools/search/deletejudgmentlist.go` + `deletejudgmentlist_test.go`
- Create: `internal/tools/search/createsearchconfiguration.go` + `createsearchconfiguration_test.go`
- Create: `internal/tools/search/getsearchconfiguration.go` + `getsearchconfiguration_test.go`
- Create: `internal/tools/search/deletesearchconfiguration.go` + `deletesearchconfiguration_test.go`
- Create: `internal/tools/search/searchquerysets.go` + `searchquerysets_test.go`
- Create: `internal/tools/search/searchsearchconfigurations.go` + `searchsearchconfigurations_test.go`
- Create: `internal/tools/search/searchjudgments.go` + `searchjudgments_test.go`
- Create: `internal/tools/search/searchexperiments.go` + `searchexperiments_test.go`
- Create: `internal/tools/search/testhelpers_test.go` (fake-cluster pattern from cluster package)

**Interfaces:**
- Consumes: `client.Client` methods from Task 1, `format.FormatJSON` from `internal/tools/format`, `client.Version` and `client.CheckVersion` from `internal/opensearch_client`.
- Produces: `Register(s *mcpgo.MCPServer, c *client.Client)` — wires all 19 tools into the server. Exported `ToolName` constants for each tool (e.g., `ToolNameGetQuerySet = "GetQuerySetTool"`).

- [ ] **Step 1: Write the failing test for register.go**

Create `internal/tools/search/register_test.go` (or extend `testhelpers_test.go`): assert that `Register` adds all 19 tools to the server. Use the `mcpgo.NewMCPServer` + `tools.Register` pattern from `internal/tools/register_test.go`.

```go
func TestSearchRegister(t *testing.T) {
    s := mcpgo.NewMCPServer("test", "dev")
    // fake cluster
    search.Register(s, c)
    // assert 19 tools registered
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/tools/search/ -run TestSearchRegister -v`
Expected: FAIL — package/function not defined.

- [ ] **Step 3: Implement register.go**

Create `internal/tools/search/register.go`:

```go
package search

import (
    "context"
    client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
    mcpgo "github.com/mark3labs/mcp-go/server"
)

func Register(s *mcpgo.MCPServer, c *client.Client) {
    s.AddTool(toolGetQuerySet(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        return toolGetQuerySetHandler(ctx, c, tcr)
    })
    // ... 18 more AddTool calls
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/tools/search/ -run TestSearchRegister -v`
Expected: PASS — 19 tools registered.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/register.go internal/tools/search/register_test.go internal/tools/search/testhelpers_test.go
git commit -m "feat(tools/search): add Register wiring for 19 search tools"
```

---

### Task 3: Query set tools (4 tools)

**Files:**
- Create: `internal/tools/search/getqueryset.go` + `getqueryset_test.go`
- Create: `internal/tools/search/createqueryset.go` + `createqueryset_test.go`
- Create: `internal/tools/search/samplequeryset.go` + `samplequeryset_test.go`
- Create: `internal/tools/search/deletequeryset.go` + `deletequeryset_test.go`

**Interfaces:**
- Consumes: `client.Client.GetQuerySet`, `CreateQuerySet`, `SampleQuerySet`, `DeleteQuerySet` from Task 1; `format.FormatJSON`; `client.Version{Major: 3, Minor: 1, Patch: 0}` for `CheckVersion`.
- Produces: `toolGetQuerySet()`, `toolGetQuerySetHandler()`, etc. — one file per tool, following the cluster package pattern.

- [ ] **Step 1: Write failing tests for all 4 query set tools**

Each test covers: nil-client error, version gate (fake cluster answering 2.19.0 → error; 3.10.1 → success), happy path (assert message prefix + body), validation error (e.g., `CreateQuerySet` with `queries` not a JSON array → error).

```go
func TestGetQuerySet(t *testing.T) {
    // nil client → "no cluster client"
    // version 2.19.0 → error "cluster version 2.19.0 is below the required 3.1.0"
    // version 3.10.1 + body → "Query set abc:\n{...}"
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/search/ -run "TestGetQuerySet|TestCreateQuerySet|TestSampleQuerySet|TestDeleteQuerySet" -v`
Expected: FAIL — handlers not defined.

- [ ] **Step 3: Implement the 4 query set tools**

Each file: `const ToolName...`, `tool...()` (schema mirrors Python args), `tool...Handler()` (nil guard → CheckVersion 3.1.0 → validate → call wrapper → format.FormatJSON → message). Validation for `CreateQuerySet`: `queries` must be a JSON array (Python's `json.loads` + `isinstance(list)` check); if not, return tool error.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/search/ -run "TestGetQuerySet|TestCreateQuerySet|TestSampleQuerySet|TestDeleteQuerySet" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/getqueryset.go internal/tools/search/getqueryset_test.go internal/tools/search/createqueryset.go internal/tools/search/createqueryset_test.go internal/tools/search/samplequeryset.go internal/tools/search/samplequeryset_test.go internal/tools/search/deletequeryset.go internal/tools/search/deletequeryset_test.go
git commit -m "feat(tools/search): add query set tools"
```

---

### Task 4: Experiment tools (3 tools)

**Files:**
- Create: `internal/tools/search/getexperiment.go` + `getexperiment_test.go`
- Create: `internal/tools/search/createexperiment.go` + `createexperiment_test.go`
- Create: `internal/tools/search/deleteexperiment.go` + `deleteexperiment_test.go`

**Interfaces:**
- Consumes: `client.Client.GetExperiment`, `CreateExperiment`, `DeleteExperiment` from Task 1.
- Produces: `toolGetExperiment()`, `toolGetExperimentHandler()`, etc.

- [ ] **Step 1: Write failing tests for all 3 experiment tools**

`CreateExperiment` validation: `search_configuration_ids` must be a JSON array; PAIRWISE_COMPARISON requires exactly 2 IDs; POINTWISE_EVALUATION/HYBRID_OPTIMIZER require exactly 1 ID + non-empty `judgment_list_ids` (JSON array). Assert each error case.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/search/ -run "TestGetExperiment|TestCreateExperiment|TestDeleteExperiment" -v`
Expected: FAIL.

- [ ] **Step 3: Implement the 3 experiment tools**

`CreateExperiment` handler: validate `search_configuration_ids` is a JSON array; check count per `experiment_type`; check `judgment_list_ids` for POINTWISE/HYBRID; build body `{"querySetId": ..., "searchConfigurationList": ..., "size": ..., "type": ..., "judgmentList": ...}`; call `CreateExperiment`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/search/ -run "TestGetExperiment|TestCreateExperiment|TestDeleteExperiment" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/getexperiment.go internal/tools/search/getexperiment_test.go internal/tools/search/createexperiment.go internal/tools/search/createexperiment_test.go internal/tools/search/deleteexperiment.go internal/tools/search/deleteexperiment_test.go
git commit -m "feat(tools/search): add experiment tools"
```

---

### Task 5: Judgment list tools (5 tools)

**Files:**
- Create: `internal/tools/search/getjudgmentlist.go` + `getjudgmentlist_test.go`
- Create: `internal/tools/search/createjudgmentlist.go` + `createjudgmentlist_test.go`
- Create: `internal/tools/search/createubijudgmentlist.go` + `createubijudgmentlist_test.go`
- Create: `internal/tools/search/createllmjudgmentlist.go` + `createllmjudgmentlist_test.go`
- Create: `internal/tools/search/deletejudgmentlist.go` + `deletejudgmentlist_test.go`

**Interfaces:**
- Consumes: `client.Client.GetJudgmentList`, `CreateJudgmentList`, `DeleteJudgmentList` from Task 1.
- Produces: `toolGetJudgmentList()`, `toolGetJudgmentListHandler()`, etc.

- [ ] **Step 1: Write failing tests for all 5 judgment list tools**

`CreateJudgmentList`: `judgment_ratings` must be a JSON array. `CreateUBIJudgmentList`: `click_model` required, `max_rank` default 20, optional `start_date`/`end_date`. `CreateLLMJudgmentList`: `context_fields` must be a JSON array; `size` default 5.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/search/ -run "TestGetJudgmentList|TestCreateJudgmentList|TestCreateUBIJudgmentList|TestCreateLLMJudgmentList|TestDeleteJudgmentList" -v`
Expected: FAIL.

- [ ] **Step 3: Implement the 5 judgment list tools**

Each handler: nil guard → CheckVersion 3.1.0 → validate → build body → call wrapper → format.FormatJSON → message. `CreateJudgmentList` body: `{"name": ..., "type": "IMPORT_JUDGMENT", "judgmentRatings": ...}`. `CreateUBIJudgmentList` body: `{"name": ..., "type": "UBI_JUDGMENT", "clickModel": ..., "maxRank": ..., "startDate": ..., "endDate": ...}`. `CreateLLMJudgmentList` body: `{"name": ..., "type": "LLM_JUDGMENT", "querySetId": ..., "searchConfigurationList": [id], "modelId": ..., "size": ..., "contextFields": ...}`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/search/ -run "TestGetJudgmentList|TestCreateJudgmentList|TestCreateUBIJudgmentList|TestCreateLLMJudgmentList|TestDeleteJudgmentList" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/getjudgmentlist.go internal/tools/search/getjudgmentlist_test.go internal/tools/search/createjudgmentlist.go internal/tools/search/createjudgmentlist_test.go internal/tools/search/createubijudgmentlist.go internal/tools/search/createubijudgmentlist_test.go internal/tools/search/createLLMjudgmentlist.go internal/tools/search/createllmjudgmentlist_test.go internal/tools/search/deletejudgmentlist.go internal/tools/search/deletejudgmentlist_test.go
git commit -m "feat(tools/search): add judgment list tools"
```

---

### Task 6: Search configuration tools (3 tools)

**Files:**
- Create: `internal/tools/search/createsearchconfiguration.go` + `createsearchconfiguration_test.go`
- Create: `internal/tools/search/getsearchconfiguration.go` + `getsearchconfiguration_test.go`
- Create: `internal/tools/search/deletesearchconfiguration.go` + `deletesearchconfiguration_test.go`

**Interfaces:**
- Consumes: `client.Client.CreateSearchConfiguration`, `GetSearchConfiguration`, `DeleteSearchConfiguration` from Task 1.
- Produces: `toolCreateSearchConfiguration()`, `toolCreateSearchConfigurationHandler()`, etc.

- [ ] **Step 1: Write failing tests for all 3 search configuration tools**

`CreateSearchConfiguration`: `query` must be a valid JSON string (Python's `validate_json_string`). Assert the error case.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/search/ -run "TestCreateSearchConfiguration|TestGetSearchConfiguration|TestDeleteSearchConfiguration" -v`
Expected: FAIL.

- [ ] **Step 3: Implement the 3 search configuration tools**

`CreateSearchConfiguration` body: `{"name": ..., "index": ..., "query": ...}` (query remains a JSON string, not a dict — Python's comment: "must remain a JSON string, not a dict").

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/search/ -run "TestCreateSearchConfiguration|TestGetSearchConfiguration|TestDeleteSearchConfiguration" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/createsearchconfiguration.go internal/tools/search/createsearchconfiguration_test.go internal/tools/search/getsearchconfiguration.go internal/tools/search/getsearchconfiguration_test.go internal/tools/search/deletesearchconfiguration.go internal/tools/search/deletesearchconfiguration_test.go
git commit -m "feat(tools/search): add search configuration tools"
```

---

### Task 7: Search tools (4 tools)

**Files:**
- Create: `internal/tools/search/searchquerysets.go` + `searchquerysets_test.go`
- Create: `internal/tools/search/searchsearchconfigurations.go` + `searchsearchconfigurations_test.go`
- Create: `internal/tools/search/searchjudgments.go` + `searchjudgments_test.go`
- Create: `internal/tools/search/searchexperiments.go` + `searchexperiments_test.go`

**Interfaces:**
- Consumes: `client.Client.SearchQuerySets`, `SearchSearchConfigurations`, `SearchJudgments`, `SearchExperiments` from Task 1.
- Produces: `toolSearchQuerySets()`, `toolSearchQuerySetsHandler()`, etc.

- [ ] **Step 1: Write failing tests for all 4 search tools**

Each tool: `query_body` optional (default `{"query":{"match_all":{}}}`); if provided, must be valid JSON. Version gate 3.5.0 (not 3.1.0).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/search/ -run "TestSearchQuerySets|TestSearchSearchConfigurations|TestSearchJudgments|TestSearchExperiments" -v`
Expected: FAIL.

- [ ] **Step 3: Implement the 4 search tools**

Each handler: nil guard → CheckVersion 3.5.0 → read `query_body` (optional, default `{"query":{"match_all":{}}}`) → validate JSON → call wrapper → format.FormatJSON → message (e.g., `"Query set search results:\n"`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/search/ -run "TestSearchQuerySets|TestSearchSearchConfigurations|TestSearchJudgments|TestSearchExperiments" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/search/searchquerysets.go internal/tools/search/searchquerysets_test.go internal/tools/search/searchsearchconfigurations.go internal/tools/search/searchsearchconfigurations_test.go internal/tools/search/searchjudgments.go internal/tools/search/searchjudgments_test.go internal/tools/search/searchexperiments.go internal/tools/search/searchexperiments_test.go
git commit -m "feat(tools/search): add search tools"
```

---

### Task 8: Aggregator wiring + count updates

**Files:**
- Modify: `internal/tools/register.go` — add `search.Register(s, c)`
- Modify: `internal/mcpserver/transport_test.go:106` — count 15 → 34
- Modify: `internal/cli/run_test.go:480` — count 15 → 34
- Modify: `tests/e2e/e2e_test.go:125` — count 15 → 34

**Interfaces:**
- Consumes: `search.Register` from Task 2.
- Produces: Updated aggregator that wires all 34 tools.

- [ ] **Step 1: Update register.go**

Add `search "github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"` import and `search.Register(s, c)` call after `cluster.Register(s, c)`.

- [ ] **Step 2: Update count assertions**

Change `15` → `34` in three files (both the `!=` comparison AND the error message string — learned in cluster Task 4).

- [ ] **Step 3: Run full test suite**

Run: `go test ./...`
Expected: PASS — all tests green, count assertions updated.

- [ ] **Step 4: Commit**

```bash
git add internal/tools/register.go internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools): wire search group into aggregator, update tool count to 34"
```

---

### Task 9: Gated integration tests

**Files:**
- Create: `internal/tools/search/integration_test.go`

**Interfaces:**
- Consumes: All 19 tool handlers from Tasks 3–7; `IT_OPENSEARCH_URL` env var; OpenSearch 3.10.1 cluster.

- [ ] **Step 1: Write integration test**

Create `internal/tools/search/integration_test.go` following the `cluster/integration_test.go` pattern: `integrationClient` skips when `IT_OPENSEARCH_URL` is unset; one subtest per tool; assert message prefix + cheap content. Write tools (Create/Sample/Delete) must create then delete to clean up. Search tools assert non-empty results.

- [ ] **Step 2: Run integration tests (if cluster available)**

Run: `IT_OPENSEARCH_URL=http://localhost:9200 go test ./internal/tools/search/ -run TestSearchIntegration -v`
Expected: PASS or SKIP (if no cluster).

- [ ] **Step 3: Commit**

```bash
git add internal/tools/search/integration_test.go
git commit -m "test(tools/search): add gated integration tests"
```

---

### Task 10: E2E tests + version bump

**Files:**
- Modify: `tests/e2e/e2e_test.go:55` — image `opensearchproject/opensearch:2.19.0` → `opensearchproject/opensearch:3.10.1`
- Create: `tests/e2e/search_test.go` (or extend `e2e_test.go`) — one call test per tool

**Interfaces:**
- Consumes: All 19 tools registered via Task 8; OpenSearch 3.10.1 testcontainer.

- [ ] **Step 1: Bump testcontainer image**

Change `opensearchproject/opensearch:2.19.0` → `opensearchproject/opensearch:3.10.1` in `tests/e2e/e2e_test.go:55`.

- [ ] **Step 2: Write e2e tests**

Add one call test per tool (19 tests): assert the message prefix (e.g., `"Query set created:\n"`). Write tools must create then delete. Search tools assert non-empty results. Follow the existing e2e pattern (`s.Require().True(res.IsError)` or `s.Require().Contains(res.Content[0].(mcp.TextContent).Text, prefix)`).

- [ ] **Step 3: Run e2e tests (if Docker available)**

Run: `go test ./tests/e2e/ -run TestE2ESuite -v`
Expected: PASS or SKIP (if no Docker).

- [ ] **Step 4: Commit**

```bash
git add tests/e2e/e2e_test.go tests/e2e/search_test.go
git commit -m "test(e2e): cover the search group over the MCP wire, bump OpenSearch to 3.10.1"
```

---

### Task 11: Final review + cleanup

**Files:**
- All files from Tasks 1–10.

- [ ] **Step 1: Run full test suite**

Run: `go test ./...`
Expected: PASS — all tests green.

- [ ] **Step 2: Run go vet**

Run: `go vet ./...`
Expected: No issues.

- [ ] **Step 3: Run gofmt**

Run: `gofmt -l .`
Expected: No files listed (or only pre-existing unformatted files, untouched).

- [ ] **Step 4: Dispatch go-reviewer subagent**

Send the whole branch to the `go-reviewer` subagent for a final review.

- [ ] **Step 5: Fix any review findings**

Address any issues the reviewer raises.

- [ ] **Step 6: Commit final state**

```bash
git add -A
git commit -m "chore: final cleanup for search tools group"
```
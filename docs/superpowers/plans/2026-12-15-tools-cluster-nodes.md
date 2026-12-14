# Cluster/nodes tools group — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the cluster/nodes tool group (7 tools) to the Go MCP server, following the indices-group pattern: client wrappers, unit + gated integration tests, e2e coverage.

**Architecture:** New leaf package `internal/tools/format` holds the output helpers (`FormatJSON`, `CatCell`, `PipeTable`) shared by tool domains; `internal/tools/cluster` is the domain package (one file per tool, `Register(s, c)`); `internal/opensearch_client/cluster_group.go` adds the raw-body wrappers. Two endpoints need a raw path: `/_nodes/hot_threads` (SDK returns `*opensearch.Response`, text) and `/_insights/top_queries` (no SDK method) — both go through one new `doRaw` helper next to `do[T]`.

**Tech Stack:** Go 1.27, `github.com/opensearch-project/opensearch-go/v4` v4.8.1 (opensearchapi), `github.com/mark3labs/mcp-go` v1.5.0, `github.com/iancoleman/orderedmap` v0.3.0 (already a direct dep), testify + testcontainers (e2e), httptest (unit).

**Spec:** `docs/superpowers/specs/2026-12-15-tools-cluster-nodes-design.md`

## Global Constraints

- The spec is the source of truth: tool names, schemas, parameter descriptions, and output message prefixes are copied verbatim from `refs/opensearch-mcp-server-py` (`src/tools/tools.py`, `src/tools/tool_params.py`). Code that diverges is a bug in one of the two.
- Tests are local by default. Integration tests gate on `IT_OPENSEARCH_URL` (skip when unset); e2e gates on Docker (skips in `SetupSuite`). `go test ./...` stays green without Docker.
- Package dependencies point downward: domains → `format` / `opensearch_client`; the aggregator (`internal/tools`) → domains. Domains never import the aggregator. No cycles.
- No new dependencies. `orderedmap` is already in `go.mod`.
- Error messages keep the package's typed-error contract: `NewError(type, status, "HTTP <status>: <err>", err)`; tool handlers return `mcp.NewToolResultError(err.Error())`, never a Go error.
- Mocks are never hand-written; httptest servers are the test gate.
- No invented defensive checks for errors the maintainer controls.
- Every task ends with the touched packages' tests green and a commit. `gofmt -l` clean.

## Review Focus

Five input classes / failure modes the spec implies but no single tool test pins alone; each gets a test in the owning task below.

1. **Unreachable cluster** — every cluster tool, including ListClustersTool, must return a tool error naming the connection problem, not panic. (Python's ListClustersTool cannot fail; ours can — the accepted deviation.) Test: closed-port client → `IsError` (Task 4).
2. **Empty cluster answers** — no nodes / no tasks must render `No nodes found in the cluster.` / `No tasks found in the cluster.`, never an empty pipe table. Test: fake cluster answering `[]` (Task 5).
3. **Version-gated insights on old clusters** — below 2.12.0 → `unsupported_version` tool error; an unknown version (failed probe) must fail open and let the request run. Test: fake cluster reporting 2.11.0 (Task 6).
4. **limit edges on GetLongRunningTasksTool** — `limit=0` must not truncate (Python's falsy check) and a limit above the row count returns all rows. Test: limit 0 and limit 99 against 3 rows (Task 5).
5. **Hot-threads text passthrough** — the endpoint answers text, not JSON; the tool must emit it verbatim, never re-format it. Test: fake cluster answering text with quotes and newlines (Task 6).

## File Structure

- Create `internal/tools/format/format.go` — `FormatJSON`, `CatCell`, `PipeTable` (moved verbatim from indices).
- Create `internal/tools/format/format_test.go` — direct tests for the three helpers.
- Modify `internal/tools/indices/listindex.go`, `getshards.go`, `getsegments.go`, `getallocation.go` — call sites switch to `format.*`; local helper definitions deleted.
- Modify `internal/opensearch_client/client.go` — add `doRaw` next to `do[T]`.
- Create `internal/opensearch_client/cluster_group.go` — seven wrappers + the `insightsReq` request type.
- Create `internal/opensearch_client/cluster_group_test.go` — wrapper table test.
- Create `internal/tools/cluster/register.go` — `Register(s *mcpgo.MCPServer, c *client.Client)`.
- Create `internal/tools/cluster/{listclusters,getclusterstate,getnodes,catnodes,getlongrunningtasks,getnodeshotthreads,getqueryinsights}.go` — one file per tool.
- Create `internal/tools/cluster/testhelpers_test.go` — cluster-local fakeCluster (adapted from indices).
- Create `internal/tools/cluster/*_test.go` — per-tool unit tests; `integration_test.go` — gated integration test.
- Modify `internal/tools/register.go` — aggregator calls `cluster.Register(s, c)`.
- Modify `internal/mcpserver/transport_test.go`, `internal/cli/run_test.go`, `tests/e2e/e2e_test.go` — tool-count assertions (8 → 11 → 13 → 15 across Tasks 4–6).
- Modify `tests/e2e/e2e_test.go` — seven call tests (Task 8).

---

### Task 1: format package + indices refactor

**Files:**
- Create: `internal/tools/format/format.go`
- Create: `internal/tools/format/format_test.go`
- Modify: `internal/tools/indices/listindex.go` (formatJSON call sites at ~62, ~145; definition at ~155)
- Modify: `internal/tools/indices/getshards.go` (catCell/pipeTable call sites at ~61, ~64; definitions at ~69, ~87)
- Modify: `internal/tools/indices/getsegments.go` (call sites at ~60, ~68)
- Modify: `internal/tools/indices/getallocation.go` (catCell call site at ~60)

**Interfaces:**
- Consumes: nothing (pure move).
- Produces: `format.FormatJSON(v any) (string, error)`, `format.CatCell(v any, missing string) string`, `format.PipeTable(cells [][]string, columns []string) string` — later tasks and domains use these exact names.

- [ ] **Step 1: Write the failing test** `internal/tools/format/format_test.go`

Table-driven tests pinning the moved behavior:
- `FormatJSON`: compact separators (no spaces), HTML characters not escaped (`<` stays `<`), trailing newline trimmed. Example: `FormatJSON([]string{"a","b"})` → `["a","b"]`.
- `CatCell`: string passes through; `float64(2.5)` → `"2.5"` (no exponent noise); `json.Number("42")` → `"42"`; `nil` → the `missing` value.
- `PipeTable`: header line `col1 | col2` then one line per row, each ending `\n`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/tools/format/ -v`
Expected: build failure — package does not exist.

- [ ] **Step 3: Create `internal/tools/format/format.go`**

Move the three helpers verbatim from indices, exporting them:
- `FormatJSON` from `listindex.go:155` (keep its comment about Python's `format_json`),
- `CatCell` and `PipeTable` from `getshards.go:69,87` (keep their comments).

Package comment: one line — output helpers shared by tool domains, moved out of indices so every domain ports the same Python rendering.

- [ ] **Step 4: Refactor indices to import format**

- `listindex.go`: delete the `formatJSON` definition; both call sites become `format.FormatJSON(...)`.
- `getshards.go`: delete `catCell`/`pipeTable` definitions; call sites become `format.CatCell(...)` / `format.PipeTable(...)`.
- `getsegments.go`, `getallocation.go`: call sites switch to `format.CatCell` / `format.PipeTable`.
- Add the import `format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"` where needed; drop now-unused imports (`bytes`, `strconv` may move away from getshards.go — let the compiler decide).

- [ ] **Step 5: Run tests**

Run: `go test ./internal/tools/... && gofmt -l internal/tools/`
Expected: all indices tests pass unchanged (they assert behavior through handlers, not the helpers); format tests pass; gofmt silent.

- [ ] **Step 6: Commit**

```bash
git add internal/tools/format internal/tools/indices
git commit -m "refactor(tools): extract shared format helpers into internal/tools/format"
```

---

### Task 2: typed cluster client wrappers

**Files:**
- Create: `internal/opensearch_client/cluster_group.go`
- Create: `internal/opensearch_client/cluster_group_test.go`
- Modify: `internal/opensearch_client/client.go` (add unexported `splitOrNil` next to `do[T]`)
- Modify: `internal/opensearch_client/indices_group.go` (`IndexStatsRaw` switches to `splitOrNil`)

**Interfaces:**
- Consumes: `do[T inspectable]` (client.go:150), the `do[T]`+`HijackBody` pattern of `indices_group.go`.
- Produces (used by Tasks 4–6):
  - `func (c *Client) ClusterStateRaw(ctx context.Context, metric, index string) ([]byte, error)`
  - `func (c *Client) CatNodesRaw(ctx context.Context, metrics string) ([]byte, error)`
  - `func (c *Client) NodesInfoRaw(ctx context.Context, nodeID, metric string) ([]byte, error)`
  - `func (c *Client) CatTasksRaw(ctx context.Context) ([]byte, error)`
  - `func (c *Client) ClusterName(ctx context.Context) (string, error)`
  - unexported `splitOrNil(s string) []string` in the client package — shared by every group's wrappers (client-internal, NOT in tools/format: the client must not import a tools-layer package, dependencies point downward).

- [ ] **Step 1: Write the failing test** `cluster_group_test.go`

Table test in the style of `indices_group_test.go` (httptest server per case; assert method, path, query, and verbatim body). Cases:

| Wrapper call | Expected path | Expected query |
|---|---|---|
| `ClusterStateRaw("nodes", "dev")` | `/_cluster/state/nodes/dev` | — |
| `ClusterStateRaw("", "")` | `/_cluster/state` | — |
| `CatNodesRaw("name,ip")` | `/_cat/nodes` | `format=json&h=name,ip` |
| `CatNodesRaw("")` | `/_cat/nodes` | `format=json` |
| `NodesInfoRaw("n1,n2", "jvm")` | `/_nodes/n1,n2/jvm` | — |
| `NodesInfoRaw("", "jvm")` | `/_nodes/jvm` | — |
| `CatTasksRaw()` | `/_cat/tasks` | `format=json&s=running_time%3Adesc` |
| `ClusterName()` (GET `/`) | `/` | — , returns the `cluster_name` field |

Body assertions: each case's server answers a fixed JSON body and the wrapper returns those exact bytes. `ClusterName` case: server answers `{"name":"node-1","cluster_name":"docker-cluster","version":{"number":"2.19.0","distribution":"opensearch"}}`; want `"docker-cluster"`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/opensearch_client/ -run TestClusterWrappers -v`
Expected: build failure — methods undefined.

- [ ] **Step 3: Implement `cluster_group.go`**

One doc-commented wrapper per method, `do[T]` + `resp.Inspect().Response.HijackBody()` like `indices_group.go`:

- `ClusterStateRaw`: `opensearchapi.ClusterStateReq{Metrics: splitOrNil(metric), Indices: splitOrNil(index)}` → `c.api.Cluster.State`. Metric-only and metric+index are valid SDK paths; index-without-metric is rejected by the SDK path builder and surfaces as a tool error — faithful passthrough, no special case. `splitOrNil(s)` = `strings.Split(s, ",")` when non-empty, else nil — defined unexported in `client.go` next to `do[T]`; `IndexStatsRaw`'s inline `if metric != ""` branch is refactored onto it (existing `TestIndicesWrappers` pins the behavior — it must stay green).
- `CatNodesRaw`: `CatNodesReq{Params: CatNodesParams{H: splitOrNil(metrics)}}` → `c.api.Cat.Nodes`. The SDK sets `format=json` itself.
- `NodesInfoRaw`: `NodesInfoReq{NodeID: splitOrNil(nodeID), Metrics: splitOrNil(metric)}` → `c.api.Nodes.Info`.
- `CatTasksRaw`: `CatTasksReq{Params: CatTasksParams{Sort: []string{"running_time:desc"}}}` → `c.api.Cat.Tasks` (Python sorts by running_time desc; the limit is applied in the tool, not here).
- `ClusterName`: `do(ctx, c.api.Info)` → `resp.ClusterName`. Doc comment: ListClustersTool's option-(a) source — the connected cluster's name; unlike Python's registry listing this can fail on an unreachable cluster (accepted deviation, spec §ListClustersTool).

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/opensearch_client/ -v`
Expected: PASS (new + existing).

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/client.go internal/opensearch_client/indices_group.go internal/opensearch_client/cluster_group.go internal/opensearch_client/cluster_group_test.go
git commit -m "feat(client): add cluster/nodes group wrappers"
```

---

### Task 3: raw wrappers — hot threads + query insights

**Files:**
- Modify: `internal/opensearch_client/client.go` (add `doRaw` after `do[T]`, ~line 178)
- Modify: `internal/opensearch_client/cluster_group.go`
- Modify: `internal/opensearch_client/cluster_group_test.go`

**Interfaces:**
- Consumes: Task 2's file; `errorTypeForStatus`, `NewError`, `ErrTimeout`, `ErrUpstream` (errors.go).
- Produces (used by Task 6):
  - `func doRaw(ctx context.Context, run func(ctx context.Context) (*opensearch.Response, error)) (*opensearch.Response, error)`
  - `func (c *Client) HotThreadsRaw(ctx context.Context) ([]byte, error)`
  - `func (c *Client) QueryInsightsRaw(ctx context.Context) ([]byte, error)`

- [ ] **Step 1: Write the failing tests** (append to `cluster_group_test.go`)

- `HotThreadsRaw` happy path: server answers `/_nodes/hot_threads` with plain text `Hot threads API header [type = cpu]\n...` (Content-Type text/plain); wrapper returns those exact bytes.
- `QueryInsightsRaw` happy path: server answers `/_insights/top_queries` with `{"top_queries":[]}`; wrapper returns those exact bytes.
- Error mapping (both wrappers): server answers 404 with a JSON error body; wrapper returns a `*client.Error` (via `errors.As`) whose `Type` is the status-mapped type for 404 (`ErrNotFound`) and `Status == 404` — the same contract `do[T]` produces.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/opensearch_client/ -run 'HotThreads|QueryInsights' -v`
Expected: build failure — methods undefined.

- [ ] **Step 3: Implement `doRaw` in `client.go`**

Mirror `do[T]`'s normalization for calls that return `*opensearch.Response` directly (the SDK's `Nodes.HotThreads`) or with a nil data pointer (the raw insights request):

```go
func doRaw(ctx context.Context, run func(ctx context.Context) (*opensearch.Response, error)) (*opensearch.Response, error) {
	resp, err := run(ctx)
	if err == nil && resp != nil && resp.IsError() {
		// Raw path: opensearchapi's unexported do maps error statuses for
		// typed responses; with no typed decode we do it here.
		err = opensearch.ParseError(resp)
	}
	if err != nil {
		if resp != nil && resp.StatusCode >= 100 {
			if t := errorTypeForStatus(resp.StatusCode); t != "" {
				return resp, NewError(t, resp.StatusCode,
					fmt.Sprintf("HTTP %d: %v", resp.StatusCode, err), err)
			}
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, NewError(ErrTimeout, 0, "", err)
		}
		return nil, NewError(ErrUpstream, 0, "", err)
	}
	return resp, nil
}
```

Doc comment: same contract as `do[T]` for the two endpoints `do[T]` cannot serve — `/_nodes/hot_threads` (SDK returns `*opensearch.Response`, text) and `/_insights/top_queries` (no SDK method). Note that the SDK's HotThreads already applies `ParseError` on error statuses, so the `err == nil && IsError` branch only fires for the raw insights path.

- [ ] **Step 4: Implement the two wrappers in `cluster_group.go`**

- `HotThreadsRaw`: `doRaw(ctx, func(ctx) { return c.api.Nodes.HotThreads(ctx, &opensearchapi.NodesHotThreadsReq{}) })`; on success `defer resp.Body.Close()` + `io.ReadAll(resp.Body)`. Doc comment: the endpoint answers text, not JSON — the bytes go to the tool verbatim.
- `insightsReq` type in the same file:

```go
// insightsReq is GET /_insights/top_queries: the SDK generates no typed method
// for this endpoint (Python calls it via transport.perform_request for the
// same reason), so the wrapper builds the request itself. The path is relative
// — the transport prepends the base URL, as with every SDK request.
type insightsReq struct{}

func (insightsReq) GetRequest(method string) (*http.Request, error) {
	return &http.Request{
		Method:     method,
		URL:        &url.URL{Path: "/_insights/top_queries"},
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     make(http.Header),
	}, nil
}
```

- `QueryInsightsRaw`: `doRaw(ctx, func(ctx) { return c.api.Client.Do(ctx, http.MethodGet, insightsReq{}, nil) })`; same body read. `c.api.Client` is the exported `*opensearch.Client` field of `opensearchapi.Client`.

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/opensearch_client/ -v && go vet ./internal/opensearch_client/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/opensearch_client/client.go internal/opensearch_client/cluster_group.go internal/opensearch_client/cluster_group_test.go
git commit -m "feat(client): add raw hot_threads and query_insights wrappers"
```

---

### Task 4: cluster package — ListClusters, GetClusterState, GetNodes

**Files:**
- Create: `internal/tools/cluster/register.go`
- Create: `internal/tools/cluster/testhelpers_test.go`
- Create: `internal/tools/cluster/listclusters.go`, `listclusters_test.go`
- Create: `internal/tools/cluster/getclusterstate.go`, `getclusterstate_test.go`
- Create: `internal/tools/cluster/getnodes.go`, `getnodes_test.go`
- Modify: `internal/tools/register.go` (aggregator)
- Modify: `internal/mcpserver/transport_test.go:106-107`, `internal/cli/run_test.go:480-481`, `tests/e2e/e2e_test.go:123` (count 8 → 11)

**Interfaces:**
- Consumes: Task 2 wrappers; `format.FormatJSON`; indices' handler shape (`if c == nil` guard, `CheckVersion`, `NewToolResultError`).
- Produces: `cluster.Register(s *mcpgo.MCPServer, c *client.Client)` (no cfg — the group has no settings); handler funcs `toolListClustersHandler`, `toolGetClusterStateHandler`, `toolGetNodesHandler` (package-internal, called by tests and Register); fakeCluster test helper for Tasks 5–6.

- [ ] **Step 1: Write the failing tests**

`testhelpers_test.go`: cluster-local `fakeCluster` adapted from indices' (`listindex_test.go:34`): httptest server routing by path — `/` answers `{"name":"node-1","cluster_name":"docker-cluster","version":{"number":"2.19.0","distribution":"opensearch"}}`; a `bodies map[string]string` answers every other path with its registered body (text bodies allowed); requests recorded in arrival order (method, path, query); `client(t)` builds a `client.Client` against it; `requests()` accessor. No resolve-fallback branch (indices-only).

Per-tool tests (httptest fake cluster, handler called directly like indices' tests):

- `listclusters_test.go`:
  - happy: text == `Available clusters:\n["docker-cluster"]`.
  - **Review Focus 1:** client against a closed port → `IsError` true, text names the connection failure (no panic).
  - nil client → `no cluster client`.
- `getclusterstate_test.go`:
  - happy (no args): prefix `Cluster state information:\n` + the fake body verbatim.
  - with metric+index: message `Cluster state information for metric: nodes, filtered by index: dev:` and the request path is `/_cluster/state/nodes/dev`.
  - version gate: fake cluster answering `/` with version `0.9.0` → IsError whose text contains `below the required 1.0.0` (the CheckVersion message).
  - nil client → `no cluster client`.
- `getnodes_test.go`:
  - happy (no args): prefix `Detailed node information for all nodes:\n` + body verbatim; request path `/_nodes`.
  - with node_id+metric: message `Detailed node information for nodes: n1 (metrics: jvm):`; path `/_nodes/n1/jvm`.
  - nil client → `no cluster client`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/cluster/ -v`
Expected: build failure — package does not exist.

- [ ] **Step 3: Implement the three tools**

`register.go`: package comment (cluster/nodes domain, ports the Python group of the same name); `Register(s, c)` adds the three tools with handlers wired to `c`.

`listclusters.go` — ports Python `list_clusters_tool` with the spec's option-(a) ruling:
- Tool: name `ListClustersTool`, description verbatim: `Lists all available OpenSearch clusters configured in the server. Returns the cluster names that can be used with other tools.` No parameters.
- Handler: nil-client guard; `name, err := c.ClusterName(ctx)`; `format.FormatJSON([]string{name})`; text `Available clusters:\n` + JSON. No version gate (Python's registry entry has no min_version).

`getclusterstate.go` — ports Python `get_cluster_state_tool`:
- Tool: name `GetClusterStateTool`, description verbatim: `Gets the current state of the cluster including node information, index settings, and more. Can be filtered by specific metrics and indices.` Parameters (descriptions verbatim from `GetClusterStateArgs`): `metric` — `Limit the information returned to the specified metrics. Options include: _all, blocks, metadata, nodes, routing_table, routing_nodes, master_node, version`; `index` — `Limit the information returned to the specified indices`.
- Handler: nil-client guard; `CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0})`; read `metric := tcr.GetString("metric", "")`, `index := tcr.GetString("index", "")`; `ClusterStateRaw`; message built as Python: `Cluster state information` + (` for metric: `+metric if set) + (`, filtered by index: `+index if set); text = message + `:\n` + string(body) (raw bytes are the cluster's compact JSON — indices precedent).

`getnodes.go` — ports Python `get_nodes_tool`:
- Tool: name `GetNodesTool`, description verbatim: `Gets detailed information about nodes in the OpenSearch cluster, including static information like host system details, JVM info, processor type, node settings, thread pools, installed plugins, and more. Can be filtered by specific nodes and metrics.` Parameters (verbatim from `GetNodesArgs`): `node_id` — `A comma-separated list of node IDs or names to limit the returned information. Supports node filters like _local, _master, master:true, data:false, etc. Defaults to _all.`; `metric` — `A comma-separated list of metric groups to include in the response. Options include: settings, os, process, jvm, thread_pool, transport, http, plugins, ingest, aggregations, indices. Defaults to all metrics.`
- Handler: nil-client guard; CheckVersion 1.0.0; `NodesInfoRaw(ctx, nodeID, metric)`; message `Detailed node information` + (` for nodes: `+nodeID if set, else ` for all nodes`) + (` (metrics: `+metric+`)` if set); text = message + `:\n` + body verbatim.

Aggregator `internal/tools/register.go`: add the import and `cluster.Register(s, c)` inside `Register` (cfg untouched — the group has no settings).

Count assertions 8 → 11 in the three files (comment text: `want 11 (indices + cluster groups)` / `tools/list must return 11 tools`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/... ./internal/mcpserver/ ./internal/cli/ && gofmt -l internal/`
Expected: PASS; gofmt silent.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/cluster internal/tools/register.go internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools/cluster): add ListClusters, GetClusterState, GetNodes tools"
```

---

### Task 5: cluster package — CatNodes, GetLongRunningTasks (table tools)

**Files:**
- Create: `internal/tools/cluster/catnodes.go`, `catnodes_test.go`
- Create: `internal/tools/cluster/getlongrunningtasks.go`, `getlongrunningtasks_test.go`
- Modify: `internal/tools/cluster/register.go`
- Modify: count assertions 11 → 13 (same three files)

**Interfaces:**
- Consumes: Task 2 wrappers (`CatNodesRaw`, `CatTasksRaw`); `format.CatCell`, `format.PipeTable`; `orderedmap` (decode `[]orderedmap.OrderedMap` to keep first-row column order — indices' GetAllocationTool precedent).
- Produces: handlers `toolCatNodesHandler`, `toolGetLongRunningTasksHandler`.

- [ ] **Step 1: Write the failing tests**

- `catnodes_test.go`:
  - happy: fake `/_cat/nodes` answers `[{"id":"abc123","name":"node-1","ip":"172.17.0.2"},{"id":"def456","name":"node-2","ip":"172.17.0.3"}]` → text starts `Node information for the cluster:\n`, second line is the dynamic header `id | name | ip`, one row per node.
  - column order comes from the first row (fake answers keys in a deliberate order, e.g. `[{"ip":...,"name":...}]` → header `ip | name`).
  - missing cell renders `N/A`: second row lacks `name` → its row shows `N/A`.
  - **Review Focus 2:** fake answers `[]` → text == `No nodes found in the cluster.`
  - with metrics: request query contains `h=name,ip`; message `Node information for the cluster (metrics: name,ip):`.
  - version gate + nil client, as Task 4.
- `getlongrunningtasks_test.go`:
  - happy + limit: fake answers 3 task rows; default limit 10 → all 3; message `Top 3 long-running tasks sorted by running time:`; request query contains `s=running_time%3Adesc`.
  - explicit limit 2 → message `Top 2 long-running tasks sorted by running time:` and 2 data rows.
  - **Review Focus 4:** limit 0 → all 3 rows (Python's falsy check does not truncate); limit 99 → all 3 rows.
  - **Review Focus 2:** fake answers `[]` → text == `No tasks found in the cluster.`
  - nil client → `no cluster client`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/cluster/ -run 'CatNodes|LongRunning' -v`
Expected: build failure — handlers undefined.

- [ ] **Step 3: Implement the two tools**

`catnodes.go` — ports Python `cat_nodes_tool`:
- Tool: name `CatNodesTool`, description verbatim: `Lists node-level information, including node roles and load metrics. Gets information about nodes metrics in the OpenSearch cluster, including system metrics pid, name, cluster_manager, ip, port, version, build, jdk, along with disk, heap, ram, and file_desc. Can be filtered to specific metrics.` Parameter (verbatim from `CatNodesArgs`): `metrics` — `A comma-separated list of metrics to display. Available metrics include: id, name, ip, port, role, master, heap.percent, ram.percent, cpu, load_1m, load_5m, load_15m, disk.total, disk.used, disk.avail, disk.used_percent`.
- Handler: nil-client guard; CheckVersion 1.0.0; `metrics := tcr.GetString("metrics", "")`; `CatNodesRaw`; decode `[]orderedmap.OrderedMap`; empty → `No nodes found in the cluster.`; columns = `rows[0].Keys()`; cells via `row.Get(col)` → `format.CatCell(v, "N/A")`, missing key → `"N/A"`; message `Node information for the cluster` + (` (metrics: `+metrics+`)` if set); text = message + `:\n` + `format.PipeTable(cells, columns)` (same construction as GetAllocationTool).

`getlongrunningtasks.go` — ports Python `get_long_running_tasks_tool`:
- Tool: name `GetLongRunningTasksTool`, description verbatim: `Gets information about long-running tasks in the cluster, sorted by running time in descending order.` Parameter (verbatim from `GetLongRunningTasksArgs`): `limit` — `The maximum number of tasks to return. Default is 10.` as `mcp.WithNumber("limit", ..., mcp.DefaultNumber(10))` (house pattern from SearchIndexTool's `size`).
- Handler: nil-client guard; CheckVersion 1.0.0; `limit := tcr.GetInt("limit", 10)`; `CatTasksRaw`; decode rows; if `len(rows) == 0` → `No tasks found in the cluster.` (Python checks emptiness after the helper applied the limit, and a positive limit can never empty a non-empty list); then truncate only when `limit > 0 && limit < len(rows)` (Python: `if args.limit` — 0/negative does not truncate; the negative-slice bug is not ported); columns from first row; same table construction; message `Top ` + `strconv.Itoa(len(rows))` + ` long-running tasks sorted by running time` (len after truncation, like Python).

Register both in `register.go`; counts 11 → 13 in the three files.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/cluster/ -v && go test ./internal/mcpserver/ ./internal/cli/ && gofmt -l internal/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/cluster internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools/cluster): add CatNodes and GetLongRunningTasks tools"
```

---

### Task 6: cluster package — GetNodesHotThreads, GetQueryInsights

**Files:**
- Create: `internal/tools/cluster/getnodeshotthreads.go`, `getnodeshotthreads_test.go`
- Create: `internal/tools/cluster/getqueryinsights.go`, `getqueryinsights_test.go`
- Modify: `internal/tools/cluster/register.go`
- Modify: count assertions 13 → 15 (same three files)

**Interfaces:**
- Consumes: Task 3 wrappers (`HotThreadsRaw`, `QueryInsightsRaw`).
- Produces: handlers `toolGetNodesHotThreadsHandler`, `toolGetQueryInsightsHandler`. Final count: 15.

- [ ] **Step 1: Write the failing tests**

- `getnodeshotthreads_test.go`:
  - **Review Focus 5:** fake `/_nodes/hot_threads` answers text `Hot threads API header [type = cpu]\n  "quoted" line` with Content-Type text/plain → text == `Hot threads information from /_nodes/hot_threads endpoint:\n` + that body verbatim (quotes and newline untouched, no JSON re-formatting).
  - version gate 1.0.0 (low version → IsError) + nil client.
- `getqueryinsights_test.go`:
  - happy: fake `/_insights/top_queries` answers `{"top_queries":[]}` → prefix `Query insights from /_insights/top_queries endpoint:\n` + body verbatim.
  - **Review Focus 3:** fake cluster answering `/` with version `2.11.0` → IsError containing `below the required 2.12.0`; version `2.12.0` → success; probe failure (server closing `/` with 500... use a client whose `/` returns 500 → CheckVersion fails open → request runs and the insights call's own error surfaces as IsError).
  - nil client → `no cluster client`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/cluster/ -run 'HotThreads|QueryInsights' -v`
Expected: build failure — handlers undefined.

- [ ] **Step 3: Implement the two tools**

`getnodeshotthreads.go` — ports Python `get_nodes_hot_threads_tool`:
- Tool: name `GetNodesHotThreadsTool`, description verbatim: `Gets information about hot threads in the cluster nodes from the /_nodes/hot_threads endpoint.` No parameters.
- Handler: nil-client guard; CheckVersion 1.0.0; `HotThreadsRaw`; text = `Hot threads information from /_nodes/hot_threads endpoint:\n` + `string(body)` (Python does not format the text — do not).

`getqueryinsights.go` — ports Python `get_query_insights_tool`:
- Tool: name `GetQueryInsightsTool`, description verbatim: `Gets query insights from the /_insights/top_queries endpoint, showing information about query patterns and performance.` No parameters.
- Handler: nil-client guard; `CheckVersion(ctx, client.Version{Major: 2, Minor: 12, Patch: 0})` (Python min_version 2.12.0); `QueryInsightsRaw`; text = `Query insights from /_insights/top_queries endpoint:\n` + body verbatim.

Register both; counts 13 → 15 (`want 15 (indices + cluster groups)` / `tools/list must return 15 tools`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/cluster/ -v && go test ./... && gofmt -l internal/`
Expected: PASS everywhere (e2e/integration skip without Docker/IT_OPENSEARCH_URL).

- [ ] **Step 5: Commit**

```bash
git add internal/tools/cluster internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat(tools/cluster): add GetNodesHotThreads and GetQueryInsights tools"
```

---

### Task 7: gated integration tests

**Files:**
- Create: `internal/tools/cluster/integration_test.go`

**Interfaces:**
- Consumes: all seven handlers; `IT_OPENSEARCH_URL` gating pattern from `internal/tools/indices/integration_test.go` (copy the ~20-line `integrationClient` helper — test helpers do not cross packages).
- Produces: `TestClusterIntegration` — the group's live-cluster gate.

- [ ] **Step 1: Write the test**

`TestClusterIntegration(t *testing.T)` — skips without `IT_OPENSEARCH_URL` (same helper shape as indices'). Subtests, each asserting the message prefix (and cheap content pins):

- `ListClustersTool`: prefix `Available clusters:\n`; JSON array parses and is non-empty.
- `GetClusterStateTool`: prefix `Cluster state information:\n`; contains `cluster_name`. With metric+index (`metric: "metadata"`, `index: "*"`): message contains `for metric: metadata, filtered by index: *`.
- `CatNodesTool`: prefix `Node information for the cluster:\n`; header line contains ` | `; at least one data row (a live cluster has nodes).
- `GetNodesTool`: prefix `Detailed node information for all nodes:\n`; contains `nodes`.
- `GetNodesHotThreadsTool`: prefix `Hot threads information from /_nodes/hot_threads endpoint:\n`; non-empty body.
- `GetLongRunningTasksTool`: not an error; text is either `No tasks found in the cluster.` or starts `Top ` (an idle cluster may legitimately be either).
- `GetQueryInsightsTool`: probe `c.ClusterVersion(ctx)`; if the probe fails or `v.Less(client.Version{Major: 2, Minor: 12, Patch: 0})` → `t.Skip("cluster below 2.12 or unreachable probe")`; otherwise prefix `Query insights from /_insights/top_queries endpoint:\n`.

- [ ] **Step 2: Run without the env**

Run: `go test ./internal/tools/cluster/ -run TestClusterIntegration -v`
Expected: SKIP (IT_OPENSEARCH_URL unset) — `go test ./...` stays green.

- [ ] **Step 3: Run against a live cluster (when available)**

Run: `IT_OPENSEARCH_URL=http://localhost:9200 go test ./internal/tools/cluster/ -run TestClusterIntegration -v`
Expected: PASS against a reachable cluster; if no cluster is available in this environment, record the skip and move on (working agreement: gated tests skip by default).

- [ ] **Step 4: Commit**

```bash
git add internal/tools/cluster/integration_test.go
git commit -m "test(tools/cluster): add gated integration tests"
```

---

### Task 8: e2e — cluster/nodes group over the MCP wire

**Files:**
- Modify: `tests/e2e/e2e_test.go` (seven new test methods after `TestSearchIndexTool`)

**Interfaces:**
- Consumes: the e2e suite's `callTool(name, args, wantPrefix)` helper and the 15-tool stand from Tasks 4–6.
- Produces: e2e coverage for the whole group.

- [ ] **Step 1: Write the seven tests**

Each follows `TestGetAllocationTool`'s shape (`s.callTool(name, args, prefix)`):

- `TestListClustersTool`: args `{}`, prefix `Available clusters:\n`; assert the text contains `docker-cluster`… the stand's cluster name is whatever the container reports — instead assert the JSON array is non-empty (contains `[` and is not `[]`).
- `TestGetClusterStateTool`: args `{}`, prefix `Cluster state information:\n`; contains `cluster_name`.
- `TestCatNodesTool`: args `{}`, prefix `Node information for the cluster:\n`; contains ` | `.
- `TestGetNodesTool`: args `{}`, prefix `Detailed node information for all nodes:\n`.
- `TestGetNodesHotThreadsTool`: args `{}`, prefix `Hot threads information from /_nodes/hot_threads endpoint:\n`; contains `Hot threads`.
- `TestGetLongRunningTasksTool`: args `{}` — the stand is idle but may carry background tasks; assert not-an-error and either `No tasks found in the cluster.` or the `Top ` prefix (custom check, not `callTool`'s single-prefix form).
- `TestGetQueryInsightsTool`: args `{}`, prefix `Query insights from /_insights/top_queries endpoint:\n`. **Pre-decided fallback:** if the 2.19.0 container answers 404 (endpoint absent), switch this one test to assert `result.IsError` is true and the text contains `404` — the real behaviour of the stand, recorded in a comment.

- [ ] **Step 2: Run the suite**

Run: `go test ./tests/e2e/ -v -timeout 10m`
Expected: all suite tests PASS when Docker is available; the suite skips otherwise (`Docker not available`). If Docker is unavailable in this environment, record the skip and verify `go build ./... && go vet ./...` instead.

- [ ] **Step 3: Full green + commit**

Run: `go test ./... && go vet ./... && gofmt -l .`
Expected: green/silent.

```bash
git add tests/e2e/e2e_test.go
git commit -m "test(e2e): cover the cluster/nodes group over the MCP wire"
```
# Cluster/nodes tools group — design

Date: 2026-12-15
Status: proposed (approach and ListClusters ruling chosen by maintainer)

## Intent

Add the second tool domain to the Go server: the cluster/nodes group from
`opensearch-mcp-server-py` — `ListClustersTool`, `GetClusterStateTool`,
`CatNodesTool`, `GetNodesTool`, `GetNodesHotThreadsTool`,
`GetLongRunningTasksTool`, `GetQueryInsightsTool`. Same workflow as the
indices group: client wrappers, unit tests, gated integration tests, e2e
coverage.

## Goals

- Seven tools registered through the same chain as indices: domain package
  `internal/tools/cluster`, `Register(s, c)`, aggregator wiring, tool count
  8 → 15.
- Client wrappers in `internal/opensearch_client/cluster_group.go` following
  the `do[T]` + `HijackBody` raw-body pattern.
- Unit tests (httptest fake cluster), gated integration tests
  (`IT_OPENSEARCH_URL`), e2e group tests.

## Non-goals

- Tool-visibility policy (enabled/disabled tools/categories filtering): the
  config keys exist but registration does not apply them yet; unchanged here.
- Multi-cluster registry / header cluster names (Python's ListClustersTool
  data source does not exist in the Go server).
- New TOML/config keys: no tool in this group has settings (`limit` on
  GetLongRunningTasksTool is an argument default, like Python).
  `tools.Config` stays unchanged; a `cluster.Config` block is added when the
  first setting appears.

## Approach

Mirror the indices group: one file per tool in `internal/tools/cluster`,
raw-body wrappers in the client, orderedmap dynamic-column tables where
Python builds a table from the first row's keys.

Alternatives considered and rejected:

- Per-tool client files — the indices group keeps one `*_group.go`; same here.
- Duplicating the shared helpers (`formatJSON`, `catCell`, pipe-table
  builder) per domain — rejected: 30+ tools are planned, so the third and
  fourth domains would copy the same three helpers. The helpers move to a
  leaf package `internal/tools/format` (imported by domains, never by the
  aggregator — domains must not import the aggregator, no cycle). The indices
  package is refactored in this change to import it and drop its own copies.

## ListClustersTool (maintainer ruling: option (a))

Python lists a YAML cluster registry with no backend call; the Go server has
one cluster and no registry. Ruling: return the connected cluster's name from
`GET /` (`InfoResp.ClusterName`), formatted like Python:
`Available clusters:\n["<name>"]`. New client wrapper `ClusterName(ctx)`.
Deviation: the tool can fail on an unreachable cluster (Python's cannot);
accepted — the error names the connection problem.

## Tools and endpoints

| Tool | Endpoint | Params | Version gate |
|------|----------|--------|--------------|
| ListClustersTool | `GET /` (Info) | none | none |
| GetClusterStateTool | `GET /_cluster/state/{metric}/{index}` | metric?, index? | 1.0.0 |
| CatNodesTool | `GET /_cat/nodes?format=json[&h=...]` | metrics? | 1.0.0 |
| GetNodesTool | `GET /_nodes/{node_id}/{metric}` | node_id?, metric? | 1.0.0 |
| GetNodesHotThreadsTool | `GET /_nodes/hot_threads` | none | 1.0.0 |
| GetLongRunningTasksTool | `GET /_cat/tasks?format=json&s=running_time:desc` | limit? (default 10) | 1.0.0 |
| GetQueryInsightsTool | `GET /_insights/top_queries` | none | 2.12.0 |

Version gates match Python's `TOOL_REGISTRY` min_version.

## Client wrappers (`internal/opensearch_client/cluster_group.go`)

- `ClusterStateRaw(ctx, metric, index)` — `Cluster.State` (`Metrics`,
  `Indices` slices).
- `CatNodesRaw(ctx, metrics)` — `Cat.Nodes`, `Params.H` from the comma list.
- `NodesInfoRaw(ctx, nodeID, metric)` — `Nodes.Info` (`NodeID`, `Metrics`).
- `CatTasksRaw(ctx)` — `Cat.Tasks`, `Params.Sort = ["running_time:desc"]`;
  the limit is applied in the tool (first N rows), like Python.
- `HotThreadsRaw(ctx)` — `Nodes.HotThreads` returns `*opensearch.Response`
  (text endpoint, no typed response): a small `doRaw` helper next to `do[T]`
  applies the same error mapping (status → `errorTypeForStatus`, deadline →
  `ErrTimeout`, else `ErrUpstream`) and reads the body.
- `QueryInsightsRaw(ctx)` — `/_insights/top_queries` has no SDK method
  (Python likewise calls it via `transport.perform_request`): a minimal raw
  GET through `opensearch.Client.Do` plus `doRaw`. This is the one endpoint
  in the server with no SDK typed method — the documented exception to the
  package's "every call goes through an SDK method" rule.
- `ClusterName(ctx)` — `Info` response's `ClusterName`.

## Tool behaviour (ports Python, messages verbatim)

- ListClustersTool: `Available clusters:\n` + JSON array with the cluster
  name.
- GetClusterStateTool: `Cluster state information` + optional
  ` for metric: X` + `, filtered by index: Y`, then formatted JSON.
- CatNodesTool: dynamic-column pipe table (orderedmap, first-row keys,
  `"N/A"` for missing cells); empty → `No nodes found in the cluster.`;
  message `Node information for the cluster` + optional ` (metrics: X)`.
- GetNodesTool: `Detailed node information for nodes: X` /
  `Detailed node information for all nodes` + optional ` (metrics: Y)`,
  then formatted JSON.
- GetNodesHotThreadsTool: text verbatim after
  `Hot threads information from /_nodes/hot_threads endpoint:\n`.
- GetLongRunningTasksTool: limit default 10, first N rows; dynamic-column
  table; empty → `No tasks found in the cluster.`; message
  `Top {n} long-running tasks sorted by running time`.
- GetQueryInsightsTool: formatted JSON after
  `Query insights from /_insights/top_queries endpoint:\n`.

Shared helpers move to `internal/tools/format` (`FormatJSON`, `CatCell`,
`PipeTable` — exported) and the indices package imports them, dropping its
own copies of `formatJSON`, `catCell` and `pipeTable`. The cluster package
imports the same package.

## Tests

- Client: table test in `cluster_group_test.go` asserting method/path/query
  per wrapper (`indices_group_test.go` pattern).
- Tools: per-tool httptest tests in `internal/tools/cluster` (fake-cluster
  pattern from indices), covering nil-client error, version gate, table
  formatting, limit clamp.
- Integration: `integration_test.go` gated on `IT_OPENSEARCH_URL`, one
  subtest per tool; the GetQueryInsightsTool subtest skips when the cluster
  reports below 2.12 (probe via `ClusterVersion`).
- Count updates 8 → 15: `internal/mcpserver/transport_test.go`,
  `internal/cli/run_test.go`, `tests/e2e/e2e_test.go`.
- E2E: one call test per tool asserting the message prefix.
  GetLongRunningTasksTool asserts `No tasks found in the cluster.` on the
  idle stand (small flake risk if a task is in flight; loosen to
  not-an-error if it flakes). GetQueryInsightsTool e2e on the 2.19.0
  testcontainer is expected to answer 200; if the endpoint is absent, the
  test is adjusted to the real behaviour.

## Left to the builder

- Exact shape of the raw request type for the insights GET.
- Whether `doRaw` lives in `client.go` next to `do[T]` or in
  `cluster_group.go`.
- Fixture bodies for the httptest fake cluster.
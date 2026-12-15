# Search tools group — design

Date: 2026-12-15
Status: proposed (write policy deferred by maintainer ruling)

## Intent

Add the third tool domain to the Go server: the search group from
`opensearch-mcp-server-py` — the Search Relevance Workbench, 19 tools.
Continues the same workflow as the indices (`2026-12-14-tools-indices-package-design.md`)
and cluster (`2026-12-15-tools-cluster-nodes-design.md`) slices: client wrappers,
unit tests, gated integration tests, e2e coverage.

Tools: GetQuerySetTool, CreateQuerySetTool, SampleQuerySetTool, DeleteQuerySetTool,
GetExperimentTool, CreateExperimentTool, DeleteExperimentTool,
GetJudgmentListTool, CreateJudgmentListTool, CreateUBIJudgmentListTool,
DeleteJudgmentListTool, CreateLLMJudgmentListTool,
CreateSearchConfigurationTool, GetSearchConfigurationTool,
DeleteSearchConfigurationTool, SearchQuerySetsTool,
SearchSearchConfigurationsTool, SearchJudgmentsTool, SearchExperimentsTool.

## Goals

- Nineteen tools registered through the same chain as indices/cluster: domain
  package `internal/tools/search`, `Register(s, c)`, aggregator
  wiring, tool count 15 → 34.
- Client wrappers in
  `internal/opensearch_client/search_group.go` following the
  raw-request pattern (`insightsReq`): the Go SDK v4.8.1 has no typed methods
  for the Search Relevance plugin, so every call builds its request itself.
- Python validation ported into the helpers/tool handlers: queries must be a
  JSON array; CreateExperiment checks config counts per type (PAIRWISE = 2,
  POINTWISE_EVALUATION/HYBRID_OPTIMIZER = 1) and requires judgment lists for
  the latter two; query/context_fields must be valid JSON.
- Unit tests (httptest fake cluster), gated integration tests
  (`IT_OPENSEARCH_URL`), e2e coverage.

## Non-goals

- **Write protection (allow_write) — DEFERRED (maintainer ruling 2026-12-15):**
  all 19 tools register unconditionally, same as indices/cluster today. 13 of
  them are write-only (PUT/POST/DELETE on the plugin); Python drops them from
  the registry when `allow_write=false`, and our default config is
  `AllowWrite: false` (`internal/config/toml.go:27`). The maintainer ruled to
  defer this to the future CLI-package refactoring, where write/visibility
  policy belongs. `WriteBlocked` exists in `opensearch_client/errors.go` but
  has no call site yet. Revisit when the CLI policy slice lands.
- Tool-visibility policy (enabled/disabled tools/categories filtering):
  unchanged, as in the cluster slice.
- New TOML/config keys: no tool in this group has settings.

## OpenSearch version pin

Integration tests (`IT_OPENSEARCH_URL`) and e2e tests (testcontainers) run
against **OpenSearch 3.10.1** — the minimum version that satisfies every tool
in this group (the 4 search tools require 3.5.0; the plugin tools require
3.1.0). Pinned at the e2e testcontainer image tag and documented for
integration-test runs.

## Tools and endpoints

| Tool | Endpoint | Method | Version gate |
|------|----------|--------|--------------|
| GetQuerySetTool | `/_plugins/_search_relevance/query_sets/{id}` | GET | 3.1.0 |
| CreateQuerySetTool | `/_plugins/_search_relevance/query_sets` | PUT | 3.1.0 |
| SampleQuerySetTool | `/_plugins/_search_relevance/query_sets` | POST | 3.1.0 |
| DeleteQuerySetTool | `/_plugins/_search_relevance/query_sets/{id}` | DELETE | 3.1.0 |
| GetExperimentTool | `/_plugins/_search_relevance/experiments/{id}` | GET | 3.1.0 |
| CreateExperimentTool | `/_plugins/_search_relevance/experiments` | PUT | 3.1.0 |
| DeleteExperimentTool | `/_plugins/_search_relevance/experiments/{id}` | DELETE | 3.1.0 |
| GetJudgmentListTool | `/_plugins/_search_relevance/judgments/{id}` | GET | 3.1.0 |
| CreateJudgmentListTool | `/_plugins/_search_relevance/judgments` | PUT | 3.1.0 |
| CreateUBIJudgmentListTool | `/_plugins/_search_relevance/judgments` | PUT | 3.1.0 |
| CreateLLMJudgmentListTool | `/_plugins/_search_relevance/judgments` | PUT | 3.1.0 |
| DeleteJudgmentListTool | `/_plugins/_search_relevance/judgments/{id}` | DELETE | 3.1.0 |
| CreateSearchConfigurationTool | `/_plugins/_search_relevance/search_configurations` | PUT | 3.1.0 |
| GetSearchConfigurationTool | `/_plugins/_search_relevance/search_configurations/{id}` | GET | 3.1.0 |
| DeleteSearchConfigurationTool | `/_plugins/_search_relevance/search_configurations/{id}` | DELETE | 3.1.0 |
| SearchQuerySetsTool | `/_plugins/_search_relevance/query_sets/_search` | POST | 3.5.0 |
| SearchSearchConfigurationsTool | `/_plugins/_search_relevance/search_configurations/_search` | POST | 3.5.0 |
| SearchJudgmentsTool | `/_plugins/_search_relevance/judgments/_search` | POST | 3.5.0 |
| SearchExperimentsTool | `/_plugins/_search_relevance/experiments/_search` | POST | 3.5.0 |

Version gates match Python's `TOOL_REGISTRY` min_version (3.1.0 for the 15
plugin tools, 3.5.0 for the 4 search tools), enforced through the same
fail-open `CheckVersion` as GetQueryInsightsTool.

## Approach

Mirror the cluster group: one file per tool in
`internal/tools/search` with exported `ToolName` constants; raw-body
wrappers in one `search_group.go` file using the `insightsReq`
pattern (custom request type with `GetRequest`, `c.api.Client.Do`). Bodies are
JSON built per tool, verbatim cluster replies printed via `format.FormatJSON`.

Alternatives considered and rejected:

- Typed SDK wrappers — impossible: the SDK generates no methods for the
  Search Relevance plugin (openapi has only `search_relevance.get_node_stats`).
- One giant wrapper per entity (query_sets/search_configurations/judgments/
  experiments) — rejected: the per-tool files keep the domain package the same
  shape as indices/cluster, and each tool's validation differs.

## Tests

- Client: table test in `search_group_test.go` asserting
  method/path/body per wrapper (`cluster_group_test.go` pattern).
- Tools: per-tool httptest tests in `internal/tools/search`
  (fake-cluster pattern), covering nil-client error, version gate, body
  validation errors (queries not an array, bad config counts, bad JSON).
- Integration: `integration_test.go` gated on `IT_OPENSEARCH_URL`, one
  subtest per tool. The integration cluster must run OpenSearch 3.10.1.
- Count updates 15 → 34: `internal/mcpserver/transport_test.go`,
  `internal/cli/run_test.go`, `tests/e2e/e2e_test.go`.
- E2E: one call test per tool asserting the message prefix; the e2e
  testcontainer must run OpenSearch 3.10.1 (bumped from 2.19.0 — the plugin
  needs 3.x, and the 4 search tools need 3.5.0+).

## Left to the builder

- Exact raw request type(s): one per method+path, or one parameterised type.
- Whether validation lives in the client wrappers or the tool handlers
  (Python keeps it in the helpers — mirror that).
- Fixture bodies for the httptest fake cluster.
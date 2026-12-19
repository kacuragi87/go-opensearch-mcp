# E2E tests

The e2e tests run against a real OpenSearch cluster via **testcontainers-go**.
No manual setup needed — testcontainers starts OpenSearch 3.10.1 automatically.

## Running the tests

```bash
go test ./tests/e2e -v
```

Requires Docker. The test suite:
1. Starts OpenSearch 3.10.1 in a container
2. Seeds the `dev` index with test data
3. Builds the server from the repo's Dockerfile
4. Runs a full MCP session over streamable HTTP
5. Exercises the registered tools (43 total) through the MCP client

## Coverage

- **Indices tools**: 8 tools (ListIndex, IndexMapping, GetIndexInfo, GetIndexStats, GetShards, GetSegments, GetAllocation, SearchIndex)
- **Cluster tools**: 7 tools (ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights)
- **Search tools**: 14 CRUD operations + 4 search tools (SearchQuerySets, SearchSearchConfigurations, SearchJudgments, SearchExperiments)
- **Core tools**: 2 tools (PPLQuery, GenericOpenSearchApi)

Total: **34 tests** covering 33 of the 43 tools (the 7 agentic memory tools get 2 error-form wire tests; see tests/e2e/README.md).

## Skipped tools

Three tools are skipped in e2e because they require plugins not available in
vanilla OpenSearch:

- **SampleQuerySetTool**, **CreateUBIJudgmentListTool**: require UBI (User
  Behavior Insights) indices to be populated
- **CreateLLMJudgmentListTool**: requires ML Commons with a registered LLM model

These tools have unit tests that verify their handler logic. Manual testing
against a cluster with these plugins enabled is recommended for full coverage.

## Why no integration tests?

Previously, integration tests (`internal/tools/*/integration_test.go`) verified
tool handlers directly against a real cluster, gated on `IT_OPENSEARCH_URL`.

These were removed because:
- **E2E tests already cover the same tools** through the full MCP wire
- **Integration tests duplicated setup logic** (client initialization, cluster connection)
- **E2E tests are the acceptance gate** — they verify the complete stack, not just individual handlers

The single test suite (e2e) is simpler to maintain and provides stronger
guarantees about the production path.

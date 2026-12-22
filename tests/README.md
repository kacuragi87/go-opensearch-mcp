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
5. Exercises the registered tools (47 total) through the MCP client

The default policy serves only the 9 `core_tools` tools, and 11 indices/cluster
reads sit in no built-in category, so the suite starts the server container
with a TOML file (loaded via `--config`) enabling everything via
`enabled_tools_regex = [".*"]` (the Python fixture's approach) — that is what
makes `TestListTools`' full 47-tool assertion valid.

## Coverage

- **Indices tools**: 11 tools (ListIndex, IndexMapping, GetIndexInfo, GetIndexStats, GetShards, GetSegments, GetAllocation, SearchIndex, Count, Explain, Msearch)
- **Cluster tools**: 8 tools (ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights, ClusterHealth)
- **Search tools**: 19 tools total (SampleQuerySet, CreateQuerySet, DeleteQuerySet, GetQuerySet, SearchQuerySets; CreateSearchConfiguration, GetSearchConfiguration, DeleteSearchConfiguration, SearchSearchConfigurations; CreateJudgmentList, CreateUBIJudgmentList, CreateLLMJudgmentList, GetJudgmentList, DeleteJudgmentList, SearchJudgments; CreateExperiment, GetExperiment, DeleteExperiment, SearchExperiments) — 14 exercised by name in e2e (16 of the 19 per tests/e2e/README.md, which counts tools exercised inside other funcs' setup/cleanup); the three plugin-gated ones below are Skip'd
- **Core tools**: 2 tools (PPLQuery, GenericOpenSearchApi)
- **Agentic memory tools**: 7 tools (CreateAgenticMemorySession, AddAgenticMemories, GetAgenticMemory, UpdateAgenticMemory, DeleteAgenticMemoryByID, DeleteAgenticMemoryByQuery, SearchAgenticMemory) — 2 error-form wire tests (CreateAgenticMemorySession, SearchAgenticMemory); the rest are covered by unit tests (the vanilla stand has no ML Commons memory endpoints)

Total: **41 test functions** (39 suite methods + `TestE2ESuite` +
`TestSeedDevIndex`), of which 3 suite methods are Skip'd — the three
plugin-gated tools listed below. Counting only non-skipped tests as coverage:
36 suite methods exercising 35 of the 47 tools by primary call — 8 indices +
7 cluster + 14 of the 19 search + 2 core + 2 agentic-memory error-form wire
tests + 4 generated (ClusterHealth, Count, Explain, Msearch; Count is called
twice, with and without a body). The generated-tool coverage lives in
`coregenerated_test.go`. 14 distinct search tool names appear as primary calls;
tests/e2e/README.md's "16 of the 19 search tools" is its own counting
convention (tools exercised inside a func's setup/cleanup) and is left as-is.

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
tool handlers directly against a real cluster, gated on an environment
variable naming the cluster to test against.

These were removed because:
- **E2E tests already cover the same tools** through the full MCP wire
- **Integration tests duplicated setup logic** (client initialization, cluster connection)
- **E2E tests are the acceptance gate** — they verify the complete stack, not just individual handlers

The single test suite (e2e) is simpler to maintain and provides stronger
guarantees about the production path.

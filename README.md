# go-opensearch-mcp

Go port of [opensearch-mcp-server-py](refs/opensearch-mcp-server-py): an MCP
server that exposes OpenSearch as tools over the Model Context Protocol.

## Tool groups

| Group | Package | Tools |
|-------|---------|-------|
| indices | `internal/tools/indices` | ListIndex, IndexMapping, GetIndexInfo, GetIndexStats, GetShards, GetSegments, GetAllocation, SearchIndex |
| cluster | `internal/tools/cluster` | ListClusters, GetClusterState, CatNodes, GetNodes, GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights |
| search | `internal/tools/search` | Search Relevance Workbench (19 tools) |
| core | `internal/tools/core` | PPLQuery, GenericOpenSearchApi |
| agentic memory | `internal/tools/agenticmemory` | CreateAgenticMemorySession, AddAgenticMemories, GetAgenticMemory, UpdateAgenticMemory, DeleteAgenticMemoryByID, DeleteAgenticMemoryByQuery, SearchAgenticMemory (7 tools, category `agentic_memory`, min version 3.3.0) |

Total: 43 tools.

## Known limitations

### LogPatternAnalysisTool is not implemented

The Python reference's skills group
(`SKILLS_TOOLS_REGISTRY` in `refs/opensearch-mcp-server-py/src/tools/skills_tools.py`)
contains three tools: DataDistributionTool, LogPatternAnalysisTool and
MetricChangeAnalysisTool.

LogPatternAnalysisTool clusters raw log messages with machine learning
(numpy KMeans + scipy hierarchical agglomerative clustering). Porting that
clustering logic into this server was explicitly ruled out — it would drag
scikit-learn-scale dependencies into the Go port.

**Future direction:** a small sidecar service running next to this server
that implements the clustering logic, with the server calling it. Until then
LogPatternAnalysisTool has no Go counterpart. DataDistributionTool and
MetricChangeAnalysisTool are pure client-side analysis (no ML) and remain
candidates for a future skills slice.

### Memory tools are not implemented

The Python reference's memory group
(`MEMORY_TOOLS_REGISTRY` in `refs/opensearch-mcp-server-py/src/tools/memory_tools.py`)
contains SaveMemoryTool, SearchMemoryTool and DeleteMemoryTool — persistent
agent memory over an OpenSearch index.

Implementation is deferred: the group requires AWS integration. The memory
index is created through the AWS OpenSearch Service API with
`semantic_enrichment` (an AWS-only feature; AOSS additionally needs a data
access policy), and semantic search depends on it. The Go port has no AWS
SDK, and the tools are gated behind `MEMORY_TOOLS_ENABLED` in the reference.
A future slice needs `aws-sdk-go-v2` (or a sidecar) plus a decision on the
semantic-enrichment dependency.

## Development

```bash
go test ./...        # local tests; e2e skips without Docker
go test ./tests/e2e  # e2e suite (testcontainers, needs Docker)
```

Specs and plans live in `docs/superpowers/` (English only, per AGENTS.md).
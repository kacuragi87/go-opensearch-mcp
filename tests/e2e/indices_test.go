package e2e

import (
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
)

// Indices tools e2e tests.

func (s *E2ESuite) TestListIndexTool() {
	text := s.callTool(indices.ToolNameListIndex, map[string]any{"include_detail": false}, "Indices:\n")
	s.Contains(text, "dev", "ListIndexTool: dev must be in the names")
}

func (s *E2ESuite) TestIndexMappingTool() {
	s.callTool(indices.ToolNameIndexMapping, map[string]any{"index": "dev"}, "Mapping for dev:\n")
}

func (s *E2ESuite) TestGetIndexInfoTool() {
	s.callTool(indices.ToolNameGetIndexInfo, map[string]any{"index": "dev"}, "Detailed information for index: dev:\n")
}

func (s *E2ESuite) TestGetIndexStatsTool() {
	s.callTool(indices.ToolNameGetIndexStats, map[string]any{"index": "dev"}, "Statistics for index: dev:\n")
}

func (s *E2ESuite) TestGetShardsTool() {
	s.callTool(indices.ToolNameGetShards, map[string]any{"index": "dev"}, "index | shard | prirep | state | docs | store | ip | node\n")
}

func (s *E2ESuite) TestGetSegmentsTool() {
	s.callTool(indices.ToolNameGetSegments, map[string]any{"index": "dev"}, "Segment information for index: dev:\n")
}

func (s *E2ESuite) TestGetAllocationTool() {
	s.callTool(indices.ToolNameGetAllocation, map[string]any{}, "Allocation information from /_cat/allocation endpoint:\n")
}

func (s *E2ESuite) TestSearchIndexTool() {
	text := s.callTool(indices.ToolNameSearchIndex, map[string]any{
		"index":     "dev",
		"query_dsl": `{"query":{"match":{"description":"agent"}}}`,
		"size":      5,
	}, "Search results from dev (JSON format):\n")
	s.Contains(text, `"hits"`, "SearchIndexTool: response must contain hits")
}

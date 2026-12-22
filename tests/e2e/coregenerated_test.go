package e2e

import (
	"strings"

	cluster "github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// Generated core-tool e2e tests (spec 2026-12-22-core-tools-parity). These four
// tools return the raw response body with no message prefix, so the assertions
// check JSON content rather than a message prefix. The cluster-health and
// count-with-body calls also validate Review Focus 1: whether OpenSearch accepts
// a body on a GET request — the generator's endpoint selection always picks GET
// and the body rides on it. If the live cluster rejects that, the call fails and
// the failure is reported, not papered over by switching to POST.

func (s *E2ESuite) TestClusterHealthTool() {
	text := s.callRawTool(cluster.ToolNameClusterHealth, map[string]any{})
	s.Contains(text, `"status"`, "ClusterHealthTool: response must contain status")
}

func (s *E2ESuite) TestCountToolNoIndex() {
	text := s.callRawTool(indices.ToolNameCount, map[string]any{})
	s.Contains(text, `"count"`, "CountTool: response must contain count")
}

// TestCountToolWithBody validates GET-with-body against the live cluster
// (Review Focus 1): the tool selects GET /dev/_count and rides the query body on
// it. A rejection here is a real parity finding to report, not to hide.
func (s *E2ESuite) TestCountToolWithBody() {
	text := s.callRawTool(indices.ToolNameCount, map[string]any{
		"index": "dev",
		"body":  `{"query":{"match_all":{}}}`,
	})
	s.Contains(text, `"count"`, "CountTool: response must contain count")
}

func (s *E2ESuite) TestExplainTool() {
	// The seeded docs have auto-generated IDs, so fetch a real one first via
	// SearchIndexTool, then explain it.
	searchText := s.callTool(indices.ToolNameSearchIndex, map[string]any{
		"index":     "dev",
		"query_dsl": `{"query":{"match_all":{}}}`,
		"size":      1,
	}, "Search results from dev (JSON format):\n")
	id := extractFirstHitID(searchText)
	s.NotEmpty(id, "ExplainTool: could not find a doc id in the search response")

	text := s.callRawTool(indices.ToolNameExplain, map[string]any{
		"index": "dev",
		"id":    id,
		"body":  `{"query":{"match_all":{}}}`,
	})
	s.True(strings.Contains(text, `"matched"`) || strings.Contains(text, `"explanation"`),
		"ExplainTool: response must contain matched or explanation, got %q", text)
}

func (s *E2ESuite) TestMsearchTool() {
	// The NDJSON header uses the index-as-string form: OpenSearch 2.x parses
	// {"index":"dev"} but misreads the object form {"index":{"_index":"dev"}} as
	// a literal index name, so the test sends the form the server accepts. The
	// _msearch response is a {"took":...,"responses":[...]} wrapper, not a bare
	// array.
	text := s.callRawTool(indices.ToolNameMsearch, map[string]any{
		"body": []any{
			map[string]any{"index": "dev"},
			map[string]any{"query": map[string]any{"match_all": map[string]any{}}},
			map[string]any{"index": "dev"},
			map[string]any{"query": map[string]any{"match": map[string]any{"description": map[string]any{"query": "agent"}}}},
		},
	})
	s.Contains(text, `"responses"`, "MsearchTool: response must be the _msearch responses wrapper, got %q", text)
	s.Contains(text, `"hits"`, "MsearchTool: each result must contain hits")
}

// callRawTool invokes a tool that returns the bare response body and returns its
// text, failing on a CallTool error or an isError result.
func (s *E2ESuite) callRawTool(name string, args map[string]any) string {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "%s: CallTool error", name)
	s.Require().False(result.IsError, "%s: tool error: %s", name, resultText(result))
	return resultText(result)
}

// extractFirstHitID pulls the first hit's _id out of a SearchIndexTool JSON
// response. The hits array follows "hits":{"total":...,"hits":[, so the marker
// skips past the total object.
func extractFirstHitID(text string) string {
	const marker = `"hits":[`
	i := strings.Index(text, marker)
	if i < 0 {
		return ""
	}
	rest := text[i+len(marker):]
	idMarker := `"_id":"`
	j := strings.Index(rest, idMarker)
	if j < 0 {
		return ""
	}
	rest = rest[j+len(idMarker):]
	k := strings.Index(rest, `"`)
	if k < 0 {
		return ""
	}
	return rest[:k]
}

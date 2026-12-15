package e2e

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	cluster "github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// E2ESuite is the end-to-end test suite: testcontainers starts OpenSearch and
// the server container (built from the repo's Dockerfile) once in SetupSuite,
// and the mcp-go client drives a full MCP session over streamable HTTP.
//
// Gated on Docker availability: skips in SetupSuite when the Docker daemon is
// unreachable so `go test ./...` stays green without it.
type E2ESuite struct {
	suite.Suite
	ctx    context.Context
	cancel context.CancelFunc
	client *mcpclient.Client
}

func TestE2ESuite(t *testing.T) {
	suite.Run(t, new(E2ESuite))
}

// SetupSuite builds the test stand once: network, OpenSearch, seed, server,
// and the MCP client. Every Test* method in the suite shares this stand.
func (s *E2ESuite) SetupSuite() {
	if !dockerAvailable(s.T()) {
		s.T().Skip("Docker not available; skipping e2e test")
	}

	s.ctx, s.cancel = context.WithTimeout(context.Background(), 5*time.Minute)

	// Network — both containers join one testcontainers Docker network.
	nw, err := network.New(s.ctx)
	s.Require().NoError(err, "create network")
	testcontainers.CleanupNetwork(s.T(), nw)

	// OpenSearch container.
	osC, err := testcontainers.Run(s.ctx, "opensearchproject/opensearch:2.19.0",
		testcontainers.WithEnv(map[string]string{
			"discovery.type":                    "single-node",
			"plugins.security.disabled":         "true",
			"OPENSEARCH_INITIAL_ADMIN_PASSWORD": "Str0ng!Pass2024",
		}),
		testcontainers.WithExposedPorts("9200"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithPort("9200").WithStartupTimeout(90*time.Second)),
		network.WithNetwork([]string{"opensearch"}, nw),
	)
	s.Require().NoError(err, "run opensearch")
	testcontainers.CleanupContainer(s.T(), osC)

	// Seed the dev index from the full fixture.
	osURL, err := osC.PortEndpoint(s.ctx, "9200", "http")
	s.Require().NoError(err, "opensearch endpoint")
	seedDevIndex(s.T(), osURL, "../../tests/testdata/registry-servers.csv")

	// Server container — built from the repo's Dockerfile.
	srvC, err := testcontainers.Run(s.ctx, "",
		testcontainers.WithDockerfile(testcontainers.FromDockerfile{
			Context:   "../..",
			KeepImage: true,
		}),
		testcontainers.WithEnv(map[string]string{
			"OPENSEARCH_URL": "http://opensearch:9200",
			"MCP_TRANSPORT":  "http",
			"MCP_HOST":       "0.0.0.0",
			"MCP_PORT":       "9200",
		}),
		testcontainers.WithExposedPorts("9200"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/health/liveness").WithPort("9200").WithStartupTimeout(120*time.Second)),
		network.WithNetwork([]string{"mcp-server"}, nw),
	)
	s.Require().NoError(err, "run server: %s", containerLogs(s.T(), srvC, s.ctx))
	testcontainers.CleanupContainer(s.T(), srvC)

	// MCP client over streamable HTTP.
	srvURL, err := srvC.PortEndpoint(s.ctx, "9200", "http")
	s.Require().NoError(err, "server endpoint")
	client, err := mcpclient.NewStreamableHttpClient(srvURL + "/mcp")
	s.Require().NoError(err, "create client")
	s.Require().NoError(client.Start(s.ctx), "client start")
	s.client = client

	// Initialize — the client negotiates the modern protocol automatically.
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "e2e-test", Version: "1.0"}
	initResult, err := client.Initialize(s.ctx, initReq)
	s.Require().NoError(err, "initialize")
	s.Require().NotEmpty(initResult.ProtocolVersion, "initialize: empty protocolVersion")
	s.Require().NotEmpty(initResult.ServerInfo.Name, "initialize: empty serverInfo.name")
}

// TearDownSuite closes the client and cancels the context. Containers and the
// network are cleaned up by testcontainers.Cleanup* registered in SetupSuite.
func (s *E2ESuite) TearDownSuite() {
	if s.client != nil {
		_ = s.client.Close()
	}
	if s.cancel != nil {
		s.cancel()
	}
}

// TestListTools asserts the server lists all 34 tools (indices + cluster + search groups).
func (s *E2ESuite) TestListTools() {
	toolsResult, err := s.client.ListTools(s.ctx, mcp.ListToolsRequest{})
	s.Require().NoError(err, "list tools")
	s.Len(toolsResult.Tools, 34, "tools/list must return 34 tools")
}

// TestListIndexTool asserts ListIndexTool returns index names including dev.
func (s *E2ESuite) TestListIndexTool() {
	text := s.callTool(indices.ToolNameListIndex, map[string]any{"include_detail": false}, "Indices:\n")
	s.Contains(text, "dev", "ListIndexTool: dev must be in the names")
}

// TestIndexMappingTool asserts IndexMappingTool returns the mapping for dev.
func (s *E2ESuite) TestIndexMappingTool() {
	s.callTool(indices.ToolNameIndexMapping, map[string]any{"index": "dev"}, "Mapping for dev:\n")
}

// TestGetIndexInfoTool asserts GetIndexInfoTool returns detailed info for dev.
func (s *E2ESuite) TestGetIndexInfoTool() {
	s.callTool(indices.ToolNameGetIndexInfo, map[string]any{"index": "dev"}, "Detailed information for index: dev:\n")
}

// TestGetIndexStatsTool asserts GetIndexStatsTool returns stats for dev.
func (s *E2ESuite) TestGetIndexStatsTool() {
	s.callTool(indices.ToolNameGetIndexStats, map[string]any{"index": "dev"}, "Statistics for index: dev:\n")
}

// TestGetShardsTool asserts GetShardsTool returns the shard table for dev.
func (s *E2ESuite) TestGetShardsTool() {
	s.callTool(indices.ToolNameGetShards, map[string]any{"index": "dev"}, "index | shard | prirep | state | docs | store | ip | node\n")
}

// TestGetSegmentsTool asserts GetSegmentsTool returns segments for dev.
func (s *E2ESuite) TestGetSegmentsTool() {
	s.callTool(indices.ToolNameGetSegments, map[string]any{"index": "dev"}, "Segment information for index: dev:\n")
}

// TestGetAllocationTool asserts GetAllocationTool returns the allocation table.
func (s *E2ESuite) TestGetAllocationTool() {
	s.callTool(indices.ToolNameGetAllocation, map[string]any{}, "Allocation information from /_cat/allocation endpoint:\n")
}

// TestSearchIndexTool asserts SearchIndexTool finds agent matches in dev.
func (s *E2ESuite) TestSearchIndexTool() {
	text := s.callTool(indices.ToolNameSearchIndex, map[string]any{
		"index":     "dev",
		"query_dsl": `{"query":{"match":{"description":"agent"}}}`,
		"size":      5,
	}, "Search results from dev (JSON format):\n")
	s.Contains(text, `"hits"`, "SearchIndexTool: response must contain hits")
}

// TestListClustersTool asserts ListClustersTool returns a non-empty cluster
// name list. The stand's cluster name is whatever the container reports, so
// the assertion is on the JSON array being non-empty, not on a name.
func (s *E2ESuite) TestListClustersTool() {
	text := s.callTool(cluster.ToolNameListClusters, map[string]any{}, "Available clusters:\n")
	list := strings.TrimPrefix(text, "Available clusters:\n")
	s.True(strings.HasPrefix(list, "[") && list != "[]", "ListClustersTool: cluster names must be a non-empty JSON array, got %q", list)
}

// TestGetClusterStateTool asserts GetClusterStateTool returns the state.
func (s *E2ESuite) TestGetClusterStateTool() {
	text := s.callTool(cluster.ToolNameGetClusterState, map[string]any{}, "Cluster state information:\n")
	s.Contains(text, "cluster_name", "GetClusterStateTool: response must contain cluster_name")
}

// TestCatNodesTool asserts CatNodesTool returns the node table.
func (s *E2ESuite) TestCatNodesTool() {
	text := s.callTool(cluster.ToolNameCatNodes, map[string]any{}, "Node information for the cluster:\n")
	s.Contains(text, " | ", "CatNodesTool: response must contain a pipe-delimited table")
}

// TestGetNodesTool asserts GetNodesTool returns detailed node information.
func (s *E2ESuite) TestGetNodesTool() {
	s.callTool(cluster.ToolNameGetNodes, map[string]any{}, "Detailed node information for all nodes:\n")
}

// TestGetNodesHotThreadsTool asserts GetNodesHotThreadsTool returns the text.
func (s *E2ESuite) TestGetNodesHotThreadsTool() {
	text := s.callTool(cluster.ToolNameGetNodesHotThreads, map[string]any{}, "Hot threads information from /_nodes/hot_threads endpoint:\n")
	s.Contains(text, "Hot threads", "GetNodesHotThreadsTool: response must contain the hot threads text")
}

// TestGetLongRunningTasksTool asserts GetLongRunningTasksTool is not an error
// and renders either the no-tasks message or the top-tasks table. The stand is
// idle but may carry background tasks, so both are legitimate.
func (s *E2ESuite) TestGetLongRunningTasksTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = cluster.ToolNameGetLongRunningTasks
	req.Params.Arguments = map[string]any{}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "GetLongRunningTasksTool: CallTool error")
	s.Require().False(result.IsError, "GetLongRunningTasksTool: tool error: %s", resultText(result))
	text := resultText(result)
	s.True(text == "No tasks found in the cluster." || strings.HasPrefix(text, "Top "),
		"GetLongRunningTasksTool: text = %q; want the no-tasks message or the Top prefix", text)
}

// TestGetQueryInsightsTool asserts GetQueryInsightsTool returns the insights.
// Fallback (pre-decided): if the 2.19.0 container answers 404 because the
// endpoint is absent, the test asserts the error instead — the real behaviour
// of the stand.
func (s *E2ESuite) TestGetQueryInsightsTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = cluster.ToolNameGetQueryInsights
	req.Params.Arguments = map[string]any{}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "GetQueryInsightsTool: CallTool error")
	text := resultText(result)
	if !result.IsError {
		s.Require().True(strings.HasPrefix(text, "Query insights from /_insights/top_queries endpoint:\n"),
			"GetQueryInsightsTool: text = %q; want the query-insights prefix", text)
		return
	}
	// The endpoint is absent on this stand: the error names the status.
	s.Contains(text, "404", "GetQueryInsightsTool: unexpected error: %s", text)
}

// callTool invokes a tool through the MCP client and asserts the text prefix.
func (s *E2ESuite) callTool(name string, args map[string]any, wantPrefix string) string {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "%s: CallTool error", name)
	s.Require().False(result.IsError, "%s: tool error: %s", name, resultText(result))
	text := resultText(result)
	s.Require().True(strings.HasPrefix(text, wantPrefix), "%s: text = %q; want prefix %q", name, text, wantPrefix)
	return text
}

// dockerAvailable reports whether the Docker daemon is reachable. The suite
// skips when it is not, so `go test ./...` stays green without Docker.
func dockerAvailable(t *testing.T) bool {
	t.Helper()
	transports := []string{"unix:///var/run/docker.sock", "http://localhost:2375"}
	for _, addr := range transports {
		client := &http.Client{
			Transport: &http.Transport{},
			Timeout:   2 * time.Second,
		}
		if strings.HasPrefix(addr, "unix://") {
			client.Transport = &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", strings.TrimPrefix(addr, "unix://"))
				},
			}
		}
		resp, err := client.Get("http://localhost/v1.24/version")
		if err == nil {
			resp.Body.Close()
			return true
		}
	}
	return false
}

// resultText extracts the text from the first content item of a CallToolResult.
func resultText(result *mcp.CallToolResult) string {
	if len(result.Content) == 0 {
		return ""
	}
	if tc, ok := result.Content[0].(mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

// containerLogs returns the container's logs for error reporting.
func containerLogs(t *testing.T, ctr testcontainers.Container, ctx context.Context) string {
	t.Helper()
	logs, err := ctr.Logs(ctx)
	if err != nil {
		return fmt.Sprintf("(logs unavailable: %v)", err)
	}
	defer logs.Close()
	b, err := io.ReadAll(logs)
	if err != nil {
		return fmt.Sprintf("(logs unreadable: %v)", err)
	}
	return string(b)
}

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

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// TestE2EIndicesGroup is the project's first end-to-end test: testcontainers
// starts OpenSearch, a Dockerfile-built server container runs the MCP server,
// and the mcp-go client drives a full MCP session (initialize → tools/list →
// tools/call × 8) over streamable HTTP, asserting every indices-group tool.
//
// Gated on Docker availability: skips when the Docker daemon is unreachable so
// `go test ./...` stays green without it.
func TestE2EIndicesGroup(t *testing.T) {
	if !dockerAvailable(t) {
		t.Skip("Docker not available; skipping e2e test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// 1. Network — both containers join one testcontainers Docker network.
	nw, err := network.New(ctx)
	if err != nil {
		t.Fatalf("create network: %v", err)
	}
	testcontainers.CleanupNetwork(t, nw)

	// 2. OpenSearch container.
	osC, err := testcontainers.Run(ctx, "opensearchproject/opensearch:2",
		testcontainers.WithEnv(map[string]string{
			"discovery.type":                    "single-node",
			"plugins.security.disabled":         "true",
			"OPENSEARCH_INITIAL_ADMIN_PASSWORD": "Str0ng!Pass2024",
		}),
		testcontainers.WithExposedPorts("9200"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithPort("9200").WithStartupTimeout(90*time.Second)),
		network.WithNetwork([]string{"opensearch"}, nw),
	)
	if err != nil {
		t.Fatalf("run opensearch: %v", err)
	}
	testcontainers.CleanupContainer(t, osC)

	// 3. Seed the dev index from the full fixture.
	osURL, err := osC.PortEndpoint(ctx, "9200", "http")
	if err != nil {
		t.Fatalf("opensearch endpoint: %v", err)
	}
	seedDevIndex(t, osURL, "../../tests/testdata/registry-servers.csv")

	// 4. Server container — built from the repo's Dockerfile.
	srvC, err := testcontainers.Run(ctx, "",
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
	if err != nil {
		t.Fatalf("run server: %v\nlogs: %s", err, containerLogs(t, srvC, ctx))
	}
	testcontainers.CleanupContainer(t, srvC)

	// 5. MCP client over streamable HTTP.
	srvURL, err := srvC.PortEndpoint(ctx, "9200", "http")
	if err != nil {
		t.Fatalf("server endpoint: %v", err)
	}
	client, err := mcpclient.NewStreamableHttpClient(srvURL + "/mcp")
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	defer client.Close()

	if err := client.Start(ctx); err != nil {
		t.Fatalf("client start: %v", err)
	}

	// 6. Initialize — the client negotiates the modern protocol automatically.
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "e2e-test", Version: "1.0"}
	initResult, err := client.Initialize(ctx, initReq)
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if initResult.ProtocolVersion == "" {
		t.Error("initialize: empty protocolVersion")
	}
	if initResult.ServerInfo.Name == "" {
		t.Error("initialize: empty serverInfo.name")
	}

	// 7. ListTools — assert 8 tools.
	toolsResult, err := client.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(toolsResult.Tools) != 8 {
		t.Errorf("tools/list returned %d tools; want 8", len(toolsResult.Tools))
	}

	// 8. CallTool × 8 — every indices-group tool.
	callTool := func(t *testing.T, name string, args map[string]any, wantPrefix string) string {
		t.Helper()
		req := mcp.CallToolRequest{}
		req.Params.Name = name
		req.Params.Arguments = args
		result, err := client.CallTool(ctx, req)
		if err != nil {
			t.Fatalf("%s: CallTool error: %v", name, err)
		}
		if result.IsError {
			text := resultText(result)
			t.Fatalf("%s: tool error: %s", name, text)
		}
		text := resultText(result)
		if !strings.HasPrefix(text, wantPrefix) {
			t.Errorf("%s: text = %q; want prefix %q", name, text, wantPrefix)
		}
		return text
	}

	t.Run("ListIndexTool", func(t *testing.T) {
		text := callTool(t, "ListIndexTool", map[string]any{"include_detail": false}, "Indices:\n")
		if !strings.Contains(text, "dev") {
			t.Errorf("ListIndexTool: text = %q; want dev in names", text)
		}
	})

	t.Run("IndexMappingTool", func(t *testing.T) {
		callTool(t, "IndexMappingTool", map[string]any{"index": "dev"}, "Mapping for dev:\n")
	})

	t.Run("GetIndexInfoTool", func(t *testing.T) {
		callTool(t, "GetIndexInfoTool", map[string]any{"index": "dev"}, "Detailed information for index: dev:\n")
	})

	t.Run("GetIndexStatsTool", func(t *testing.T) {
		callTool(t, "GetIndexStatsTool", map[string]any{"index": "dev"}, "Statistics for index: dev:\n")
	})

	t.Run("GetShardsTool", func(t *testing.T) {
		callTool(t, "GetShardsTool", map[string]any{"index": "dev"}, "index | shard | prirep | state | docs | store | ip | node\n")
	})

	t.Run("GetSegmentsTool", func(t *testing.T) {
		callTool(t, "GetSegmentsTool", map[string]any{"index": "dev"}, "Segment information for index: dev:\n")
	})

	t.Run("GetAllocationTool", func(t *testing.T) {
		callTool(t, "GetAllocationTool", map[string]any{}, "Allocation information from /_cat/allocation endpoint:\n")
	})

	t.Run("SearchIndexTool", func(t *testing.T) {
		text := callTool(t, "SearchIndexTool", map[string]any{
			"index":     "dev",
			"query_dsl": `{"query":{"match":{"description":"agent"}}}`,
			"size":      5,
		}, "Search results from dev (JSON format):\n")
		if !strings.Contains(text, `"hits"`) {
			t.Errorf("SearchIndexTool: text = %q; want hits in the response", text)
		}
	})
}

// dockerAvailable reports whether the Docker daemon is reachable. The test
// skips when it is not, so `go test ./...` stays green without Docker.
func dockerAvailable(t *testing.T) bool {
	t.Helper()
	// Try the unix socket (the default on Linux/macOS) and the TCP endpoint.
	// A simple HTTP GET to the Docker API version endpoint is enough: if the
	// daemon answers, it is up.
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
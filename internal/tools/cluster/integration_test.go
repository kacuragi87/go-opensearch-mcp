package cluster

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// integrationClient builds a client against the cluster named by
// IT_OPENSEARCH_URL, or skips the test when the env is unset. SSL verification
// is off because the dev cluster uses a self-signed certificate.
func integrationClient(t *testing.T) *client.Client {
	t.Helper()
	url := os.Getenv("IT_OPENSEARCH_URL")
	if url == "" {
		t.Skip("IT_OPENSEARCH_URL not set; skipping integration test")
	}
	c, err := client.New(client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   10 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// callTool invokes a handler and returns its text, failing on a Go error.
func callTool(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) string {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	tcr.Params.Arguments = args
	res, err := handler(context.Background(), c, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		text, _ := textOf(t, res)
		t.Fatalf("tool error: %s", text)
	}
	text, _ := textOf(t, res)
	return text
}

// TestClusterIntegration exercises the whole cluster/nodes group against a
// real cluster. Gated on IT_OPENSEARCH_URL; skips when unset so `go test ./...`
// stays green without Docker (working agreement).
func TestClusterIntegration(t *testing.T) {
	c := integrationClient(t)

	t.Run(ToolNameListClusters, func(t *testing.T) {
		text := callTool(t, toolListClustersHandler, c, nil)
		if !strings.HasPrefix(text, "Available clusters:\n") {
			t.Errorf("text = %q; want the Available clusters prefix", text)
		}
		var names []string
		if err := json.Unmarshal([]byte(strings.TrimPrefix(text, "Available clusters:\n")), &names); err != nil {
			t.Fatalf("cannot parse cluster names from %q: %v", text, err)
		}
		if len(names) == 0 {
			t.Error("cluster names are empty")
		}
	})

	t.Run(ToolNameGetClusterState, func(t *testing.T) {
		text := callTool(t, toolGetClusterStateHandler, c, nil)
		if !strings.HasPrefix(text, "Cluster state information:\n") {
			t.Errorf("text = %q; want the cluster-state prefix", text)
		}
		if !strings.Contains(text, "cluster_name") {
			t.Errorf("text = %q; want cluster_name in the state", text)
		}
	})

	t.Run("GetClusterStateTool metric+index", func(t *testing.T) {
		text := callTool(t, toolGetClusterStateHandler, c, map[string]any{
			"metric": "metadata",
			"index":  "*",
		})
		if !strings.Contains(text, "for metric: metadata, filtered by index: *") {
			t.Errorf("text = %q; want the metric+index annotation", text)
		}
	})

	t.Run(ToolNameCatNodes, func(t *testing.T) {
		text := callTool(t, toolCatNodesHandler, c, nil)
		if !strings.HasPrefix(text, "Node information for the cluster:\n") {
			t.Errorf("text = %q; want the node-information prefix", text)
		}
		lines := strings.SplitN(text, "\n", 3)
		if len(lines) < 2 || !strings.Contains(lines[1], " | ") {
			t.Errorf("text = %q; want a pipe-delimited header", text)
		}
		if len(lines) < 3 {
			t.Errorf("text = %q; want at least one data row", text)
		}
	})

	t.Run(ToolNameGetNodes, func(t *testing.T) {
		text := callTool(t, toolGetNodesHandler, c, nil)
		if !strings.HasPrefix(text, "Detailed node information for all nodes:\n") {
			t.Errorf("text = %q; want the all-nodes prefix", text)
		}
		if !strings.Contains(text, "nodes") {
			t.Errorf("text = %q; want nodes in the reply", text)
		}
	})

	t.Run(ToolNameGetNodesHotThreads, func(t *testing.T) {
		text := callTool(t, toolGetNodesHotThreadsHandler, c, nil)
		if !strings.HasPrefix(text, "Hot threads information from /_nodes/hot_threads endpoint:\n") {
			t.Errorf("text = %q; want the hot-threads prefix", text)
		}
		if strings.TrimPrefix(text, "Hot threads information from /_nodes/hot_threads endpoint:\n") == "" {
			t.Error("hot threads body is empty")
		}
	})

	t.Run(ToolNameGetLongRunningTasks, func(t *testing.T) {
		text := callTool(t, toolGetLongRunningTasksHandler, c, nil)
		if text != "No tasks found in the cluster." && !strings.HasPrefix(text, "Top ") {
			t.Errorf("text = %q; want either the no-tasks message or the Top prefix", text)
		}
	})

	t.Run(ToolNameGetQueryInsights, func(t *testing.T) {
		v, err := c.ClusterVersion(context.Background())
		if err != nil || v.Less(client.Version{Major: 2, Minor: 12, Patch: 0}) {
			t.Skip("cluster below 2.12 or unreachable probe")
		}
		// A 2.12+ cluster without the query-insights plugin answers 404: the
		// tool errors, and the e2e test for the same tool tolerates that, so
		// this subtest skips instead of failing an opt-in run.
		tcr := mcp.CallToolRequest{}
		res, herr := toolGetQueryInsightsHandler(context.Background(), c, tcr)
		if herr != nil {
			t.Fatalf("handler returned a Go error: %v", herr)
		}
		if res.IsError {
			text, _ := textOf(t, res)
			if strings.Contains(text, "404") {
				t.Skip("cluster lacks the query-insights endpoint (404)")
			}
			t.Fatalf("tool error: %s", text)
		}
		text, _ := textOf(t, res)
		if !strings.HasPrefix(text, "Query insights from /_insights/top_queries endpoint:\n") {
			t.Errorf("text = %q; want the query-insights prefix", text)
		}
	})
}

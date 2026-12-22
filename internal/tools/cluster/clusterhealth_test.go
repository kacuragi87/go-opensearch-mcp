package cluster

import (
	"strings"
	"testing"
)

// TestClusterHealthTool pins the bare-response contract: the generated tool
// returns the raw cluster-health body with no message prefix (Python's
// tool_generator returns json.dumps(response) bare; spec §Response and errors).
// No index → GET /_cluster/health.
func TestClusterHealthTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cluster/health": `{"status":"green"}`,
	})
	text, isError := call(t, toolClusterHealthHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if text != `{"status":"green"}` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	last := fc.lastRequest(t)
	if last.Path != "/_cluster/health" {
		t.Errorf("path = %q; want /_cluster/health", last.Path)
	}
	if last.Method != "GET" {
		t.Errorf("method = %q; want GET", last.Method)
	}
}

// TestClusterHealthToolWithIndex: a non-empty index scopes the request to
// GET /_cluster/health/{index}.
func TestClusterHealthToolWithIndex(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cluster/health/my-index": `{"status":"green","index":"my-index"}`,
	})
	text, isError := call(t, toolClusterHealthHandler, fc.client(t), map[string]any{
		"index": "my-index",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if text != `{"status":"green","index":"my-index"}` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	if last := fc.lastRequest(t); last.Path != "/_cluster/health/my-index" {
		t.Errorf("path = %q; want /_cluster/health/my-index", last.Path)
	}
}

// TestClusterHealthToolVersionGate pins the 1.0.0 gate: a cluster reporting
// 0.9.0 is rejected with the CheckVersion message.
func TestClusterHealthToolVersionGate(t *testing.T) {
	fc := startCluster(t, "0.9.0", map[string]string{
		"/_cluster/health": `{"status":"green"}`,
	})
	text, isError := call(t, toolClusterHealthHandler, fc.client(t), nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestClusterHealthToolNilClient(t *testing.T) {
	text, isError := call(t, toolClusterHealthHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

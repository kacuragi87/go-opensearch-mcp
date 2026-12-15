package cluster

import (
	"strings"
	"testing"
)

func TestGetClusterStateTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cluster/state": `{"cluster_name":"docker-cluster","version":1}`,
	})
	text, isError := call(t, toolGetClusterStateHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Cluster state information:\n{\"cluster_name\":\"docker-cluster\",\"version\":1}"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Path != "/_cluster/state" {
		t.Errorf("path = %q; want /_cluster/state", last.Path)
	}
}

func TestGetClusterStateToolMetricIndex(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cluster/state/nodes/dev": `{"cluster_name":"docker-cluster"}`,
	})
	text, isError := call(t, toolGetClusterStateHandler, fc.client(t), map[string]any{
		"metric": "nodes",
		"index":  "dev",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	wantPrefix := "Cluster state information for metric: nodes, filtered by index: dev:\n"
	if !strings.HasPrefix(text, wantPrefix) {
		t.Errorf("text = %q; want prefix %q", text, wantPrefix)
	}
	if last := fc.lastRequest(t); last.Path != "/_cluster/state/nodes/dev" {
		t.Errorf("path = %q; want /_cluster/state/nodes/dev", last.Path)
	}
}

// TestGetClusterStateToolVersionGate pins the 1.0.0 gate: a cluster reporting
// 0.9.0 is rejected with the CheckVersion message.
func TestGetClusterStateToolVersionGate(t *testing.T) {
	fc := startCluster(t, "0.9.0", map[string]string{
		"/_cluster/state": `{"cluster_name":"docker-cluster"}`,
	})
	text, isError := call(t, toolGetClusterStateHandler, fc.client(t), nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestGetClusterStateToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetClusterStateHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

package cluster

import (
	"strings"
	"testing"
)

func TestGetNodesTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_nodes": `{"nodes":{"n1":{"name":"node-1"}}}`,
	})
	text, isError := call(t, toolGetNodesHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Detailed node information for all nodes:\n{\"nodes\":{\"n1\":{\"name\":\"node-1\"}}}"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Path != "/_nodes" {
		t.Errorf("path = %q; want /_nodes", last.Path)
	}
}

func TestGetNodesToolNodeIDMetric(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_nodes/n1/jvm": `{"nodes":{"n1":{"jvm":{}}}}`,
	})
	text, isError := call(t, toolGetNodesHandler, fc.client(t), map[string]any{
		"node_id": "n1",
		"metric":  "jvm",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	wantPrefix := "Detailed node information for nodes: n1 (metrics: jvm):\n"
	if !strings.HasPrefix(text, wantPrefix) {
		t.Errorf("text = %q; want prefix %q", text, wantPrefix)
	}
	if last := fc.lastRequest(t); last.Path != "/_nodes/n1/jvm" {
		t.Errorf("path = %q; want /_nodes/n1/jvm", last.Path)
	}
}

func TestGetNodesToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetNodesHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

package cluster

import (
	"strings"
	"testing"
)

// TestGetNodesHotThreadsTool pins Review Focus 5: the endpoint answers text,
// not JSON, and the tool emits it verbatim — quotes and newlines untouched,
// no JSON re-formatting.
func TestGetNodesHotThreadsTool(t *testing.T) {
	body := "Hot threads API header [type = cpu]\n  \"quoted\" line"
	fc := startCluster(t, "", map[string]string{"/_nodes/hot_threads": body})
	text, isError := call(t, toolGetNodesHotThreadsHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Hot threads information from /_nodes/hot_threads endpoint:\n" + body
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetNodesHotThreadsToolVersionGate(t *testing.T) {
	fc := startCluster(t, "0.9.0", map[string]string{"/_nodes/hot_threads": "text"})
	text, isError := call(t, toolGetNodesHotThreadsHandler, fc.client(t), nil)
	if !isError || !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q, isError = %v; want the version gate error", text, isError)
	}
}

func TestGetNodesHotThreadsToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetNodesHotThreadsHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

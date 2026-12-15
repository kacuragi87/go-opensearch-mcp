package cluster

import (
	"strings"
	"testing"
)

func TestCatNodesTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/nodes": `[{"id":"abc123","name":"node-1","ip":"172.17.0.2"},{"id":"def456","name":"node-2","ip":"172.17.0.3"}]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Node information for the cluster:\nid | name | ip\nabc123 | node-1 | 172.17.0.2\ndef456 | node-2 | 172.17.0.3\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

// TestCatNodesToolColumnOrder pins that columns come from the first row's
// keys in cluster order (orderedmap).
func TestCatNodesToolColumnOrder(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/nodes": `[{"ip":"172.17.0.2","name":"node-1"},{"ip":"172.17.0.3","name":"node-2"}]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || lines[1] != "ip | name" {
		t.Errorf("header = %q; want ip | name", lines[1])
	}
}

// TestCatNodesToolMissingCell pins that a row missing a column renders N/A
// (Python .get(col, 'N/A')).
func TestCatNodesToolMissingCell(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/nodes": `[{"id":"abc123","name":"node-1"},{"id":"def456"}]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.Contains(text, "def456 | N/A") {
		t.Errorf("text = %q; want the missing name rendered as N/A", text)
	}
}

// TestCatNodesToolEmpty pins Review Focus 2: no nodes → the fixed message,
// never an empty table.
func TestCatNodesToolEmpty(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/nodes": `[]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if text != "No nodes found in the cluster." {
		t.Errorf("text = %q; want the no-nodes message", text)
	}
}

func TestCatNodesToolWithMetrics(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/nodes": `[{"name":"node-1","ip":"172.17.0.2"}]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), map[string]any{"metrics": "name,ip"})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Node information for the cluster (metrics: name,ip):\n") {
		t.Errorf("text = %q; want the metrics annotation", text)
	}
	last := fc.lastRequest(t)
	if !strings.Contains(last.Query, "h=name%2Cip") {
		t.Errorf("query = %q; want h=name,ip (percent-escaped)", last.Query)
	}
}

func TestCatNodesToolVersionGate(t *testing.T) {
	fc := startCluster(t, "0.9.0", map[string]string{
		"/_cat/nodes": `[]`,
	})
	text, isError := call(t, toolCatNodesHandler, fc.client(t), nil)
	if !isError || !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q, isError = %v; want the version gate error", text, isError)
	}
}

func TestCatNodesToolNilClient(t *testing.T) {
	text, isError := call(t, toolCatNodesHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

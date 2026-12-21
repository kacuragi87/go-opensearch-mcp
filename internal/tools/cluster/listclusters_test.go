package cluster

import (
	"context"
	"strings"
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

func TestListClustersTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{})
	text, isError := call(t, toolListClustersHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Available clusters:\n[\"docker-cluster\"]"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

// TestListClustersToolUnreachable pins Review Focus 1: an unreachable cluster
// produces a tool error naming the connection failure, not a panic.
func TestListClustersToolUnreachable(t *testing.T) {
	c, err := clientNewClosedPort(t)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()
	text, isError := call(t, toolListClustersHandler, c, nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	// The error must name the connection failure, not just be non-empty.
	if !strings.Contains(text, "connection refused") && !strings.Contains(text, "upstream") {
		t.Errorf("text = %q; want it to name the connection failure", text)
	}
}

func TestListClustersToolNilClient(t *testing.T) {
	text, isError := call(t, toolListClustersHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

// clientNewClosedPort builds a client against a port nothing listens on, so
// every call fails at the connection layer.
func clientNewClosedPort(t *testing.T) (*client.Client, error) {
	t.Helper()
	return client.New(context.Background(), client.Config{URL: []string{"http://127.0.0.1:1"}, SSLVerify: false}, nil)
}

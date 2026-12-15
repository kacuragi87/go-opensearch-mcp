package search

import (
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

// TestGetQuerySet covers nil-client, version gate, happy path, and validation.
func TestGetQuerySet(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolGetQuerySetHandler, nil, map[string]any{"query_set_id": "qs-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/query_sets/qs-1": `{"query_set_id":"qs-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolGetQuerySetHandler, c, map[string]any{"query_set_id": "qs-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets/qs-1": `{"query_set_id":"qs-1","name":"test"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolGetQuerySetHandler, c, map[string]any{"query_set_id": "qs-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set qs-1:\n{\"query_set_id\":\"qs-1\",\"name\":\"test\"}" {
			t.Errorf("text = %q; want %q", text, "Query set qs-1:\n{\"query_set_id\":\"qs-1\",\"name\":\"test\"}")
		}
	})
}

// TestCreateQuerySet covers nil-client, version gate, happy path, and validation.
func TestCreateQuerySet(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateQuerySetHandler, nil, map[string]any{
			"name":    "test",
			"queries": `["q1","q2"]`,
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/query_sets": `{"query_set_id":"qs-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "test",
			"queries": `["q1","q2"]`,
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets": `{"query_set_id":"qs-1"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "test",
			"queries": `["q1","q2"]`,
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set created:\n{\"query_set_id\":\"qs-1\"}" {
			t.Errorf("text = %q; want %q", text, "Query set created:\n{\"query_set_id\":\"qs-1\"}")
		}
	})

	t.Run("validation error - queries not array", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "test",
			"queries": `{"not":"an array"}`,
		})
		if !isErr {
			t.Error("expected validation error for non-array queries")
		}
	})
}

// TestSampleQuerySet covers nil-client, version gate, and happy path.
func TestSampleQuerySet(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolSampleQuerySetHandler, nil, map[string]any{
			"name":           "test",
			"query_set_size": 10,
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/query_sets": `{"query_set_id":"qs-2"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolSampleQuerySetHandler, c, map[string]any{
			"name":           "test",
			"query_set_size": 10,
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets": `{"query_set_id":"qs-2"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSampleQuerySetHandler, c, map[string]any{
			"name":           "test",
			"query_set_size": 10,
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set sampled:\n{\"query_set_id\":\"qs-2\"}" {
			t.Errorf("text = %q; want %q", text, "Query set sampled:\n{\"query_set_id\":\"qs-2\"}")
		}
	})
}

// TestDeleteQuerySet covers nil-client, version gate, and happy path.
func TestDeleteQuerySet(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolDeleteQuerySetHandler, nil, map[string]any{"query_set_id": "qs-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/query_sets/qs-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": "qs-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets/qs-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": "qs-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set qs-1 deleted:\n{\"result\":\"deleted\"}" {
			t.Errorf("text = %q; want %q", text, "Query set qs-1 deleted:\n{\"result\":\"deleted\"}")
		}
	})
}

// Ensure the client import is used.
var _ = client.Version{}

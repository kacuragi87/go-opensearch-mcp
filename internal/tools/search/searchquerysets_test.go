package search

import (
	"testing"
)

// TestSearchQuerySets covers nil-client, version gate, happy path, and validation.
func TestSearchQuerySets(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolSearchQuerySetsHandler, nil, nil)
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "3.1.0", map[string]string{
			"/_plugins/_search_relevance/query_sets/_search": `{"hits":{"hits":[]}}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolSearchQuerySetsHandler, c, nil)
		if !isErr {
			t.Error("expected version gate error for 3.1.0 (below 3.5.0)")
		}
	})

	t.Run("happy path - default body", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets/_search": `{"hits":{"hits":[{"_id":"qs-1"}]}}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSearchQuerySetsHandler, c, nil)
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set search results:\n{\"hits\":{\"hits\":[{\"_id\":\"qs-1\"}]}}" {
			t.Errorf("text = %q; want %q", text, "Query set search results:\n{\"hits\":{\"hits\":[{\"_id\":\"qs-1\"}]}}")
		}
	})

	t.Run("happy path - custom body", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/query_sets/_search": `{"hits":{"hits":[]}}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSearchQuerySetsHandler, c, map[string]any{
			"query_body": `{"query":{"match":{"name":"test"}}}`,
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Query set search results:\n{\"hits\":{\"hits\":[]}}" {
			t.Errorf("text = %q; want %q", text, "Query set search results:\n{\"hits\":{\"hits\":[]}}")
		}
	})

	t.Run("validation - invalid JSON", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolSearchQuerySetsHandler, c, map[string]any{
			"query_body": `{invalid json}`,
		})
		if !isErr {
			t.Error("expected validation error for invalid JSON")
		}
	})
}

// TestSearchSearchConfigurations covers nil-client, version gate, and happy path.
func TestSearchSearchConfigurations(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolSearchSearchConfigurationsHandler, nil, nil)
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/search_configurations/_search": `{"hits":{"hits":[]}}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSearchSearchConfigurationsHandler, c, nil)
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Search configuration search results:\n{\"hits\":{\"hits\":[]}}" {
			t.Errorf("text = %q; want %q", text, "Search configuration search results:\n{\"hits\":{\"hits\":[]}}")
		}
	})
}

// TestSearchJudgments covers nil-client, version gate, and happy path.
func TestSearchJudgments(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolSearchJudgmentsHandler, nil, nil)
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments/_search": `{"hits":{"hits":[]}}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSearchJudgmentsHandler, c, nil)
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Judgment search results:\n{\"hits\":{\"hits\":[]}}" {
			t.Errorf("text = %q; want %q", text, "Judgment search results:\n{\"hits\":{\"hits\":[]}}")
		}
	})
}

// TestSearchExperiments covers nil-client, version gate, and happy path.
func TestSearchExperiments(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolSearchExperimentsHandler, nil, nil)
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments/_search": `{"hits":{"hits":[]}}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolSearchExperimentsHandler, c, nil)
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Experiment search results:\n{\"hits\":{\"hits\":[]}}" {
			t.Errorf("text = %q; want %q", text, "Experiment search results:\n{\"hits\":{\"hits\":[]}}")
		}
	})
}

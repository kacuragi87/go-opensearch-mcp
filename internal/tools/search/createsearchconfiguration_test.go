package search

import (
	"testing"
)

// TestCreateSearchConfiguration covers nil-client, version gate, happy path, and validation.
func TestCreateSearchConfiguration(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateSearchConfigurationHandler, nil, map[string]any{
			"name":  "test",
			"index": "my-index",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/search_configurations": `{"search_configuration_id":"sc-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "test",
			"index": "my-index",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/search_configurations": `{"search_configuration_id":"sc-1"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "test",
			"index": "my-index",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Search configuration created:\n{\"search_configuration_id\":\"sc-1\"}" {
			t.Errorf("text = %q; want %q", text, "Search configuration created:\n{\"search_configuration_id\":\"sc-1\"}")
		}
	})

	t.Run("validation - query not valid JSON", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "test",
			"index": "my-index",
			"query": `{invalid json}`,
		})
		if !isErr {
			t.Error("expected validation error for invalid JSON query")
		}
	})
}

// TestGetSearchConfiguration covers nil-client, version gate, and happy path.
func TestGetSearchConfiguration(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolGetSearchConfigurationHandler, nil, map[string]any{"search_configuration_id": "sc-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/search_configurations/sc-1": `{"search_configuration_id":"sc-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolGetSearchConfigurationHandler, c, map[string]any{"search_configuration_id": "sc-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/search_configurations/sc-1": `{"search_configuration_id":"sc-1","name":"test"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolGetSearchConfigurationHandler, c, map[string]any{"search_configuration_id": "sc-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Search configuration sc-1:\n{\"search_configuration_id\":\"sc-1\",\"name\":\"test\"}" {
			t.Errorf("text = %q; want %q", text, "Search configuration sc-1:\n{\"search_configuration_id\":\"sc-1\",\"name\":\"test\"}")
		}
	})
}

// TestDeleteSearchConfiguration covers nil-client, version gate, and happy path.
func TestDeleteSearchConfiguration(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolDeleteSearchConfigurationHandler, nil, map[string]any{"search_configuration_id": "sc-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/search_configurations/sc-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": "sc-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/search_configurations/sc-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": "sc-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Search configuration sc-1 deleted:\n{\"result\":\"deleted\"}" {
			t.Errorf("text = %q; want %q", text, "Search configuration sc-1 deleted:\n{\"result\":\"deleted\"}")
		}
	})
}

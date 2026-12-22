package search

import (
	"strings"
	"testing"
)

// TestGetExperiment covers nil-client, version gate, and happy path.
func TestGetExperiment(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolGetExperimentHandler, nil, map[string]any{"experiment_id": "exp-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/experiments/exp-1": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolGetExperimentHandler, c, map[string]any{"experiment_id": "exp-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments/exp-1": `{"experiment_id":"exp-1","type":"PAIRWISE_COMPARISON"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolGetExperimentHandler, c, map[string]any{"experiment_id": "exp-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Experiment exp-1:\n{\"experiment_id\":\"exp-1\",\"type\":\"PAIRWISE_COMPARISON\"}" {
			t.Errorf("text = %q; want %q", text, "Experiment exp-1:\n{\"experiment_id\":\"exp-1\",\"type\":\"PAIRWISE_COMPARISON\"}")
		}
	})
}

// TestCreateExperiment covers nil-client, version gate, happy path, and validation.
func TestCreateExperiment(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateExperimentHandler, nil, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1","c2"]`,
			"experiment_type":          "PAIRWISE_COMPARISON",
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/experiments": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1","c2"]`,
			"experiment_type":          "PAIRWISE_COMPARISON",
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path - PAIRWISE", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1","c2"]`,
			"experiment_type":          "PAIRWISE_COMPARISON",
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Experiment created:\n{\"experiment_id\":\"exp-1\"}" {
			t.Errorf("text = %q; want %q", text, "Experiment created:\n{\"experiment_id\":\"exp-1\"}")
		}
	})

	t.Run("validation - PAIRWISE requires 2 configs", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1"]`,
			"experiment_type":          "PAIRWISE_COMPARISON",
		})
		if !isErr {
			t.Error("expected validation error for PAIRWISE with 1 config")
		}
	})

	t.Run("validation - POINTWISE requires judgment lists", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
		})
		if !isErr {
			t.Error("expected validation error for POINTWISE without judgment lists")
		}
	})
}

// TestDeleteExperiment covers nil-client, version gate, and happy path.
func TestDeleteExperiment(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolDeleteExperimentHandler, nil, map[string]any{"experiment_id": "exp-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/experiments/exp-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolDeleteExperimentHandler, c, map[string]any{"experiment_id": "exp-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments/exp-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolDeleteExperimentHandler, c, map[string]any{"experiment_id": "exp-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Experiment exp-1 deleted:\n{\"result\":\"deleted\"}" {
			t.Errorf("text = %q; want %q", text, "Experiment exp-1 deleted:\n{\"result\":\"deleted\"}")
		}
	})
}

// TestCreateExperimentValidation pins the validation branches for
// POINTWISE_EVALUATION and HYBRID_OPTIMIZER: exactly 1 config ID required,
// judgment_list_ids required and non-empty, and judgmentList added to the body.
// These catch the mutations of the len(configIDs) != 1, judgmentListIDsStr == ""
// and experimentType == || && guards.
func TestCreateExperimentValidation(t *testing.T) {
	t.Run("POINTWISE with 2 configs errors", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1","c2"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
			"judgment_list_ids":        `["jl-1"]`,
		})
		if !isErr {
			t.Error("expected validation error for POINTWISE with 2 configs (requires exactly 1)")
		}
	})

	t.Run("POINTWISE happy path includes judgmentList", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
			"judgment_list_ids":        `["jl-1","jl-2"]`,
		})
		if isErr {
			t.Error("unexpected error for valid POINTWISE")
		}
		// Verify the request body includes judgmentList.
		last := fc.lastRequest(t)
		if !strings.Contains(last.Body, `"judgmentList":["jl-1","jl-2"]`) {
			t.Errorf("body = %q; want judgmentList in the body", last.Body)
		}
	})

	t.Run("HYBRID happy path includes judgmentList", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1"]`,
			"experiment_type":          "HYBRID_OPTIMIZER",
			"judgment_list_ids":        `["jl-1"]`,
		})
		if isErr {
			t.Error("unexpected error for valid HYBRID")
		}
		last := fc.lastRequest(t)
		if !strings.Contains(last.Body, `"judgmentList":["jl-1"]`) {
			t.Errorf("body = %q; want judgmentList in the body", last.Body)
		}
	})

	t.Run("PAIRWISE does not include judgmentList", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/experiments": `{"experiment_id":"exp-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             "qs-1",
			"search_configuration_ids": `["c1","c2"]`,
			"experiment_type":          "PAIRWISE_COMPARISON",
		})
		if isErr {
			t.Error("unexpected error for valid PAIRWISE")
		}
		last := fc.lastRequest(t)
		if strings.Contains(last.Body, "judgmentList") {
			t.Errorf("body = %q; want NO judgmentList for PAIRWISE", last.Body)
		}
	})
}

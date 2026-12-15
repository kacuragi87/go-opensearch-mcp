package search

import (
	"testing"
)

// TestGetJudgmentList covers nil-client, version gate, and happy path.
func TestGetJudgmentList(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolGetJudgmentListHandler, nil, map[string]any{"judgment_id": "j-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/judgments/j-1": `{"judgment_id":"j-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolGetJudgmentListHandler, c, map[string]any{"judgment_id": "j-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments/j-1": `{"judgment_id":"j-1","type":"IMPORT_JUDGMENT"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolGetJudgmentListHandler, c, map[string]any{"judgment_id": "j-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Judgment list: j-1:\n{\"judgment_id\":\"j-1\",\"type\":\"IMPORT_JUDGMENT\"}" {
			t.Errorf("text = %q; want %q", text, "Judgment list: j-1:\n{\"judgment_id\":\"j-1\",\"type\":\"IMPORT_JUDGMENT\"}")
		}
	})
}

// TestCreateJudgmentList covers nil-client, version gate, happy path, and validation.
func TestCreateJudgmentList(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateJudgmentListHandler, nil, map[string]any{
			"name":             "test",
			"judgment_ratings": `[{"query":"q","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-1"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "test",
			"judgment_ratings": `[{"query":"q","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-1"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "test",
			"judgment_ratings": `[{"query":"q","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Judgment created:\n{\"judgment_id\":\"j-1\"}" {
			t.Errorf("text = %q; want %q", text, "Judgment created:\n{\"judgment_id\":\"j-1\"}")
		}
	})

	t.Run("validation - judgment_ratings not array", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "test",
			"judgment_ratings": `{"not":"an array"}`,
		})
		if !isErr {
			t.Error("expected validation error for non-array judgment_ratings")
		}
	})
}

// TestCreateUBIJudgmentList covers nil-client, version gate, and happy path.
func TestCreateUBIJudgmentList(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateUBIJudgmentListHandler, nil, map[string]any{
			"name":        "test",
			"click_model": "coec",
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-2"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateUBIJudgmentListHandler, c, map[string]any{
			"name":        "test",
			"click_model": "coec",
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-2"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateUBIJudgmentListHandler, c, map[string]any{
			"name":        "test",
			"click_model": "coec",
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "UBI judgment created:\n{\"judgment_id\":\"j-2\"}" {
			t.Errorf("text = %q; want %q", text, "UBI judgment created:\n{\"judgment_id\":\"j-2\"}")
		}
	})
}

// TestCreateLLMJudgmentList covers nil-client, version gate, happy path, and validation.
func TestCreateLLMJudgmentList(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolCreateLLMJudgmentListHandler, nil, map[string]any{
			"name":                    "test",
			"query_set_id":            "qs-1",
			"search_configuration_id": "sc-1",
			"model_id":                "model-1",
		})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-3"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolCreateLLMJudgmentListHandler, c, map[string]any{
			"name":                    "test",
			"query_set_id":            "qs-1",
			"search_configuration_id": "sc-1",
			"model_id":                "model-1",
		})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments": `{"judgment_id":"j-3"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolCreateLLMJudgmentListHandler, c, map[string]any{
			"name":                    "test",
			"query_set_id":            "qs-1",
			"search_configuration_id": "sc-1",
			"model_id":                "model-1",
		})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "LLM judgment list created:\n{\"judgment_id\":\"j-3\"}" {
			t.Errorf("text = %q; want %q", text, "LLM judgment list created:\n{\"judgment_id\":\"j-3\"}")
		}
	})

	t.Run("validation - context_fields not array", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{})
		c := fc.client(t)
		_, isErr := call(t, toolCreateLLMJudgmentListHandler, c, map[string]any{
			"name":                    "test",
			"query_set_id":            "qs-1",
			"search_configuration_id": "sc-1",
			"model_id":                "model-1",
			"context_fields":          `{"not":"an array"}`,
		})
		if !isErr {
			t.Error("expected validation error for non-array context_fields")
		}
	})
}

// TestDeleteJudgmentList covers nil-client, version gate, and happy path.
func TestDeleteJudgmentList(t *testing.T) {
	t.Run("nil client", func(t *testing.T) {
		_, isErr := call(t, toolDeleteJudgmentListHandler, nil, map[string]any{"judgment_id": "j-1"})
		if !isErr {
			t.Error("expected error for nil client")
		}
	})

	t.Run("version gate", func(t *testing.T) {
		fc := startCluster(t, "2.19.0", map[string]string{
			"/_plugins/_search_relevance/judgments/j-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		_, isErr := call(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": "j-1"})
		if !isErr {
			t.Error("expected version gate error for 2.19.0")
		}
	})

	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.10.1", map[string]string{
			"/_plugins/_search_relevance/judgments/j-1": `{"result":"deleted"}`,
		})
		c := fc.client(t)
		text, isErr := call(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": "j-1"})
		if isErr {
			t.Errorf("unexpected error: %s", text)
		}
		if text != "Judgment list j-1 deleted:\n{\"result\":\"deleted\"}" {
			t.Errorf("text = %q; want %q", text, "Judgment list j-1 deleted:\n{\"result\":\"deleted\"}")
		}
	})
}

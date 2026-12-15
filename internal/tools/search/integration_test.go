package search

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// integrationClient builds a client against the cluster named by
// IT_OPENSEARCH_URL, or skips the test when the env is unset. SSL verification
// is off because the dev cluster uses a self-signed certificate.
func integrationClient(t *testing.T) *client.Client {
	t.Helper()
	url := os.Getenv("IT_OPENSEARCH_URL")
	if url == "" {
		t.Skip("IT_OPENSEARCH_URL not set; skipping integration test")
	}
	c, err := client.New(client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   10 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// callTool invokes a handler and returns its text, failing on a Go error.
func callTool(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) string {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	tcr.Params.Arguments = args
	res, err := handler(context.Background(), c, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		text, _ := textOf(t, res)
		t.Fatalf("tool error: %s", text)
	}
	text, _ := textOf(t, res)
	return text
}

// TestSearchIntegration exercises the whole search group against a real
// cluster. Gated on IT_OPENSEARCH_URL; skips when unset so `go test ./...`
// stays green without Docker (working agreement). The cluster must run
// OpenSearch 3.10.1 (the minimum version that satisfies every tool in this
// group).
func TestSearchIntegration(t *testing.T) {
	c := integrationClient(t)

	// Query set tools.
	t.Run(ToolNameCreateQuerySet, func(t *testing.T) {
		text := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-qs",
			"queries": `["query1","query2"]`,
		})
		if !strings.HasPrefix(text, "Query set created:\n") {
			t.Errorf("text = %q; want the Query set created prefix", text)
		}
		// Extract the query set ID for cleanup.
		var resp map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(text, "Query set created:\n")), &resp); err != nil {
			t.Fatalf("cannot parse response: %v", err)
		}
		qsID, ok := resp["query_set_id"].(string)
		if !ok || qsID == "" {
			t.Fatal("response missing query_set_id")
		}
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
		})
	})

	t.Run(ToolNameGetQuerySet, func(t *testing.T) {
		// Create a query set first.
		text := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-get-qs",
			"queries": `["q1"]`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Query set created:\n")), &resp)
		qsID := resp["query_set_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
		})

		text = callTool(t, toolGetQuerySetHandler, c, map[string]any{"query_set_id": qsID})
		if !strings.HasPrefix(text, "Query set "+qsID+":\n") {
			t.Errorf("text = %q; want the Query set prefix", text)
		}
	})

	t.Run(ToolNameSampleQuerySet, func(t *testing.T) {
		text := callTool(t, toolSampleQuerySetHandler, c, map[string]any{
			"name":           "integration-test-sample-qs",
			"query_set_size": 5,
			"sampling":       "topn",
		})
		if !strings.HasPrefix(text, "Query set sampled:\n") {
			t.Errorf("text = %q; want the Query set sampled prefix", text)
		}
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Query set sampled:\n")), &resp)
		qsID := resp["query_set_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
		})
	})

	t.Run(ToolNameDeleteQuerySet, func(t *testing.T) {
		// Create a query set first.
		text := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-del-qs",
			"queries": `["q1"]`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Query set created:\n")), &resp)
		qsID := resp["query_set_id"].(string)

		text = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
		if !strings.HasPrefix(text, "Query set "+qsID+" deleted:\n") {
			t.Errorf("text = %q; want the Query set deleted prefix", text)
		}
	})

	// Search configuration tools.
	t.Run(ToolNameCreateSearchConfiguration, func(t *testing.T) {
		text := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		if !strings.HasPrefix(text, "Search configuration created:\n") {
			t.Errorf("text = %q; want the Search configuration created prefix", text)
		}
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Search configuration created:\n")), &resp)
		scID := resp["search_configuration_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
		})
	})

	t.Run(ToolNameGetSearchConfiguration, func(t *testing.T) {
		text := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-get-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Search configuration created:\n")), &resp)
		scID := resp["search_configuration_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
		})

		text = callTool(t, toolGetSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
		if !strings.HasPrefix(text, "Search configuration "+scID+":\n") {
			t.Errorf("text = %q; want the Search configuration prefix", text)
		}
	})

	t.Run(ToolNameDeleteSearchConfiguration, func(t *testing.T) {
		text := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-del-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Search configuration created:\n")), &resp)
		scID := resp["search_configuration_id"].(string)

		text = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
		if !strings.HasPrefix(text, "Search configuration "+scID+" deleted:\n") {
			t.Errorf("text = %q; want the Search configuration deleted prefix", text)
		}
	})

	// Judgment list tools.
	t.Run(ToolNameCreateJudgmentList, func(t *testing.T) {
		text := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		if !strings.HasPrefix(text, "Judgment created:\n") {
			t.Errorf("text = %q; want the Judgment created prefix", text)
		}
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Judgment created:\n")), &resp)
		jID := resp["judgment_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jID})
		})
	})

	t.Run(ToolNameGetJudgmentList, func(t *testing.T) {
		text := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-get-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Judgment created:\n")), &resp)
		jID := resp["judgment_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jID})
		})

		text = callTool(t, toolGetJudgmentListHandler, c, map[string]any{"judgment_id": jID})
		if !strings.HasPrefix(text, "Judgment list: "+jID+":\n") {
			t.Errorf("text = %q; want the Judgment list prefix", text)
		}
	})

	t.Run(ToolNameCreateUBIJudgmentList, func(t *testing.T) {
		text := callTool(t, toolCreateUBIJudgmentListHandler, c, map[string]any{
			"name":        "integration-test-ubi-jl",
			"click_model": "coec",
		})
		if !strings.HasPrefix(text, "UBI judgment created:\n") {
			t.Errorf("text = %q; want the UBI judgment created prefix", text)
		}
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "UBI judgment created:\n")), &resp)
		jID := resp["judgment_id"].(string)
		t.Cleanup(func() {
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jID})
		})
	})

	t.Run(ToolNameDeleteJudgmentList, func(t *testing.T) {
		text := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-del-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		var resp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(text, "Judgment created:\n")), &resp)
		jID := resp["judgment_id"].(string)

		text = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jID})
		if !strings.HasPrefix(text, "Judgment list "+jID+" deleted:\n") {
			t.Errorf("text = %q; want the Judgment list deleted prefix", text)
		}
	})

	// Experiment tools.
	t.Run(ToolNameCreateExperiment, func(t *testing.T) {
		// Create a query set, search configuration, and judgment list first.
		qsText := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-exp-qs",
			"queries": `["q1"]`,
		})
		var qsResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(qsText, "Query set created:\n")), &qsResp)
		qsID := qsResp["query_set_id"].(string)

		scText := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-exp-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		var scResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(scText, "Search configuration created:\n")), &scResp)
		scID := scResp["search_configuration_id"].(string)

		jlText := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-exp-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		var jlResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(jlText, "Judgment created:\n")), &jlResp)
		jlID := jlResp["judgment_id"].(string)

		t.Cleanup(func() {
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
			_ = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jlID})
		})

		text := callTool(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             qsID,
			"search_configuration_ids": `["` + scID + `"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
			"judgment_list_ids":        `["` + jlID + `"]`,
		})
		if !strings.HasPrefix(text, "Experiment created:\n") {
			t.Errorf("text = %q; want the Experiment created prefix", text)
		}
	})

	t.Run(ToolNameGetExperiment, func(t *testing.T) {
		// Create an experiment first, then get it.
		qsText := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-get-exp-qs",
			"queries": `["q1"]`,
		})
		var qsResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(qsText, "Query set created:\n")), &qsResp)
		qsID := qsResp["query_set_id"].(string)

		scText := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-get-exp-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		var scResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(scText, "Search configuration created:\n")), &scResp)
		scID := scResp["search_configuration_id"].(string)

		jlText := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-get-exp-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		var jlResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(jlText, "Judgment created:\n")), &jlResp)
		jlID := jlResp["judgment_id"].(string)

		expText := callTool(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             qsID,
			"search_configuration_ids": `["` + scID + `"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
			"judgment_list_ids":        `["` + jlID + `"]`,
		})
		var expResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(expText, "Experiment created:\n")), &expResp)
		expID := expResp["experiment_id"].(string)

		t.Cleanup(func() {
			_ = callTool(t, toolDeleteExperimentHandler, c, map[string]any{"experiment_id": expID})
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
			_ = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jlID})
		})

		text := callTool(t, toolGetExperimentHandler, c, map[string]any{"experiment_id": expID})
		if !strings.HasPrefix(text, "Experiment "+expID+":\n") {
			t.Errorf("text = %q; want the Experiment prefix", text)
		}
	})

	t.Run(ToolNameDeleteExperiment, func(t *testing.T) {
		// Create an experiment first, then delete it.
		qsText := callTool(t, toolCreateQuerySetHandler, c, map[string]any{
			"name":    "integration-test-del-exp-qs",
			"queries": `["q1"]`,
		})
		var qsResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(qsText, "Query set created:\n")), &qsResp)
		qsID := qsResp["query_set_id"].(string)

		scText := callTool(t, toolCreateSearchConfigurationHandler, c, map[string]any{
			"name":  "integration-test-del-exp-sc",
			"index": "dev",
			"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
		})
		var scResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(scText, "Search configuration created:\n")), &scResp)
		scID := scResp["search_configuration_id"].(string)

		jlText := callTool(t, toolCreateJudgmentListHandler, c, map[string]any{
			"name":             "integration-test-del-exp-jl",
			"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
		})
		var jlResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(jlText, "Judgment created:\n")), &jlResp)
		jlID := jlResp["judgment_id"].(string)

		expText := callTool(t, toolCreateExperimentHandler, c, map[string]any{
			"query_set_id":             qsID,
			"search_configuration_ids": `["` + scID + `"]`,
			"experiment_type":          "POINTWISE_EVALUATION",
			"judgment_list_ids":        `["` + jlID + `"]`,
		})
		var expResp map[string]any
		_ = json.Unmarshal([]byte(strings.TrimPrefix(expText, "Experiment created:\n")), &expResp)
		expID := expResp["experiment_id"].(string)

		t.Cleanup(func() {
			_ = callTool(t, toolDeleteQuerySetHandler, c, map[string]any{"query_set_id": qsID})
			_ = callTool(t, toolDeleteSearchConfigurationHandler, c, map[string]any{"search_configuration_id": scID})
			_ = callTool(t, toolDeleteJudgmentListHandler, c, map[string]any{"judgment_id": jlID})
		})

		text := callTool(t, toolDeleteExperimentHandler, c, map[string]any{"experiment_id": expID})
		if !strings.HasPrefix(text, "Experiment "+expID+" deleted:\n") {
			t.Errorf("text = %q; want the Experiment deleted prefix", text)
		}
	})

	// Search tools.
	t.Run(ToolNameSearchQuerySets, func(t *testing.T) {
		text := callTool(t, toolSearchQuerySetsHandler, c, nil)
		if !strings.HasPrefix(text, "Query set search results:\n") {
			t.Errorf("text = %q; want the Query set search results prefix", text)
		}
	})

	t.Run(ToolNameSearchSearchConfigurations, func(t *testing.T) {
		text := callTool(t, toolSearchSearchConfigurationsHandler, c, nil)
		if !strings.HasPrefix(text, "Search configuration search results:\n") {
			t.Errorf("text = %q; want the Search configuration search results prefix", text)
		}
	})

	t.Run(ToolNameSearchJudgments, func(t *testing.T) {
		text := callTool(t, toolSearchJudgmentsHandler, c, nil)
		if !strings.HasPrefix(text, "Judgment search results:\n") {
			t.Errorf("text = %q; want the Judgment search results prefix", text)
		}
	})

	t.Run(ToolNameSearchExperiments, func(t *testing.T) {
		text := callTool(t, toolSearchExperimentsHandler, c, nil)
		if !strings.HasPrefix(text, "Experiment search results:\n") {
			t.Errorf("text = %q; want the Experiment search results prefix", text)
		}
	})
}

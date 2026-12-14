package indices

import (
	"net/http"
	"testing"
)

func TestGetIndexStats(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callIndexStats(t, fc.client(t), map[string]any{"index": "my-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: f'Statistics for index: {args.index}:\n{format_json(result)}'
	// fakeCluster's default branch echoes the requested PATH as the JSON key;
	// GetIndexStatsTool hits GET /{index}/_stats, so the key is "my-index/_stats".
	want := "Statistics for index: my-index:\n" + `{"my-index/_stats":{"settings":{}}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetIndexStatsWithMetric(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callIndexStats(t, fc.client(t), map[string]any{"index": "my-index", "metric": "search"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: message += f' (metrics: {args.metric})'
	// fakeCluster echoes the requested PATH; with metric the SDK builds
	// /my-index/_stats/search.
	want := "Statistics for index: my-index (metrics: search):\n" + `{"my-index/_stats/search":{"settings":{}}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetIndexStatsNilClientIsToolError(t *testing.T) {
	text, isErr := callIndexStats(t, nil, map[string]any{"index": "my-index"})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}

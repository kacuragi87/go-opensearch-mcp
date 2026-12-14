package indices

import (
	"net/http"
	"testing"
)

func TestGetIndexInfo(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callIndexInfo(t, fc.client(t), map[string]any{"index": "alpha"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: f'Detailed information for index: {args.index}:\n{format_json(result)}'
	// fakeCluster's default branch echoes the requested PATH as the JSON key;
	// GetIndexInfoTool hits GET /{index}, so the key is "alpha".
	want := "Detailed information for index: alpha:\n" + `{"alpha":{"settings":{}}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetIndexInfoNilClientIsToolError(t *testing.T) {
	text, isErr := callIndexInfo(t, nil, map[string]any{"index": "alpha"})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}

package indices

import (
	"net/http"
	"testing"
)

func TestIndexMapping(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callMapping(t, fc.client(t), map[string]any{"index": "my-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: f'Mapping for {args.index}:\n{format_json(mapping)}'
	// fakeCluster's default branch echoes the requested PATH as the JSON key,
	// so the body key is "my-index/_mapping", not "my-index".
	want := "Mapping for my-index:\n" + `{"my-index/_mapping":{"settings":{}}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	// The version probe must NOT be required for this tool (no min_version in
	// the Python registry entry).
	for _, r := range fc.requests() {
		if r.Path == "/" {
			t.Errorf("unexpected version probe request: %+v", r)
		}
	}
}

func TestIndexMappingNilClientIsToolError(t *testing.T) {
	text, isErr := callMapping(t, nil, map[string]any{"index": "my-index"})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}

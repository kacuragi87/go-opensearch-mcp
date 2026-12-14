package indices

import (
	"net/http"
	"testing"
)

func TestGetShards(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/shards/my-index",
		`[{"index":"i","shard":"0","prirep":"p","state":"STARTED","docs":"2","store":"1kb","ip":"1.2.3.4","node":"n"}]`)
	text, isErr := callShards(t, fc.client(t), map[string]any{"index": "my-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: header line + one row per shard, pipe-separated, no message prefix.
	want := "index | shard | prirep | state | docs | store | ip | node\n" +
		"i | 0 | p | STARTED | 2 | 1kb | 1.2.3.4 | n\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetShardsEmpty(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/shards/empty-index", `[]`)
	text, isErr := callShards(t, fc.client(t), map[string]any{"index": "empty-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Empty cat response → header-only table (Python iterates an empty list).
	want := "index | shard | prirep | state | docs | store | ip | node\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetShardsNilClientIsToolError(t *testing.T) {
	text, isErr := callShards(t, nil, map[string]any{"index": "my-index"})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}
func TestGetShardsMissingIndexIsToolError(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callShards(t, fc.client(t), map[string]any{})
	if !isErr {
		t.Fatalf("expected tool error for missing index, got: %s", text)
	}
}

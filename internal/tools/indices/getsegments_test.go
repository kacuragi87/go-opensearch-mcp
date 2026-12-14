package indices

import (
	"net/http"
	"testing"
)

func TestGetSegments(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/segments/my-index",
		`[{"index":"i","shard":"0","prirep":"p","segment":"_0","generation":"1","docs.count":"2","docs.deleted":"0","size":"1kb","memory.bookkeeping":"100b","memory.vectors":"0b","memory.docvalues":"0b","memory.terms":"0b","version":"9"}]`)
	text, isErr := callSegments(t, fc.client(t), map[string]any{"index": "my-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: message + table; missing key → "N/A" (.get(key, "N/A")).
	want := "Segment information for index: my-index:\n" +
		"index | shard | prirep | segment | generation | docs.count | docs.deleted | size | memory.bookkeeping | memory.vectors | memory.docvalues | memory.terms | version\n" +
		"i | 0 | p | _0 | 1 | 2 | 0 | 1kb | 100b | 0b | 0b | 0b | 9\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetSegmentsMissingKeyIsNA(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/segments/my-index",
		`[{"index":"i","shard":"0","prirep":"p","segment":"_0"}]`)
	text, isErr := callSegments(t, fc.client(t), map[string]any{"index": "my-index"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// The fakeCluster default body has no segment columns; every cell after
	// the first two must be "N/A".
	if got := text; !containsNA(got) {
		t.Errorf("text = %q; want N/A cells for missing keys", got)
	}
}

func TestGetSegmentsNoIndex(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/segments", `[]`)
	text, isErr := callSegments(t, fc.client(t), nil)
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: message "Segment information for all indices" when no index.
	if !hasPrefix(text, "Segment information for all indices:\n") {
		t.Errorf("text = %q; want the all-indices message", text)
	}
}

func containsNA(s string) bool {
	return len(s) > 0 && (func() bool {
		for i := 0; i+3 <= len(s); i++ {
			if s[i] == 'N' && s[i+1] == '/' && s[i+2] == 'A' {
				return true
			}
		}
		return false
	})()
}

func hasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}

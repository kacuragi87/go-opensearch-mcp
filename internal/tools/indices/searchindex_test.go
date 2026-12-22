package indices

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSearchIndexStringDSL(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	text, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match":{"title":"x"}}`,
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: f'Search results from {args.index} (JSON format):\n{format_json(result)}'
	want := "Search results from my-index (JSON format):\n" + `{"took":1,"hits":{"hits":[]}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	// The request body must carry the default size.
	if !fc.lastSearchBodyContains(`"size":10`) {
		t.Errorf("search body = %q; want default size 10", fc.lastSearchBody)
	}
}

func TestSearchIndexObjectDSL(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	text, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": map[string]any{"match": map[string]any{"title": "x"}},
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if !strings.Contains(text, "Search results from my-index (JSON format):") {
		t.Errorf("text = %q; want the JSON-format message", text)
	}
	if !fc.lastSearchBodyContains(`"size":10`) {
		t.Errorf("search body = %q; want default size 10", fc.lastSearchBody)
	}
}

func TestSearchIndexSizeClamped(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	_, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match_all":{}}`,
		"size":      500,
	})
	if isErr {
		t.Fatal("unexpected tool error")
	}
	// Default limit is 100 (Task 6 wires the override).
	if !fc.lastSearchBodyContains(`"size":100`) {
		t.Errorf("search body = %q; want size clamped to 100", fc.lastSearchBody)
	}
}

func TestSearchIndexInvalidJSONString(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	text, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{bad json`,
	})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
	if !strings.Contains(text, "query is not valid JSON") {
		t.Errorf("text = %q; want the validation error message", text)
	}
}

func TestSearchIndexCSVFormat(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[{"_index":"i","_id":"1","_score":1.0,"_source":{"title":"x"}}]}}`)
	text, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match_all":{}}`,
		"format":    "csv",
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: f'Search results from {args.index} (CSV format):\n{csv_result}'
	if !strings.Contains(text, "Search results from my-index (CSV format):") {
		t.Errorf("text = %q; want the CSV-format message", text)
	}
	if !strings.Contains(text, "_source") && !strings.Contains(text, "title") {
		t.Errorf("text = %q; want CSV columns", text)
	}
}

func TestSearchIndexCSVFormatUppercase(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	text, isErr := callSearch(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match_all":{}}`,
		"format":    "CSV",
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: args.format.lower() == 'csv' — case-insensitive.
	if !strings.Contains(text, "(CSV format):") {
		t.Errorf("text = %q; want CSV format for uppercase input", text)
	}
}

func TestSearchIndexNilClientIsToolError(t *testing.T) {
	text, isErr := callSearch(t, nil, map[string]any{"index": "i", "query_dsl": `{}`})
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}
func TestSearchIndexObjectDSLBigIntegerPrecision(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	// The object form carries an epoch-millis integer above 2^53. Via the
	// raw envelope it must reach SearchRaw byte-identical; via the decoded
	// map it would lose precision (float64) and silently alter the query.
	_, isErr := callSearchRaw(t, fc.client(t), map[string]any{
		"index": "my-index",
		"query_dsl": map[string]any{
			"range": map[string]any{
				"ts": map[string]any{"gte": json.Number("1735689600123456789")},
			},
		},
	})
	if isErr {
		t.Fatal("unexpected tool error")
	}
	if !fc.lastSearchBodyContains("1735689600123456789") {
		t.Errorf("search body = %q; want the big integer byte-identical", fc.lastSearchBody)
	}
}

// TestSearchIndexStringDSLRawEnvelope pins that a query_dsl delivered as a JSON
// string (the raw-envelope form) is validated and passed through byte-exactly.
// This catches the mutation of the len(q) > 0 && q[0] == '"' guard in
// queryDSLBytes — if inverted, the string form would not be recognized.
func TestSearchIndexStringDSLRawEnvelope(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/my-index/_search", `{"took":1,"hits":{"hits":[]}}`)
	// Use callSearchRaw to force the raw-envelope path (not the decoded map).
	_, isErr := callSearchRaw(t, fc.client(t), map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match":{"title":"x"}}`, // string form, not object
	})
	if isErr {
		t.Fatal("unexpected tool error for string-form query_dsl")
	}
	if !fc.lastSearchBodyContains(`"match"`) {
		t.Errorf("search body = %q; want the match query", fc.lastSearchBody)
	}
}

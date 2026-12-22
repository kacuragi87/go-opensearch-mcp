package core

import (
	"strings"
	"testing"
)

func TestGenericOpenSearchAPITool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/indices": `[{"index":"dev"}]`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "/_cat/indices",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "OpenSearch API Response (GET /_cat/indices):\n[{\"index\":\"dev\"}]"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Path != "/_cat/indices" || last.Method != "GET" {
		t.Errorf("request = %s %s; want GET /_cat/indices", last.Method, last.Path)
	}
}

func TestGenericOpenSearchAPIQueryParams(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"method":       "GET",
		"query_params": map[string]any{"size": 5},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	// The full message must carry the "OpenSearch API Response (METHOD path)"
	// prefix AND the query-params suffix. A mutation of message += to message =
	// would drop the prefix; this full-equality check catches it.
	want := "OpenSearch API Response (GET /dev/_search) with query params: {size:5}:\n{\"hits\":{\"hits\":[]}}"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Query != "size=5" {
		t.Errorf("query = %q; want size=5", last.Query)
	}
}

// TestGenericOpenSearchAPIQueryParamsStringAndBool pins that non-number
// query_params values reach the wire: Python urlencode accepts strings and
// bools, and so must this tool. The raw-envelope path (production wire) must
// not reject them.
func TestGenericOpenSearchAPIQueryParamsStringAndBool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"method":       "GET",
		"query_params": map[string]any{"format": "json", "v": true},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if last := fc.lastRequest(t); last.Query != "format=json&v=true" {
		t.Errorf("query = %q; want format=json&v=true", last.Query)
	}
	if !strings.Contains(text, " with query params: {format:json v:true}") {
		t.Errorf("text = %q; want the query-params suffix", text)
	}
}

// TestGenericOpenSearchAPIQueryParamsInvalidValue pins that null, object, and
// array query_params values are rejected with the brief's error. json.Unmarshal
// into json.Number accepts null without error (n == "", err == nil), so the
// null case must be caught before the number branch — otherwise it silently
// becomes an empty-string param (?k= on the wire).
func TestGenericOpenSearchAPIQueryParamsInvalidValue(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	for name, val := range map[string]any{
		"null":   nil,
		"object": map[string]any{},
		"array":  []any{},
	} {
		t.Run(name, func(t *testing.T) {
			text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
				"path":         "/dev/_search",
				"method":       "GET",
				"query_params": map[string]any{"bad": val},
			})
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, "must be a string, number, or boolean") {
				t.Errorf("text = %q; want the invalid-value message", text)
			}
		})
	}
}

// TestGenericOpenSearchAPIQueryParamsLargeNumber pins that query_params
// numbers survive the decode without precision loss or exponent encoding:
// the production path decodes JSON, where every number is float64 — 1000000
// must stay 1000000, not 1e+06, and a value above 2^53 must not round.
func TestGenericOpenSearchAPIQueryParamsLargeNumber(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"method":       "GET",
		"query_params": map[string]any{"size": 1000000, "epoch": 1735689600123456789},
	})
	if isError {
		t.Fatal("tool error")
	}
	last := fc.lastRequest(t)
	if last.Query != "epoch=1735689600123456789&size=1000000" {
		t.Errorf("query = %q; want the exact integers, no exponent or rounding", last.Query)
	}
}

func TestGenericOpenSearchAPILowercaseMethod(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/indices": `[{"index":"dev"}]`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/_cat/indices",
		"method": "get",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.Contains(text, "OpenSearch API Response (GET /_cat/indices)") {
		t.Errorf("text = %q; want the upper-cased method in the message", text)
	}
	if last := fc.lastRequest(t); last.Method != "GET" {
		t.Errorf("method = %q; want GET (upper-cased)", last.Method)
	}
}

func TestGenericOpenSearchAPIPOSTBody(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_doc": `{"_index":"dev"}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
		"body":   map[string]any{"title": "x"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" {
		t.Errorf("method = %q; want POST", last.Method)
	}
	if last.Body != `{"title":"x"}` {
		t.Errorf("body = %q; want {\"title\":\"x\"}", last.Body)
	}
}

func TestGenericOpenSearchAPIInvalidMethod(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/x": `{}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/x",
		"method": "FETCH",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "Invalid HTTP method") {
		t.Errorf("text = %q; want the invalid-method message", text)
	}
}

func TestGenericOpenSearchAPIInvalidPath(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/x": `{}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "x",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, `API path must start with "/"`) {
		t.Errorf("text = %q; want the path-prefix message", text)
	}
}

func TestGenericOpenSearchAPINilClient(t *testing.T) {
	text, isError := call(t, toolGenericOpenSearchAPIHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

func TestGenericOpenSearchAPIBodyAsString(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/dev/_doc": `{"_index":"dev"}`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
		"body":   "raw text",
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Body != "raw text" {
		t.Errorf("body = %q; want raw text verbatim", last.Body)
	}
}

func TestGenericOpenSearchAPIBodyNull(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "/_cat/indices",
		"body": nil,
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Body != "" {
		t.Errorf("body = %q; want empty", last.Body)
	}
}

func TestGenericOpenSearchAPIHeadersInvalid(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": "not-an-object",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "headers must be an object") {
		t.Errorf("text = %q; want the headers-object message", text)
	}
}

func TestGenericOpenSearchAPIHeadersNonString(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": map[string]any{"X": 1},
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "must be a string") {
		t.Errorf("text = %q; want the header-string message", text)
	}
}

func TestGenericOpenSearchAPIHeadersSent(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": map[string]any{"X-Test": "1"},
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Headers.Get("X-Test") != "1" {
		t.Errorf("X-Test header = %q; want 1", last.Headers.Get("X-Test"))
	}
}

func TestGenericOpenSearchAPIQueryParamsNotObject(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/dev/_search": `{}`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"query_params": "not-an-object",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
}

// TestGenericOpenSearchAPIEmptyQueryParams pins that an empty query_params
// object ({} or null) is treated as no query params, not as a param with an
// empty value. This catches mutations of the len(q) == 0 / string(q) == "null"
// guard in queryParams.
func TestGenericOpenSearchAPIEmptyQueryParams(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})

	// Empty object: no query params in the message, no query string on the wire.
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/_cat/indices",
		"query_params": map[string]any{},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if strings.Contains(text, "with query params") {
		t.Errorf("text = %q; want no query-params suffix for an empty object", text)
	}
	if last := fc.lastRequest(t); last.Query != "" {
		t.Errorf("query = %q; want empty for an empty object", last.Query)
	}

	// Null query_params: same — no query params.
	text2, isError2 := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/_cat/indices",
		"query_params": nil,
	})
	if isError2 {
		t.Fatalf("tool error: %s", text2)
	}
	if strings.Contains(text2, "with query params") {
		t.Errorf("text = %q; want no query-params suffix for null", text2)
	}
}

// TestGenericOpenSearchAPIEmptyBody pins that an empty body (empty object or
// null) is treated as no body, not as a body with empty content. This catches
// mutations of the len(b) == 0 / string(b) == "null" guard in bodyBytes.
func TestGenericOpenSearchAPIEmptyBody(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})

	// Null body: no body sent.
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/_cat/indices",
		"method": "POST",
		"body":   nil,
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Body != "" {
		t.Errorf("body = %q; want empty for null body", last.Body)
	}
}

// TestGenericOpenSearchAPIHeadersNil pins that a nil headers value is treated
// as no headers, not as an error or a crash. This catches mutations of the
// !ok || v == nil guard in headersMap.
func TestGenericOpenSearchAPIHeadersNil(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": nil,
	})
	if isError {
		t.Fatalf("tool error for nil headers")
	}
}

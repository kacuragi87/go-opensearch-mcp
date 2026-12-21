package opensearch_client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
)

// decodeLine parses one JSON log record, the same helper logging_test.go uses.
func decodeLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &m); err != nil {
		t.Fatalf("output is not JSON: %v (%q)", err, buf.String())
	}
	return m
}

// TestSlogLoggerEmitsRequestDone pins that the adapter wired into the SDK
// client emits an opensearch_request record on a successful call: the SDK calls
// LogRoundTrip with the full request and response, so method, endpoint and
// status_code arrive. response_size is omitted by default (LogResponseBody off);
// a second case turns it on and pins the size.
func TestSlogLoggerEmitsRequestDone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, catBody)
	}))
	defer srv.Close()

	// Default: LogResponseBody off, so response_size is omitted.
	var buf bytes.Buffer
	cfg := Config{URL: []string{srv.URL}, SSLVerify: false, Timeout: 5 * time.Second}
	c, err := New(context.Background(), cfg, logging.New(&buf, "info", "json"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}

	m := decodeLine(t, &buf)
	if m["event_type"] != "opensearch_request" {
		t.Errorf("event_type = %v; want opensearch_request", m["event_type"])
	}
	if m["http_method"] != "GET" {
		t.Errorf("http_method = %v; want GET", m["http_method"])
	}
	if m["endpoint"] != "/_cat/indices" {
		t.Errorf("endpoint = %v; want /_cat/indices", m["endpoint"])
	}
	if m["status_code"] != float64(200) {
		t.Errorf("status_code = %v; want 200", m["status_code"])
	}
	if _, ok := m["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms missing: %v", m)
	}
	if _, present := m["response_size"]; present {
		t.Errorf("response_size must be absent when LogResponseBody is off: %v", m)
	}
	if _, present := m["error"]; present {
		t.Errorf("error must be absent on success: %v", m)
	}
}

// TestSlogLoggerResponseSize pins that turning LogResponseBody on measures the
// response size: the SDK duplicates the body, the adapter reads the copy, and
// response_size equals the body length.
func TestSlogLoggerResponseSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, catBody)
	}))
	defer srv.Close()

	var buf bytes.Buffer
	cfg := Config{URL: []string{srv.URL}, SSLVerify: false, Timeout: 5 * time.Second, LogResponseBody: true}
	c, err := New(context.Background(), cfg, logging.New(&buf, "info", "json"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	if _, err := c.ListIndices(context.Background(), ""); err != nil {
		t.Fatalf("ListIndices: %v", err)
	}

	m := decodeLine(t, &buf)
	if got, ok := m["response_size"].(float64); !ok || int(got) != len(catBody) {
		t.Errorf("response_size = %v; want %d (len of catBody)", m["response_size"], len(catBody))
	}
}

// TestSlogLoggerEmitsError pins that a failed request emits an opensearch_request
// record at error level with the error field present.
func TestSlogLoggerEmitsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":"index_not_found"}`)
	}))
	defer srv.Close()

	var buf bytes.Buffer
	cfg := Config{URL: []string{srv.URL}, SSLVerify: false, Timeout: 5 * time.Second}
	c, err := New(context.Background(), cfg, logging.New(&buf, "info", "json"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	// ListIndices on a 404 returns an error; the adapter still fires.
	_, _ = c.ListIndices(context.Background(), "missing")

	// The SDK may emit more than one record (retry, etc.); find the error one.
	var found bool
	for _, line := range strings.Split(buf.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		if m["event_type"] == "opensearch_request" && m["level"] == "ERROR" {
			found = true
			if _, present := m["error"]; !present {
				t.Errorf("error field missing on failure: %v", m)
			}
			break
		}
	}
	if !found {
		t.Errorf("no opensearch_request error record found in:\n%s", buf.String())
	}
}

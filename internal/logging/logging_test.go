package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// TestNewNilWriterUsesStderr pins the nil meaning every later task relies on:
// tasks 6, 9, 16 and 17 construct their loggers as New(nil, "error", "text") in
// tests, where there is no command to ask for a writer. os.Stderr is swapped for
// a pipe rather than inspected, since that is the only way to observe which
// stream the handler chose.
//
// This mutates a process global, so it must never be combined with t.Parallel.
func TestNewNilWriterUsesStderr(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	old := os.Stderr
	os.Stderr = w
	// Restore immediately after the write, before any assertion can fail: a
	// t.Fatalf below would otherwise print to the closed pipe.
	t.Cleanup(func() { os.Stderr = old })

	log := New(nil, "info", "text")
	log.Info("hello")

	if err := w.Close(); err != nil {
		t.Fatalf("close pipe: %v", err)
	}
	os.Stderr = old

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	if !strings.Contains(string(out), "hello") {
		t.Errorf("stderr = %q; want the record written there", out)
	}
}

func decodeLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &m); err != nil {
		t.Fatalf("output is not JSON: %v (%q)", err, buf.String())
	}
	return m
}

func TestNewJSONFormat(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "debug", "json")
	log.Info("hello", "k", "v")

	m := decodeLine(t, &buf)
	if m["msg"] != "hello" || m["k"] != "v" {
		t.Errorf("unexpected record: %v", m)
	}
	if m["level"] != "INFO" {
		t.Errorf("level = %v; want INFO", m["level"])
	}
}

func TestToolCalledRecordsDurationInMilliseconds(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info", "json")

	ToolCalled(log, "ListIndexTool", 1500*time.Microsecond, nil)

	m := decodeLine(t, &buf)
	if m["event_type"] != "tool_call" {
		t.Errorf("event_type = %v", m["event_type"])
	}
	if m["tool"] != "ListIndexTool" {
		t.Errorf("tool = %v", m["tool"])
	}
	if got, ok := m["duration_ms"].(float64); !ok || got != 1.5 {
		t.Errorf("duration_ms = %v; want 1.5", m["duration_ms"])
	}
	if _, present := m["error"]; present {
		t.Errorf("error must be absent when err is nil: %v", m)
	}
}

func TestToolCalledRecordsErrorText(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info", "json")

	ToolCalled(log, "SearchIndexTool", time.Millisecond, errors.New("boom"))

	m := decodeLine(t, &buf)
	if m["error"] != "boom" {
		t.Errorf("error = %v; want boom", m["error"])
	}
}

func TestUnknownLevelFallsBackToInfo(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "verbose", "json")
	log.Debug("dropped")
	log.Info("kept")

	if bytes.Contains(buf.Bytes(), []byte("dropped")) {
		t.Error("debug message was emitted at an unknown level")
	}
	if !bytes.Contains(buf.Bytes(), []byte("kept")) {
		t.Error("info message was dropped")
	}
}

func TestTextFormatIsNotJSON(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info", "text")
	log.Info("hello")

	if json.Valid(bytes.TrimSpace(buf.Bytes())) {
		t.Error("text format produced JSON")
	}
}

// TestParseLevelAcceptsEveryConfigValue pins the whole mapping, not just the
// fallback. Tasks 6/9/16/17 build their loggers with "error" expecting silence,
// so a wrong case there would spam stderr in every test run without failing
// anything. Asserted through the handler rather than parseLevel itself, so the
// comparison against slog's own ordering is what is tested.
func TestParseLevelAcceptsEveryConfigValue(t *testing.T) {
	// The threshold each spelling must produce, observed as "is WARN emitted".
	for _, tc := range []struct {
		level     string
		emitWarn  bool
		emitInfo  bool
		emitDebug bool
	}{
		{"debug", true, true, true},
		{"info", true, true, false},
		{"warn", true, false, false},
		{"error", false, false, false},
		{"verbose", true, true, false}, // unknown falls back to info
	} {
		t.Run(tc.level, func(t *testing.T) {
			var buf bytes.Buffer
			log := New(&buf, tc.level, "json")
			log.Debug("d")
			log.Info("i")
			log.Warn("w")

			got := buf.String()
			for _, want := range []struct {
				name string
				on   bool
				text string
			}{
				{"debug", tc.emitDebug, `"msg":"d"`},
				{"info", tc.emitInfo, `"msg":"i"`},
				{"warn", tc.emitWarn, `"msg":"w"`},
			} {
				if present := strings.Contains(got, want.text); present != want.on {
					t.Errorf("%s emitted = %v; want %v (output %q)", want.name, present, want.on, got)
				}
			}
		})
	}
}

// TestAddSourceIsOff pins the record shape the spec allows: event_type already
// identifies the record, and a source location on every line is noise. Without
// this, flipping AddSource to true fails nothing.
func TestAddSourceIsOff(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "info", "json").Info("hello")

	if m := decodeLine(t, &buf); m["source"] != nil {
		t.Errorf("source = %v; want the field absent", m["source"])
	}
}

// TestConfigLoadedRecordsTheRegistrySize pins the second event, which the brief's
// tests above never call: `tools` and `categories` are both ints, so swapping
// them compiles and produces a record that reads plausibly while being wrong.
// The numbers differ on purpose.
func TestConfigLoadedRecordsTheRegistrySize(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info", "json")

	ConfigLoaded(log, "http", 7, 3)

	m := decodeLine(t, &buf)
	if m["event_type"] != "config_loaded" {
		t.Errorf("event_type = %v; want config_loaded", m["event_type"])
	}
	if m["transport"] != "http" {
		t.Errorf("transport = %v; want http", m["transport"])
	}
	if m["tools"] != float64(7) {
		t.Errorf("tools = %v; want 7", m["tools"])
	}
	if m["categories"] != float64(3) {
		t.Errorf("categories = %v; want 3 (swapped with tools?)", m["categories"])
	}
}

// TestStartupFailedRecordsTheError pins the third event. It asserts the level and
// the event_type, not just the text: a startup failure logged at info level would
// vanish under the `--log-level error` this project recommends for production,
// which is exactly when it matters.
func TestStartupFailedRecordsTheError(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info", "json")

	StartupFailed(log, errors.New("listen tcp 127.0.0.1:9900: bind: address already in use"))

	m := decodeLine(t, &buf)
	if m["event_type"] != "startup_error" {
		t.Errorf("event_type = %v; want startup_error", m["event_type"])
	}
	if m["level"] != "ERROR" {
		t.Errorf("level = %v; want ERROR", m["level"])
	}
	if got, _ := m["error"].(string); !strings.Contains(got, "address already in use") {
		t.Errorf("error = %v; want the underlying message", m["error"])
	}
}

// TestEventTypeIsAlwaysPresent pins the invariant the spec states and every
// dashboard depends on: the four events are distinguishable by this field
// alone. The per-event tests above assert the same field with their other
// attributes; this table is here so the values are visible in one place,
// and so adding a fifth event means touching one list rather than guessing
// where to add a test.
func TestEventTypeIsAlwaysPresent(t *testing.T) {
	for _, tc := range []struct {
		name string
		emit func(*bytes.Buffer)
		want string
	}{
		{
			name: "tool call",
			emit: func(b *bytes.Buffer) { ToolCalled(New(b, "info", "json"), "T", time.Millisecond, nil) },
			want: "tool_call",
		},
		{
			name: "config loaded",
			emit: func(b *bytes.Buffer) { ConfigLoaded(New(b, "info", "json"), "stdio", 0, 0) },
			want: "config_loaded",
		},
		{
			name: "startup failed",
			emit: func(b *bytes.Buffer) { StartupFailed(New(b, "info", "json"), errors.New("x")) },
			want: "startup_error",
		},
		{
			name: "opensearch request",
			emit: func(b *bytes.Buffer) {
				RequestDone(New(b, "info", "json"), "GET", "/_cat/indices", 200, time.Millisecond, 100, nil)
			},
			want: "opensearch_request",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tc.emit(&buf)
			if m := decodeLine(t, &buf); m["event_type"] != tc.want {
				t.Errorf("event_type = %v; want %q", m["event_type"], tc.want)
			}
		})
	}
}

// TestRequestDoneRecordsSuccess pins the opensearch_request event on success:
// level info, method, endpoint, status_code, duration_ms, response_size, and no
// error field.
func TestRequestDoneRecordsSuccess(t *testing.T) {
	var buf bytes.Buffer
	RequestDone(New(&buf, "info", "json"), "GET", "/_cat/indices", 200, 1500*time.Microsecond, 1024, nil)

	m := decodeLine(t, &buf)
	if m["event_type"] != "opensearch_request" {
		t.Errorf("event_type = %v", m["event_type"])
	}
	if m["level"] != "INFO" {
		t.Errorf("level = %v; want INFO", m["level"])
	}
	if m["http_method"] != "GET" {
		t.Errorf("http_method = %v", m["http_method"])
	}
	if m["endpoint"] != "/_cat/indices" {
		t.Errorf("endpoint = %v", m["endpoint"])
	}
	if m["status_code"] != float64(200) {
		t.Errorf("status_code = %v; want 200", m["status_code"])
	}
	if got, ok := m["duration_ms"].(float64); !ok || got != 1.5 {
		t.Errorf("duration_ms = %v; want 1.5", m["duration_ms"])
	}
	if m["response_size"] != float64(1024) {
		t.Errorf("response_size = %v; want 1024", m["response_size"])
	}
	if _, present := m["error"]; present {
		t.Errorf("error must be absent on success: %v", m)
	}
}

// TestRequestDoneRecordsError pins the opensearch_request event on failure:
// level error, the error field present, status_code and response_size omitted
// when zero (no response received).
func TestRequestDoneRecordsError(t *testing.T) {
	var buf bytes.Buffer
	RequestDone(New(&buf, "info", "json"), "POST", "/_search", 0, time.Millisecond, 0, errors.New("connection refused"))

	m := decodeLine(t, &buf)
	if m["event_type"] != "opensearch_request" {
		t.Errorf("event_type = %v", m["event_type"])
	}
	if m["level"] != "ERROR" {
		t.Errorf("level = %v; want ERROR", m["level"])
	}
	if m["error"] != "connection refused" {
		t.Errorf("error = %v; want the error text", m["error"])
	}
	if _, present := m["status_code"]; present {
		t.Errorf("status_code must be absent when 0: %v", m)
	}
	if _, present := m["response_size"]; present {
		t.Errorf("response_size must be absent when 0: %v", m)
	}
}

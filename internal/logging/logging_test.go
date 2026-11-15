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

// TestNewNilWriterUsesStderr is the production wiring: nil means "the process's
// stderr", because cli.Run builds a logger before it has a command to ask for a
// writer. os.Stderr is swapped for a pipe rather than inspected, since that is
// the only way to observe which stream the handler chose.
func TestNewNilWriterUsesStderr(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	old := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = old })

	log := New(nil, "info", "text")
	log.Info("hello")

	if err := w.Close(); err != nil {
		t.Fatalf("close pipe: %v", err)
	}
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

// TestEventTypeIsAlwaysPresent is the invariant the spec states and every
// dashboard depends on: the three events are distinguishable by this field
// alone. Checked across all of them rather than one at a time so a new helper
// added later is caught by the same test.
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

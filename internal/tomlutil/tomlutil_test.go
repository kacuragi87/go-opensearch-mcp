package tomlutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// durationHost is the decode target for the duration cases: a struct with one
// Duration field, the shape config.Config's OpenSearch block has.
type durationHost struct {
	Timeout Duration `toml:"timeout"`
}

func TestDurationQuotedString(t *testing.T) {
	var h durationHost
	if err := toml.Unmarshal([]byte(`timeout = "45s"`), &h); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got := time.Duration(h.Timeout); got != 45*time.Second {
		t.Errorf("timeout = %v; want 45s", got)
	}
}

// TestDurationBareIntegerIsNanoseconds pins the Go convention go-toml applies
// to a bare integer: it never reaches UnmarshalText, so `timeout = 30` means
// 30ns exactly as `var d time.Duration = 30` does.
func TestDurationBareIntegerIsNanoseconds(t *testing.T) {
	var h durationHost
	if err := toml.Unmarshal([]byte("timeout = 30"), &h); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got := time.Duration(h.Timeout); got != 30*time.Nanosecond {
		t.Errorf("timeout = %v; want 30ns", got)
	}
}

func TestDurationGarbageIsAnError(t *testing.T) {
	var h durationHost
	err := toml.Unmarshal([]byte(`timeout = "abc"`), &h)
	if err == nil {
		t.Fatal("Unmarshal of \"abc\" returned nil; want an error")
	}
	if !strings.Contains(err.Error(), "abc") {
		t.Errorf("err = %v; want it to name the value", err)
	}
}

func TestDecodeMissingFileFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.toml")
	var h durationHost
	err := Decode(path, &h)
	if err == nil {
		t.Fatal("Decode of a missing file returned nil; want an error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("err = %v; want it to name the path %q", err, path)
	}
}

// TestDecodeRejectsUnknownKey pins the strict mode and the key naming: a typo'd
// key must fail with the key in the message, not a generic sentence.
func TestDecodeRejectsUnknownKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "typo.toml")
	if err := os.WriteFile(path, []byte("timeoutt = \"30s\"\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	var h durationHost
	err := Decode(path, &h)
	if err == nil {
		t.Fatal("Decode accepted an unknown key; want an error")
	}
	wrapped := NameUnknownKeys(err)
	if !strings.Contains(wrapped.Error(), "timeoutt") {
		t.Errorf("err = %v; want it to name the key timeoutt", wrapped)
	}
}

// TestDurationMarshalTextRoundTrip keeps the encoder honest: MarshalText is the
// only thing that would notice it drifting from the parser.
func TestDurationMarshalTextRoundTrip(t *testing.T) {
	h := durationHost{Timeout: Duration(90 * time.Minute)}
	out, err := toml.Marshal(h)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var back durationHost
	if err := toml.Unmarshal(out, &back); err != nil {
		t.Fatalf("re-Unmarshal: %v", err)
	}
	if back.Timeout != h.Timeout {
		t.Errorf("round trip = %v; want %v", time.Duration(back.Timeout), time.Duration(h.Timeout))
	}
}

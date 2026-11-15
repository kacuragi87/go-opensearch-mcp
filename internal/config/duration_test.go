package config

import (
	"testing"
	"time"
)

// TestDurationFromTOML pins the two spellings a TOML user can write, because
// they mean wildly different things and the decoder reaches them through two
// different paths: a quoted string goes through UnmarshalText, while a bare
// integer is assigned straight into the int64 field by go-toml, so it is
// nanoseconds exactly as `var d time.Duration = 30` would be. Without this
// test, "timeout = 30" silently means 30ns and no other test notices.
func TestDurationFromTOML(t *testing.T) {
	cfg, err := Load("testdata/int_duration.toml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := time.Duration(cfg.OpenSearch.Timeout); got != 30*time.Nanosecond {
		t.Errorf("timeout = %v; want 30ns (a bare integer is a Go duration literal)", got)
	}
	if got := time.Duration(cfg.OpenSearch.QueryTimeout); got != 2*time.Minute {
		t.Errorf("query_timeout = %v; want 2m (a quoted string is parsed)", got)
	}
	if got := time.Duration(cfg.OpenSearch.VersionProbeTimeout); got != 0 {
		t.Errorf("version_probe_timeout = %v; want 0", got)
	}
}

// TestDurationRejectsBareNumberInText is the env half of the same contract:
// Opensearch_TIMEOUT arrives as a string, and a bare "30" there is rejected
// rather than guessed at, because only the TOML integer path has Go's literal
// convention to fall back on.
func TestDurationRejectsBareNumberInText(t *testing.T) {
	var d Duration
	if err := d.UnmarshalText([]byte("30")); err == nil {
		t.Fatalf("UnmarshalText(\"30\") = nil; want an error naming the ambiguous value")
	}
}

// TestDurationTextRoundTrip keeps MarshalText honest: it is the only thing that
// would notice the encoder drifting from the parser, and without a test the
// method is dead weight with a claim nobody checks.
func TestDurationTextRoundTrip(t *testing.T) {
	for _, want := range []time.Duration{0, 30 * time.Second, 90 * time.Minute} {
		text, err := Duration(want).MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%v): %v", want, err)
		}
		var got Duration
		if err := got.UnmarshalText(text); err != nil {
			t.Fatalf("UnmarshalText(%q): %v", text, err)
		}
		if time.Duration(got) != want {
			t.Errorf("round trip of %v produced %q = %v", want, text, time.Duration(got))
		}
	}
}

func TestDurationDecoding(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    time.Duration
		wantErr bool
	}{
		{"seconds", "30s", 30 * time.Second, false},
		{"minutes", "5m", 5 * time.Minute, false},
		{"zero", "0s", 0, false},
		{"bare number is invalid", "30", 0, true},
		{"garbage", "soon", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d Duration
			err := d.UnmarshalText([]byte(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("UnmarshalText(%q) = nil error; want error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unmarshal error: %v", err)
			}
			if time.Duration(d) != tt.want {
				t.Errorf("got %v; want %v", time.Duration(d), tt.want)
			}
		})
	}
}

package cli

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig puts a TOML document in the test's temp dir and returns its path.
// A real file is used rather than a fake loader because the precedence chain is
// exactly "Load, then env, then flags" — stubbing Load would leave the only
// interesting seam untested.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

// parseFlags builds the flag surface from a command line, the way Run does
// before loadConfig runs.
func parseFlags(t *testing.T, args []string) *flag.FlagSet {
	t.Helper()
	fs := flag.NewFlagSet("mcp-opensearch", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	registerFlags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return fs
}

// TestLoadConfigPrecedence is the central contract in one place:
// flags > env > file, with each source winning only the keys it actually sets.
// Every layer sets a different field in each scenario, so a swapped call order
// changes the result instead of being masked by one source overwriting the
// whole struct.
func TestLoadConfigPrecedence(t *testing.T) {
	const file = `
[server]
transport  = "http"
host       = "0.0.0.0"
port       = 9100
log_level  = "warn"
log_format = "json"

[opensearch]
url = ["https://file-node:9200"]
`
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want func(t *testing.T, cfg configSnapshot)
	}{
		{
			name: "file only",
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.port != 9100 || cfg.host != "0.0.0.0" || cfg.transport != "http" {
					t.Errorf("cfg = %+v; want the file's values", cfg)
				}
				// The defaults are info/text, so these two also prove Load ran at
				// all rather than the test passing on Defaults().
				if cfg.logLevel != "warn" || cfg.logFormat != "json" {
					t.Errorf("log = %q/%q; want warn/json from the file", cfg.logLevel, cfg.logFormat)
				}
			},
		},
		{
			name: "env beats file",
			env:  map[string]string{"MCP_PORT": "9200", "MCP_LOG_LEVEL": "error"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.port != 9200 {
					t.Errorf("port = %d; want 9200 (env beats file)", cfg.port)
				}
				if cfg.logLevel != "error" {
					t.Errorf("log_level = %q; want error (env beats file)", cfg.logLevel)
				}
				// A key env does not set must keep the file's value.
				if cfg.host != "0.0.0.0" || cfg.transport != "http" || cfg.logFormat != "json" {
					t.Errorf("cfg = %+v; env clobbered keys it did not set", cfg)
				}
			},
		},
		{
			name: "flag beats env",
			args: []string{"-port", "9300"},
			env:  map[string]string{"MCP_PORT": "9200"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.port != 9300 {
					t.Errorf("port = %d; want 9300 (flag beats env)", cfg.port)
				}
			},
		},
		{
			name: "flag beats file on a key env left alone",
			args: []string{"-transport", "stdio"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.transport != "stdio" {
					t.Errorf("transport = %q; want stdio (flag beats file)", cfg.transport)
				}
				if cfg.port != 9100 {
					t.Errorf("port = %d; want 9100 from the file", cfg.port)
				}
			},
		},
		{
			// -host and -log-format get their own case because each has its
			// own changed guard: a guard wired to the wrong flag name leaves the
			// source value in place and no other case would notice.
			name: "flag beats env for host and log-format",
			args: []string{"-host", "10.0.0.5", "-log-format", "text"},
			env:  map[string]string{"MCP_HOST": "192.0.2.1", "MCP_LOG_FORMAT": "json"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.host != "10.0.0.5" {
					t.Errorf("host = %q; want 10.0.0.5 (flag beats env)", cfg.host)
				}
				if cfg.logFormat != "text" {
					t.Errorf("log_format = %q; want text (flag beats env)", cfg.logFormat)
				}
			},
		},
	}

	path := writeConfig(t, file)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-config", path}, tc.args...)
			fs := parseFlags(t, args)

			cfg, _, err := loadConfig(fs, lookupFrom(tc.env))
			if err != nil {
				t.Fatalf("loadConfig: %v", err)
			}
			tc.want(t, configSnapshot{
				transport: cfg.Server.Transport,
				host:      cfg.Server.Host,
				port:      cfg.Server.Port,
				logLevel:  cfg.Server.LogLevel,
				logFormat: cfg.Server.LogFormat,
			})
		})
	}
}

// configSnapshot keeps the assertions above readable: Config is large, and
// printing all of it on failure hides the field that actually changed.
type configSnapshot struct {
	transport, host     string
	port                int
	logLevel, logFormat string
}

// lookupFrom builds the env lookup the tests drive: a fixed map, so a developer
// machine's ambient OPENSEARCH_*/MCP_* exports cannot change the outcome.
func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

// TestLoadConfigDefaultsWithoutFileOrEnv pins the base layer: with no file and no
// env, the answer is Defaults() and the flag layer adds only what was set.
func TestLoadConfigDefaultsWithoutFileOrEnv(t *testing.T) {
	cfg, warnings, err := loadConfig(parseFlags(t, nil), lookupFrom(nil))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v; want none", warnings)
	}
	if cfg.Server.Transport != "stdio" || cfg.Server.Port != 9900 {
		t.Errorf("cfg = %+v; want the defaults", cfg.Server)
	}
}

// TestLoadConfigMissingFileExitsTwo keeps a typo in -config from silently
// starting on defaults: the error must be a plain error (Run maps it to 2),
// not a silent fall back.
func TestLoadConfigMissingFileExitsTwo(t *testing.T) {
	fs := parseFlags(t, []string{"-config", filepath.Join(t.TempDir(), "nope.toml")})

	_, _, err := loadConfig(fs, lookupFrom(nil))
	if err == nil {
		t.Fatal("loadConfig accepted a missing file")
	}
}

// TestLoadConfigReturnsEnvWarnings is the plumbing the warning contract rests
// on: the removed-key warnings must survive loadConfig so Run can print them
// before validation runs.
func TestLoadConfigReturnsEnvWarnings(t *testing.T) {
	_, warnings, err := loadConfig(parseFlags(t, nil), lookupFrom(map[string]string{
		"OPENSEARCH_MODE": "multi",
	}))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "OPENSEARCH_MODE") {
		t.Fatalf("warnings = %v; want one naming OPENSEARCH_MODE", warnings)
	}
}
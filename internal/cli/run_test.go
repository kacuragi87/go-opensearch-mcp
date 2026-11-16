package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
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

// parseFlags builds the flag surface from a command line, the way cobra does
// before RunE runs.
func parseFlags(t *testing.T, args []string) *FlagValues {
	t.Helper()
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	values := Flags(fs)
	if err := fs.Parse(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return values
}

// TestLoadConfigPrecedence is the task's central contract in one place:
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
			args: []string{"--port", "9300"},
			env:  map[string]string{"MCP_PORT": "9200"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.port != 9300 {
					t.Errorf("port = %d; want 9300 (flag beats env)", cfg.port)
				}
			},
		},
		{
			name: "flag beats file on a key env left alone",
			args: []string{"--transport", "stdio"},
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
			// --host and --log-format get their own case because each has its
			// own Changed guard: a guard wired to the wrong flag name leaves the
			// source value in place and no other case would notice.
			name: "flag beats env for host and log-format",
			args: []string{"--host", "10.0.0.5", "--log-format", "text"},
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
			args := append([]string{"--config", path}, tc.args...)
			flags := parseFlags(t, args)

			cfg, _, err := loadConfig(flags, lookupFrom(tc.env))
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

// TestLoadConfigDefaultsWithoutFileOrEnv pins the base layer: with no file and no
// env, the answer is Defaults() and the flag layer adds only what was set.
//
// clearConfigEnv is still needed even though loadConfig gets lookupFrom(nil): the
// removed-key prefix family is discovered by iterating os.Environ(), because an
// open-ended family cannot be enumerated through a lookup function. A machine
// that exports OPENSEARCH_MEMORY_* therefore adds a warning this test would
// otherwise see.
func TestLoadConfigDefaultsWithoutFileOrEnv(t *testing.T) {
	clearConfigEnv(t)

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

// TestLoadConfigMissingFileExitsTwo keeps a typo in --config from silently
// starting on defaults: the error must be a usage error, not a runtime one.
func TestLoadConfigMissingFileExitsTwo(t *testing.T) {
	flags := parseFlags(t, []string{"--config", filepath.Join(t.TempDir(), "nope.toml")})

	_, _, err := loadConfig(flags, lookupFrom(nil))
	if err == nil {
		t.Fatal("loadConfig accepted a missing file")
	}
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 2 {
		t.Errorf("err = %v; want an *ExitError with code 2", err)
	}
}

// TestLoadConfigReturnsEnvWarnings is the plumbing the warning contract rests
// on: the removed-key warnings must survive loadConfig so runServer can print
// them before validation runs.
func TestLoadConfigReturnsEnvWarnings(t *testing.T) {
	clearConfigEnv(t)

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

// clearConfigEnv removes every ambient OPENSEARCH_*/MCP_* variable for the
// duration of one test, restoring the previous values on cleanup.
//
// The tests below drive runServer, which reads os.LookupEnv directly, so a
// developer machine that exports OPENSEARCH_TIMEOUT=30 (rejected, see R12) or any
// other unparsable value makes a correct tree fail. Clearing only the keys a test
// thinks of is not enough: the point is that the test's outcome must not depend
// on the machine. Never call this from a parallel test — t.Setenv's guard does
// not cover the raw os calls.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, "OPENSEARCH_") && !strings.HasPrefix(name, "MCP_") {
			continue
		}
		value := os.Getenv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
		t.Cleanup(func() { _ = os.Setenv(name, value) })
	}
}

// TestRunServerWritesNothingToStdout is the §6 output-discipline rule at the only
// place Task 4 can observe it. In stdio mode stdout is the JSON-RPC channel, so a
// startup banner is protocol corruption; the server itself arrives in Task 6, and
// this test is what stops a debugging print from surviving into it.
func TestRunServerWritesNothingToStdout(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_URL", "https://localhost:9200")

	root, out, _ := newTestRoot(t)
	if err := Execute(context.Background(), root, []string{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := out.String(); got != "" {
		t.Errorf("stdout = %q; want nothing (stdio mode uses it for JSON-RPC)", got)
	}
}

// TestRunServerValidationErrorExitsTwo covers the path Execute takes on a bad
// config: exit 2, one line of error, and still nothing on stdout.
func TestRunServerValidationErrorExitsTwo(t *testing.T) {
	clearConfigEnv(t)

	root, out, errOut := newTestRoot(t)
	err := Execute(context.Background(), root, []string{})
	if err == nil {
		t.Fatal("want an error with no URL configured")
	}
	if code := exitCodeOf(err); code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if got := out.String(); got != "" {
		t.Errorf("stdout = %q; want nothing", got)
	}
	if !strings.Contains(errOut.String(), "opensearch.url") {
		t.Errorf("stderr = %q; want it to name opensearch.url", errOut.String())
	}
}

// TestRunStrayArgumentExitsTwo pins the exit-code table for the one error cobra
// does not route through FlagErrorFunc. Without the Args wrapper this exits 1,
// because the error is an ordinary one and exitCodeOf defaults to a runtime
// failure.
func TestRunStrayArgumentExitsTwo(t *testing.T) {
	root, _, errOut := newTestRoot(t)
	err := Execute(context.Background(), root, []string{"extra"})
	if err == nil {
		t.Fatal("want an error for a stray positional argument")
	}
	if code := exitCodeOf(err); code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	// fang's error handler prints regardless of SilenceErrors, which only stops
	// cobra from printing the same thing a second time.
	if !strings.Contains(errOut.String(), "extra") {
		t.Errorf("stderr = %q; want it to name the stray argument", errOut.String())
	}
}

// TestRunServerWarningsPrecedeValidation pins the ordering the report and the
// plan both claim: a migrated manifest missing its URL must see the "not ported"
// warning as well as the validation error, because the warning explains a
// setting the user is looking at right now.
func TestRunServerWarningsPrecedeValidation(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_MODE", "multi")

	root, _, errOut := newTestRoot(t)
	if err := Execute(context.Background(), root, []string{}); err == nil {
		t.Fatal("want a validation error with no URL configured")
	}

	text := errOut.String()
	warningAt := strings.Index(text, "OPENSEARCH_MODE")
	errorAt := strings.Index(text, "opensearch.url")
	if warningAt < 0 {
		t.Fatalf("stderr = %q; want the OPENSEARCH_MODE warning", text)
	}
	if errorAt < 0 {
		t.Fatalf("stderr = %q; want the opensearch.url error", text)
	}
	if warningAt > errorAt {
		t.Errorf("validation error was printed before the warning:\n%s", text)
	}
}

// TestRunServerInvalidLevelStillWarnsThenExitsTwo pins the behaviour that makes
// logging.New's fallback reachable rather than defensive. runServer builds the
// logger before cfg.Validate, so a misspelled level logs the warnings at the
// info fallback and only then fails validation. Both halves matter: dropping the
// warning would lose the "not ported" explanation, and not exiting 2 would accept
// a typo the flag layer is supposed to reject.
func TestRunServerInvalidLevelStillWarnsThenExitsTwo(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_MODE", "multi")

	root, _, errOut := newTestRoot(t)
	err := Execute(context.Background(), root, []string{"--log-level", "verbose"})
	if err == nil {
		t.Fatal("want an error for an unknown log level")
	}
	if code := exitCodeOf(err); code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}

	text := errOut.String()
	if !strings.Contains(text, "OPENSEARCH_MODE") {
		t.Errorf("stderr = %q; want the warning even though the level is invalid", text)
	}
	if !strings.Contains(text, "log_level") {
		t.Errorf("stderr = %q; want the log_level validation error", text)
	}
}

// TestRunServerLogLevelErrorSilencesWarnings pins the deliberate consequence of
// routing env warnings through slog: the resolved level governs them. A future
// change to fmt.Fprintln would make warnings appear despite --log-level error,
// which is the opposite of "the flag wins over the file".
func TestRunServerLogLevelErrorSilencesWarnings(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_MODE", "multi")
	t.Setenv("OPENSEARCH_URL", "https://localhost:9200")

	root, _, errOut := newTestRoot(t)
	if err := Execute(context.Background(), root, []string{"--log-level", "error"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(errOut.String(), "OPENSEARCH_MODE") {
		t.Errorf("stderr = %q; --log-level error must silence the warning", errOut.String())
	}
}

func TestRunStdioServesToolsList(t *testing.T) {
	clearConfigEnv(t)
	// The server refuses to start without a node URL, so this test would fail at
	// validation -- not at the assertion it exists for. Nothing here reaches the
	// network: `tools/list` is answered by the registry, and no tool exists yet.
	t.Setenv("OPENSEARCH_URL", "https://localhost:9200")

	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")
	var out bytes.Buffer

	root := NewRootCommand(Deps{})
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetIn(in)

	// An explicit empty slice, never nil: cobra treats a nil arg list as "unset"
	// and falls back to os.Args[1:], which under `go test` holds the test
	// binary's own flags.
	//
	// The stdio transport returns when the input is exhausted, so this does not block.
	if err := Execute(context.Background(), root, []string{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out.String(), `"tools"`) {
		t.Errorf("stdout carries no tools/list response: %q", out.String())
	}
	// Every line on stdout must be a JSON-RPC frame. A substring check alone
	// passes with a banner in front of the response, which is exactly the
	// regression this test exists to catch.
	//
	// Split without TrimSpace: trimming the whole string would swallow a blank
	// line before or after the frame, and a banner can be whitespace.
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout has %d lines; want exactly one JSON-RPC frame: %q", len(lines), out.String())
	}
	var frame struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      int             `json:"id"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &frame); err != nil {
		t.Fatalf("stdout is not a JSON-RPC frame: %q: %v", lines[0], err)
	}
	if frame.JSONRPC != "2.0" || frame.ID != 1 {
		t.Errorf("frame = %+v; want jsonrpc 2.0, id 1", frame)
	}
	// The frame must be the answer to the request this test sent, not any frame
	// that happens to be valid JSON-RPC.
	var result struct {
		Tools *[]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(frame.Result, &result); err != nil {
		t.Fatalf("result is not a tools/list result: %s: %v", frame.Result, err)
	}
	if result.Tools == nil {
		t.Fatal("tools/list result has no tools field")
	}
	if len(*result.Tools) != 1 {
		t.Errorf("tools/list returned %d tools; want 1 (ListIndexTool)", len(*result.Tools))
	}
}

// TestRunServerClientConstructionFailure pins the path where the config passes
// validation and the client still cannot be built: an unreadable certificate
// file is accepted by the config layer, which only checks that the key is set,
// and fails in New, which reads it. The process must exit non-zero, name the
// setting on stderr, and leave stdout untouched, which in stdio mode is the
// JSON-RPC channel.
func TestRunServerClientConstructionFailure(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_URL", "https://localhost:9200")
	t.Setenv("OPENSEARCH_CA_CERT_PATH", filepath.Join(t.TempDir(), "missing.pem"))

	root, out, errOut := newTestRoot(t)
	err := Execute(context.Background(), root, []string{})
	if err == nil {
		t.Fatal("want an error when the certificate file cannot be read")
	}
	if code := exitCodeOf(err); code != 1 {
		t.Errorf("exit code = %d; want 1 (runtime failure)", code)
	}
	if got := out.String(); got != "" {
		t.Errorf("stdout = %q; want nothing", got)
	}
	if !strings.Contains(errOut.String(), "opensearch.ca_cert_path") {
		t.Errorf("stderr = %q; want it to name opensearch.ca_cert_path", errOut.String())
	}
}

// closedPortURL returns the base URL of a port that was free a moment ago: a
// listener is opened and closed, so a dial to the port is refused rather than
// timing out. It names an unreachable cluster without depending on what the
// developer's machine happens to run on a fixed port.
func closedPortURL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return "http://" + addr
}

// TestRunServerDiscoveryFailureStillServesToolsList proves the client is really
// wired into runServer, not just that New is nil-safe: with discovery enabled,
// the unreachable cluster produces a logged warning from the constructed
// client, and tools/list still answers. A tree that skipped the construction
// would pass the tools/list half and fail the log half.
func TestRunServerDiscoveryFailureStillServesToolsList(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("OPENSEARCH_URL", closedPortURL(t))
	t.Setenv("OPENSEARCH_DISCOVER_NODES", "true")
	// The dial to a closed port fails fast, but the timeout bounds the request
	// in case the port is blackholed rather than refused.
	t.Setenv("OPENSEARCH_TIMEOUT", "200ms")

	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")
	var out, errOut bytes.Buffer

	root := NewRootCommand(Deps{})
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(in)

	if err := Execute(context.Background(), root, []string{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout has %d lines; want exactly one JSON-RPC frame: %q", len(lines), out.String())
	}
	var frame struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &frame); err != nil {
		t.Fatalf("stdout is not a JSON-RPC frame: %q: %v", lines[0], err)
	}
	var result struct {
		Tools *[]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(frame.Result, &result); err != nil || result.Tools == nil {
		t.Fatalf("frame is not a tools/list result: %s", lines[0])
	}
	if len(*result.Tools) != 1 {
		t.Errorf("tools/list returned %d tools; want 1 (ListIndexTool)", len(*result.Tools))
	}

	if !strings.Contains(errOut.String(), "node discovery failed") {
		t.Errorf("stderr = %q; want the discovery failure from the constructed client", errOut.String())
	}
}

// A stray positional argument is a usage error, so it must exit 2 like an
// unknown flag. Task 4 pinned this in TestRunStrayArgumentExitsTwo when the Args
// wrapper landed; the case is not repeated here because Task 6 does not touch
// that path and a second copy would only drift.

package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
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
		{
			// -debug is an alias for -log-level debug; the deleted flags_test.go
			// pinned this, and without a case here a regression in the alias
			// branch ships green.
			name: "debug sets log level debug",
			args: []string{"-debug"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.logLevel != "debug" {
					t.Errorf("log_level = %q; want debug (-debug alias)", cfg.logLevel)
				}
			},
		},
		{
			// An explicit -log-level wins over -debug regardless of argument
			// order: changed answers "did the user spell this out?".
			name: "explicit log-level wins over debug",
			args: []string{"-debug", "-log-level", "warn"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.logLevel != "warn" {
					t.Errorf("log_level = %q; want warn (explicit -log-level beats -debug)", cfg.logLevel)
				}
			},
		},
		{
			name: "explicit log-level wins over debug (reversed order)",
			args: []string{"-log-level", "warn", "-debug"},
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.logLevel != "warn" {
					t.Errorf("log_level = %q; want warn (explicit -log-level beats -debug)", cfg.logLevel)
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

// --- child-process tests (Task 8) ---

var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mcp-opensearch-cli")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binPath = filepath.Join(dir, "mcp-opensearch")
	out, err := exec.Command("go", "build", "-o", binPath, "../../cmd/mcp-opensearch").CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	// os.Exit does not run defers, so the cleanup happens here explicitly after
	// m.Run rather than in a defer that would never fire.
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// runChild runs the binary with args, env and stdin; returns exit code,
// stdout, stderr. The child's environment is the parent's minus every
// OPENSEARCH_*/MCP_* variable, plus the test's explicit env: a developer
// machine's exports must not change the outcome (spec Test strategy: "the child
// gets an explicit env"), and a leaked OPENSEARCH_URL would let a test talk to a
// real cluster.
func runChild(t *testing.T, env map[string]string, stdin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Env = append(hermeticEnv(), envSlice(env)...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else {
			t.Fatalf("run child: %v", err)
		}
	}
	return code, stdout.String(), stderr.String()
}

// hermeticEnv returns the parent environment with every config-prefix variable
// removed, so a test's outcome does not depend on the machine.
func hermeticEnv() []string {
	out := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "OPENSEARCH_") || strings.HasPrefix(name, "MCP_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func envSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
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

func TestVersionPrintsBuildVersion(t *testing.T) {
	code, out, _ := runChild(t, nil, "", "-version")
	if code != 0 {
		t.Errorf("exit code = %d; want 0", code)
	}
	want := "mcp-opensearch " + buildinfo.Version + " (" + runtime.Version() + ")\n"
	if out != want {
		t.Errorf("stdout = %q; want %q", out, want)
	}
}

func TestUnknownFlagExitsTwo(t *testing.T) {
	code, out, errOut := runChild(t, nil, "", "-nope")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if out != "" {
		t.Errorf("stdout = %q; want empty", out)
	}
	if !strings.Contains(errOut, "nope") {
		t.Errorf("stderr = %q; want it to name the flag", errOut)
	}
}

func TestStrayArgumentExitsTwo(t *testing.T) {
	code, out, errOut := runChild(t, nil, "", "extra")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if out != "" {
		t.Errorf("stdout = %q; want empty", out)
	}
	if !strings.Contains(errOut, "extra") {
		t.Errorf("stderr = %q; want it to name the stray argument", errOut)
	}
}

func TestValidationErrorExitsTwo(t *testing.T) {
	code, out, errOut := runChild(t, nil, "")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if out != "" {
		t.Errorf("stdout = %q; want empty", out)
	}
	if !strings.Contains(errOut, "opensearch.url") {
		t.Errorf("stderr = %q; want it to name opensearch.url", errOut)
	}
}

func TestWarningsPrecedeValidation(t *testing.T) {
	code, _, errOut := runChild(t, map[string]string{"OPENSEARCH_MODE": "multi"}, "")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	warningAt := strings.Index(errOut, "OPENSEARCH_MODE")
	errorAt := strings.Index(errOut, "opensearch.url")
	if warningAt < 0 {
		t.Fatalf("stderr = %q; want the OPENSEARCH_MODE warning", errOut)
	}
	if errorAt < 0 {
		t.Fatalf("stderr = %q; want the opensearch.url error", errOut)
	}
	if warningAt > errorAt {
		t.Errorf("validation error was printed before the warning:\n%s", errOut)
	}
}

func TestInvalidLevelStillWarnsThenExitsTwo(t *testing.T) {
	code, _, errOut := runChild(t, map[string]string{"OPENSEARCH_MODE": "multi"}, "", "-log-level", "verbose")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if !strings.Contains(errOut, "OPENSEARCH_MODE") {
		t.Errorf("stderr = %q; want the warning even though the level is invalid", errOut)
	}
	if !strings.Contains(errOut, "log_level") {
		t.Errorf("stderr = %q; want the log_level validation error", errOut)
	}
}

func TestLogLevelErrorSilencesWarnings(t *testing.T) {
	code, _, errOut := runChild(t, map[string]string{
		"OPENSEARCH_MODE": "multi",
		"OPENSEARCH_URL":  "https://localhost:9200",
	}, "", "-log-level", "error")
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	if strings.Contains(errOut, "OPENSEARCH_MODE") {
		t.Errorf("stderr = %q; -log-level error must silence the warning", errOut)
	}
}

func TestClientConstructionFailure(t *testing.T) {
	code, out, errOut := runChild(t, map[string]string{
		"OPENSEARCH_URL":          "https://localhost:9200",
		"OPENSEARCH_CA_CERT_PATH": filepath.Join(t.TempDir(), "missing.pem"),
	}, "")
	if code != 1 {
		t.Errorf("exit code = %d; want 1 (runtime failure)", code)
	}
	if out != "" {
		t.Errorf("stdout = %q; want empty", out)
	}
	if !strings.Contains(errOut, "opensearch.ca_cert_path") {
		t.Errorf("stderr = %q; want it to name opensearch.ca_cert_path", errOut)
	}
}

// TestStdioServesToolsList is the stronger form the spec asks for: the child
// gets the real os.Stdin/os.Stdout the production code uses, and the assertion
// is on the real JSON-RPC frame. The default policy serves only core_tools
// (16), so the env enables all four populated categories to pin the full
// 43-tool catalog.
func TestStdioServesToolsList(t *testing.T) {
	code, out, _ := runChild(t, map[string]string{
		"OPENSEARCH_URL":                closedPortURL(t),
		"OPENSEARCH_ENABLED_CATEGORIES": "core_tools,search_relevance,agentic_memory,observability",
	}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n")
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout has %d lines; want exactly one JSON-RPC frame: %q", len(lines), out)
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
	var result struct {
		Tools *[]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(frame.Result, &result); err != nil || result.Tools == nil {
		t.Fatalf("frame is not a tools/list result: %s", lines[0])
	}
	if len(*result.Tools) != 43 {
		t.Errorf("tools/list returned %d tools; want 43 (all four enabled categories: core_tools + search_relevance + agentic_memory + observability)", len(*result.Tools))
	}
}

func TestLegacyFlagsAcceptedAndWarned(t *testing.T) {
	code, out, errOut := runChild(t, map[string]string{"OPENSEARCH_URL": closedPortURL(t)},
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n", "-mode", "solo")
	if code != 0 {
		t.Fatalf("exit code = %d; want 0 (accepted, ignored)", code)
	}
	if !strings.Contains(errOut, "mode") {
		t.Errorf("stderr = %q; want the not-ported warning naming mode", errOut)
	}
	if !strings.Contains(out, `"tools"`) {
		t.Errorf("stdout = %q; want the tools/list frame", out)
	}
}

// TestFlagSurface proves every flag still parses: a renamed or dropped flag
// would exit 2 with "not defined", which is the regression this pins.
func TestFlagSurface(t *testing.T) {
	url := closedPortURL(t)
	tests := []struct {
		name string
		args []string
	}{
		{"config", []string{"-config", filepath.Join(t.TempDir(), "nope.toml")}},
		{"transport", []string{"-transport", "stdio"}},
		{"host", []string{"-host", "127.0.0.1"}},
		{"port", []string{"-port", "9900"}},
		{"log-level", []string{"-log-level", "info"}},
		{"log-format", []string{"-log-format", "text"}},
		{"debug", []string{"-debug"}},
		{"version", []string{"-version"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runChild(t, map[string]string{"OPENSEARCH_URL": url}, "", tc.args...)
			if code == 2 && strings.Contains(errOut, "not defined") {
				t.Errorf("flag %s did not parse: %q", tc.name, errOut)
			}
		})
	}
}

// TestLegacyKeyAcceptedServerStarts pins spec Decision 4: discovery is dead,
// but the key stays accepted and the server starts.
func TestLegacyKeyAcceptedServerStarts(t *testing.T) {
	code, out, _ := runChild(t, map[string]string{
		"OPENSEARCH_URL":            closedPortURL(t),
		"OPENSEARCH_DISCOVER_NODES": "true",
	}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n")
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	if !strings.Contains(out, `"tools"`) {
		t.Errorf("stdout = %q; want the tools/list frame", out)
	}
}

// TestShutdownBySignalExitsZero pins the shutdown contract end to end: a child
// serving http, sent SIGTERM, must exit 0 (the normal shutdown path), not 1.
func TestShutdownBySignalExitsZero(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split: %v", err)
	}

	cmd := exec.Command(binPath, "-transport", "http", "-host", "127.0.0.1", "-port", port)
	cmd.Env = append(hermeticEnv(), "OPENSEARCH_URL="+closedPortURL(t))
	cmd.Stdin = strings.NewReader("")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	// Wait for readiness, then signal. The loop must record whether readiness
	// was ever reached: signalling a server that never became ready would let
	// the test pass on the shutdown path alone, without proving the server
	// served.
	ready := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/health/readiness")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("server never became ready:\n%s", stderr.String())
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Errorf("exit code = %d; want 0 (normal shutdown)\nstderr: %s", exit.ExitCode(), stderr.String())
		} else {
			t.Fatalf("wait: %v", err)
		}
	}
}

// TestHelpPrintsUsageAndExitsZero pins spec Decision 7: usage output is plain,
// flag.PrintDefaults format, on stdout, exit 0. The legacy flags must not leak
// into it (they are registered but hidden by output ownership).
func TestHelpPrintsUsageAndExitsZero(t *testing.T) {
	code, out, _ := runChild(t, nil, "", "-h")
	if code != 0 {
		t.Errorf("exit code = %d; want 0", code)
	}
	if !strings.Contains(out, "-transport") {
		t.Errorf("usage does not name -transport:\n%s", out)
	}
	if strings.Contains(out, "mode") {
		t.Errorf("usage leaks the legacy mode flag:\n%s", out)
	}
}

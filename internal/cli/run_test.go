package cli

import (
	"encoding/json"
	"errors"
	"fmt"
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

	"github.com/spf13/cobra"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
)

// writeConfig puts a TOML document in the test's temp dir and returns its path.
// A real file is used rather than a fake loader because the config chain is
// exactly "Defaults, then the file --config names" — stubbing Load would leave
// the only interesting seam untested.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

// buildCommand builds the root command from args, the way Run does before
// loadConfig runs. ParseFlags is the seam: parse only, never RunE, so a
// missing --config file reaches the caller's assertion instead of running
// the whole server flow. Single-dash forms become pflag shorthands, so
// tests use the long form.
func buildCommand(t *testing.T, args []string) *cobra.Command {
	t.Helper()
	cmd := newRootCommand()
	if err := cmd.ParseFlags(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return cmd
}

// parseFlags builds the command, runs it, and loads the config it was
// handed: the chain "parse --config, then resolve it" the production code
// uses.
func parseFlags(t *testing.T, args []string) (config.Config, error) {
	t.Helper()
	cmd := buildCommand(t, args)
	return loadConfig(cmd)
}

// TestLoadConfigFileOverDefaults is the central contract in one place: the TOML
// file --config names is the configuration, keys it lists land in Config, and
// keys it does not mention keep their documented defaults.
func TestLoadConfigFileOverDefaults(t *testing.T) {
	tests := []struct {
		name string
		file string
		want func(t *testing.T, cfg configSnapshot)
	}{
		{
			name: "every listed key lands",
			file: `
[server]
transport  = "http"
host       = "0.0.0.0"
port       = 9100
log_level  = "warn"
log_format = "json"

[opensearch]
url = ["https://file-node:9200"]
`,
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
			// The documented workflow: a file lists only what differs, and every
			// default it does not mention survives the decode.
			name: "unlisted keys keep the defaults",
			file: `
[opensearch]
url = ["https://file-node:9200"]
`,
			want: func(t *testing.T, cfg configSnapshot) {
				if cfg.transport != "stdio" || cfg.host != "127.0.0.1" || cfg.port != 9900 {
					t.Errorf("cfg = %+v; want the defaults", cfg)
				}
				if cfg.logLevel != "info" || cfg.logFormat != "text" {
					t.Errorf("log = %q/%q; want info/text from the defaults", cfg.logLevel, cfg.logFormat)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseFlags(t, []string{"--config", writeConfig(t, tc.file)})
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

// TestLoadConfigDefaultsWithoutFile pins the base layer: with no file, the
// answer is Defaults().
func TestLoadConfigDefaultsWithoutFile(t *testing.T) {
	cfg, err := parseFlags(t, nil)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Server.Transport != "stdio" || cfg.Server.Port != 9900 {
		t.Errorf("cfg = %+v; want the defaults", cfg.Server)
	}
}

// TestLoadConfigMissingFileExitsTwo keeps a typo in -config from silently
// starting on defaults: the error must be a plain error (Run maps it to 2),
// not a silent fall back.
func TestLoadConfigMissingFileExitsTwo(t *testing.T) {
	if _, err := parseFlags(t, []string{"--config", filepath.Join(t.TempDir(), "nope.toml")}); err == nil {
		t.Fatal("loadConfig accepted a missing file")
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
	//nolint:errcheck // best-effort temp-dir cleanup right before os.Exit
	os.RemoveAll(dir)
	os.Exit(code)
}

// runChild runs the binary with args, env and stdin; returns exit code,
// stdout, stderr. The child's environment is the parent's minus every
// OPENSEARCH_*/MCP_* variable, plus the test's explicit env: the stripping is
// vestigial (env no longer configures anything) but kept so the child gets an
// explicit environment and a developer machine's exports stay out of every
// test.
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
// removed. Env no longer configures the server, so the stripping is a no-op in
// practice; it stays so a test's outcome never depends on the machine.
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
	code, out, _ := runChild(t, nil, "", "--version")
	if code != 0 {
		t.Errorf("exit code = %d; want 0", code)
	}
	want := "mcp-opensearch " + buildinfo.Version + " (" + runtime.Version() + ")\n"
	if out != want {
		t.Errorf("stdout = %q; want %q", out, want)
	}
}

// TestVersionWinsOverConfig pins the maintainer clarification: --version
// short-circuits BEFORE the config is read, so it prints and exits 0 even when
// --config names a file that does not exist. Config errors must not appear.
func TestVersionWinsOverConfig(t *testing.T) {
	code, out, errOut := runChild(t, nil, "", "--version", "--config", "/nonexistent.toml")
	if code != 0 {
		t.Errorf("exit code = %d; want 0 (--version must not touch config)", code)
	}
	if !strings.Contains(out, "mcp-opensearch") {
		t.Errorf("stdout = %q; want the version line", out)
	}
	if errOut != "" {
		t.Errorf("stderr = %q; want empty (--version short-circuits before config load)", errOut)
	}
}

// TestShortVersionFlagAccepted pins the maintainer ruling: cobra's default
// -v shorthand stays valid alongside --version.
func TestShortVersionFlagAccepted(t *testing.T) {
	code, out, _ := runChild(t, nil, "", "-v")
	if code != 0 {
		t.Errorf("exit code = %d; want 0", code)
	}
	if !strings.Contains(out, "mcp-opensearch") {
		t.Errorf("stdout = %q; want the version line", out)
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

// TestEnvNoLongerRead pins the maintainer ruling: env dies entirely. A URL in
// the environment configures nothing — Validate's error is the only migration
// signal.
func TestEnvNoLongerRead(t *testing.T) {
	code, _, errOut := runChild(t, map[string]string{"OPENSEARCH_URL": closedPortURL(t)},
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n")
	if code != 2 {
		t.Errorf("exit code = %d; want 2 (env must not configure the server)", code)
	}
	if !strings.Contains(errOut, "opensearch.url is required") {
		t.Errorf("stderr = %q; want the Validate error naming opensearch.url", errOut)
	}
}

// TestRemovedFlagsRejected pins the reduced flag surface: flags beyond
// --config/--version are rejected by pflag, the flag engine cobra uses.
func TestRemovedFlagsRejected(t *testing.T) {
	code, _, errOut := runChild(t, nil,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n", "--transport", "stdio")
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if !strings.Contains(errOut, "unknown flag: --transport") {
		t.Errorf("stderr = %q; want pflag's rejection of --transport", errOut)
	}
}

// TestInvalidLogLevelExitsTwo pins that an unknown log_level fails at startup
// with a message naming the setting: the logger falls back to info inside
// logging.New, so validation is what reports it.
func TestInvalidLogLevelExitsTwo(t *testing.T) {
	path := writeConfig(t, `
[server]
log_level = "verbose"
`)
	code, _, errOut := runChild(t, nil, "", "--config", path)
	if code != 2 {
		t.Errorf("exit code = %d; want 2", code)
	}
	if !strings.Contains(errOut, "log_level") {
		t.Errorf("stderr = %q; want it to name log_level", errOut)
	}
}

// TestLogLevelErrorSilencesInfoLogs pins that the log_level from the config
// file governs what the process logs: the info-level config_loaded record is
// emitted at the default level and silenced when the level is error.
func TestLogLevelErrorSilencesInfoLogs(t *testing.T) {
	// Positive control first: at the default level the record is there, so the
	// silenced check below cannot pass on a logger that never writes.
	code, _, errOut := runChild(t, nil, "", "--config", writeConfig(t, `
[opensearch]
url = ["https://localhost:9200"]
`))
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	if !strings.Contains(errOut, "configuration loaded") {
		t.Errorf("stderr = %q; want the info-level config_loaded record", errOut)
	}

	code, _, errOut = runChild(t, nil, "", "--config", writeConfig(t, `
[server]
log_level = "error"

[opensearch]
url = ["https://localhost:9200"]
`))
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	if strings.Contains(errOut, "configuration loaded") {
		t.Errorf("stderr = %q; log_level error must silence the info record", errOut)
	}
}

func TestClientConstructionFailure(t *testing.T) {
	path := writeConfig(t, fmt.Sprintf(`
[opensearch]
url = ["https://localhost:9200"]
ca_cert_path = %q
`, filepath.Join(t.TempDir(), "missing.pem")))
	code, out, errOut := runChild(t, nil, "", "--config", path)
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
// (16), so the config enables all four populated categories to pin the full
// 43-tool catalog.
func TestStdioServesToolsList(t *testing.T) {
	path := writeConfig(t, fmt.Sprintf(`
[opensearch]
url = [%q]

[tools]
enabled_categories = ["core_tools", "search_relevance", "agentic_memory", "observability"]
`, closedPortURL(t)))
	code, out, _ := runChild(t, nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n",
		"--config", path)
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

// TestFlagSurface proves every flag still parses: a renamed or dropped flag
// would exit 2 with "unknown flag", which is the regression this pins.
func TestFlagSurface(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"config", []string{"--config", filepath.Join(t.TempDir(), "nope.toml")}},
		{"version", []string{"--version"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runChild(t, nil, "", tc.args...)
			if code == 2 && strings.Contains(errOut, "unknown flag") {
				t.Errorf("flag %s did not parse: %q", tc.name, errOut)
			}
		})
	}
}

// TestLegacyKeyAcceptedServerStarts pins that discover_nodes_on_start is
// accepted and the server starts, even against an unreachable cluster.
func TestLegacyKeyAcceptedServerStarts(t *testing.T) {
	path := writeConfig(t, fmt.Sprintf(`
[opensearch]
url = [%q]
discover_nodes_on_start = true
`, closedPortURL(t)))
	code, out, _ := runChild(t, nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n",
		"--config", path)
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

	path := writeConfig(t, fmt.Sprintf(`
[server]
transport = "http"
host = "127.0.0.1"
port = %s

[opensearch]
url = [%q]
`, port, closedPortURL(t)))

	cmd := exec.Command(binPath, "--config", path)
	cmd.Env = hermeticEnv()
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

// TestHelpPrintsUsageAndExitsZero pins spec Decision 7: usage output is
// cobra's default usage format, on stdout, exit 0. The flags this server does
// not honour must not leak into it.
func TestHelpPrintsUsageAndExitsZero(t *testing.T) {
	code, out, _ := runChild(t, nil, "", "-h")
	if code != 0 {
		t.Errorf("exit code = %d; want 0", code)
	}
	if !strings.Contains(out, "--config") {
		t.Errorf("usage does not name --config:\n%s", out)
	}
	if !strings.Contains(out, "--version") {
		t.Errorf("usage does not name --version:\n%s", out)
	}
	if strings.Contains(out, "transport") {
		t.Errorf("usage leaks a removed flag:\n%s", out)
	}
	if strings.Contains(out, "mode") {
		t.Errorf("usage leaks a removed flag:\n%s", out)
	}
}

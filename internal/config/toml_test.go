package config

import (
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestLoadFullFile(t *testing.T) {
	cfg, err := Load("testdata/full.toml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Server.Transport != "http" || cfg.Server.Port != 9901 {
		t.Errorf("server = %+v", cfg.Server)
	}
	if got := len(cfg.OpenSearch.URL); got != 2 {
		t.Errorf("url has %d entries; want 2", got)
	}
	if cfg.OpenSearch.NoAuth {
		t.Error("no_auth should default to false")
	}
	if cfg.OpenSearch.Timeout != 45*time.Second {
		t.Errorf("timeout = %v; want 45s", cfg.OpenSearch.Timeout)
	}
	if cfg.OpenSearch.QueryTimeout != 10*time.Second {
		t.Errorf("query_timeout = %v; want 10s", cfg.OpenSearch.QueryTimeout)
	}
	if cfg.OpenSearch.MaxResponseSize != 1048576 {
		t.Errorf("max_response_size = %d; want 1048576", cfg.OpenSearch.MaxResponseSize)
	}
	if !cfg.Tools.AllowWrite {
		t.Error("allow_write should be true")
	}
	// The defaults seed a non-nil enabled_categories pointer, so a file that
	// names the key must replace it, not extend it.
	if cfg.Tools.EnabledCategories == nil ||
		!equalSlices(*cfg.Tools.EnabledCategories, []string{"core_tools", "observability"}) {
		t.Errorf("enabled_categories = %v; want the file's value replacing the default",
			cfg.Tools.EnabledCategories)
	}
	if cfg.Tools.Categories["finops"].Tools[1] != indices.ToolNameGetAllocation {
		t.Errorf("finops category = %+v", cfg.Tools.Categories["finops"])
	}
	if v := cfg.Tools.Indices.SearchIndex.MaxSizeLimit; v == nil || *v != 20 {
		t.Errorf("indices.search_index.max_size_limit = %v; want 20", v)
	}
	if cfg.Tools.AgenticMemory.MemoryContainerID != "test-container" {
		t.Errorf("agentic_memory.memory_container_id = %q; want \"test-container\"", cfg.Tools.AgenticMemory.MemoryContainerID)
	}
	if !cfg.OpenSearch.DiscoverNodesOnStart {
		t.Error("discover_nodes_on_start should be true")
	}
	if cfg.OpenSearch.DiscoverNodesInterval != 60*time.Second {
		t.Errorf("discover_nodes_interval = %v; want 60s", cfg.OpenSearch.DiscoverNodesInterval)
	}
	if cfg.OpenSearch.CACertPath != "/certs/ca.crt" {
		t.Errorf("ca_cert_path = %q", cfg.OpenSearch.CACertPath)
	}
	if cfg.OpenSearch.ClientCertPath != "/certs/client.crt" {
		t.Errorf("client_cert_path = %q", cfg.OpenSearch.ClientCertPath)
	}
	if cfg.OpenSearch.ClientKeyPath != "/certs/client.key" {
		t.Errorf("client_key_path = %q", cfg.OpenSearch.ClientKeyPath)
	}
	if !equalSlices(cfg.Tools.DisabledTools, []string{indices.ToolNameGetSegments}) {
		t.Errorf("disabled_tools = %v", cfg.Tools.DisabledTools)
	}
}

// The file is the spec's own example, so a key the spec documents but this
// struct cannot decode must fail here rather than in a user's deployment.
//
// The match is anchored to `key =` at the start of a line, not a substring:
// "port" is inside "transport", "timeout" inside "query_timeout", and
// "enabled_tools" inside "enabled_tools_regex". A substring test passes after
// the fixture loses the line it was supposed to protect.
func TestFullFileCoversEverySpecKey(t *testing.T) {
	raw, err := os.ReadFile("testdata/full.toml")
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	specKeys := []string{
		"transport", "host", "port", "log_level", "log_format", "disable_localhost_protection",
		"url", "discover_nodes_on_start", "discover_nodes_interval", "username", "password", "no_auth", "ssl_verify",
		"ca_cert_path", "client_cert_path", "client_key_path", "timeout", "query_timeout", "max_response_size",
		"enabled_categories", "disabled_categories", "disabled_tools",
		"enabled_tools", "disabled_tools_regex", "enabled_tools_regex",
		"allow_write", "tools",
		"max_size_limit",
		"memory_container_id",
	}
	for _, key := range specKeys {
		// A key appears either as `key = value` or in TOML's dotted form
		// `key.sub = value` (the spec writes args that way). Anchoring at the line
		// start is what makes the check real: "port" is inside "transport".
		pattern := `(?m)^\s*` + regexp.QuoteMeta(key) + `(\.[\w-]+)*\s*=`
		if !regexp.MustCompile(pattern).Match(raw) {
			t.Errorf("testdata/full.toml has no %q assignment", key)
		}
	}
}

func TestLoadEmptyPathGivesDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Transport != "stdio" || cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 9900 {
		t.Errorf("server defaults = %+v", cfg.Server)
	}
	// The timeouts and the log settings are the defaults a user never sees in a
	// file, so nothing else in the suite would notice them changing.
	if cfg.Server.LogLevel != "info" || cfg.Server.LogFormat != "text" {
		t.Errorf("log defaults = %q/%q; want info/text", cfg.Server.LogLevel, cfg.Server.LogFormat)
	}
	if cfg.OpenSearch.Timeout != 30*time.Second {
		t.Errorf("timeout default = %v; want 30s", cfg.OpenSearch.Timeout)
	}
	if cfg.OpenSearch.SSLVerify != true {
		t.Error("ssl_verify should default to true")
	}
	// The Python server defaults allow_write to true and reads an unset
	// enabled_categories as core_tools, so the pointer must carry that default
	// instead of nil.
	if !cfg.Tools.AllowWrite {
		t.Error("allow_write must default to true")
	}
	if cfg.Tools.EnabledCategories == nil {
		t.Fatal("enabled_categories must default to a pointer naming core_tools")
	}
	if want := []string{"core_tools"}; !equalSlices(*cfg.Tools.EnabledCategories, want) {
		t.Errorf("enabled_categories = %v; want %v", *cfg.Tools.EnabledCategories, want)
	}
}

// TestLoadPartialFileKeepsDefaults pins the documented workflow: "a config file
// only lists what differs from a working server". A file with just [opensearch]
// url must still yield Defaults() for every other field — transport stdio,
// ssl_verify true, timeout 30s. Without this, a partial file silently zeroes
// the defaults (ssl_verify false disables TLS verification with no error).
func TestLoadPartialFileKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial.toml")
	if err := os.WriteFile(path, []byte("[opensearch]\nurl = [\"https://node1:9200\"]\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Transport != "stdio" {
		t.Errorf("transport = %q; want stdio (default survives a partial file)", cfg.Server.Transport)
	}
	if cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 9900 {
		t.Errorf("server = %+v; want the defaults", cfg.Server)
	}
	if cfg.OpenSearch.SSLVerify != true {
		t.Error("ssl_verify must stay true (default); a partial file must not disable TLS verification")
	}
	if cfg.OpenSearch.Timeout != 30*time.Second {
		t.Errorf("timeout = %v; want 30s (default)", cfg.OpenSearch.Timeout)
	}
	if len(cfg.OpenSearch.URL) != 1 || cfg.OpenSearch.URL[0] != "https://node1:9200" {
		t.Errorf("url = %v; want the file's value", cfg.OpenSearch.URL)
	}
}

// TestLoadMissingFileFails keeps the read path honest: a missing --config file
// must be an error, not a silent fall back to defaults, which would start a
// server the user did not configure.
func TestLoadMissingFileFails(t *testing.T) {
	if _, err := Load("testdata/does-not-exist.toml"); err == nil {
		t.Fatal("Load of a missing file returned nil error")
	}
}

// TestLoadSyntaxErrorIsNotAnUnknownKey pins that nameUnknownKeys only fires for
// strict-mode errors: a malformed document must report the syntax, not a
// fabricated "unknown configuration key".
func TestLoadSyntaxErrorIsNotAnUnknownKey(t *testing.T) {
	_, err := Load("testdata/broken.toml")
	if err == nil {
		t.Fatal("expected an error for malformed TOML")
	}
	if strings.Contains(err.Error(), "unknown configuration key") {
		t.Errorf("syntax error was reported as an unknown key: %v", err)
	}
}

func TestUnknownTOMLKeyIsAnError(t *testing.T) {
	_, err := Load("testdata/typo.toml")
	if err == nil {
		t.Fatal("expected error for unknown key max_size_lmit")
	}
	if !strings.Contains(err.Error(), "max_size_lmit") {
		t.Errorf("error must name the offending key, got: %v", err)
	}
}

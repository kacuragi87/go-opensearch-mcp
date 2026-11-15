package config

import (
	"bytes"
	"os"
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
	if time.Duration(cfg.OpenSearch.Timeout) != 45*time.Second {
		t.Errorf("timeout = %v; want 45s", time.Duration(cfg.OpenSearch.Timeout))
	}
	if cfg.OpenSearch.MaxResponseSize != 2048 {
		t.Errorf("max_response_size = %d; want 2048", cfg.OpenSearch.MaxResponseSize)
	}
	if !cfg.Tools.AllowWrite {
		t.Error("allow_write should be true")
	}
	if cfg.Tools.Categories["finops"].Tools[1] != "GetAllocationTool" {
		t.Errorf("finops category = %+v", cfg.Tools.Categories["finops"])
	}
	if v := cfg.Tools.Overrides["SearchIndexTool"].MaxSizeLimit; v == nil || *v != 50 {
		t.Errorf("max_size_limit = %v; want 50", v)
	}
	if cfg.Tools.Overrides["SearchIndexTool"].Args != nil {
		t.Errorf("override without args must keep nil args, got %v",
			cfg.Tools.Overrides["SearchIndexTool"].Args)
	}
	if !cfg.OpenSearch.DiscoverNodes {
		t.Error("discover_nodes should be true")
	}
	if cfg.OpenSearch.CACertPath != "/certs/ca.crt" {
		t.Errorf("ca_cert_path = %q", cfg.OpenSearch.CACertPath)
	}
	if time.Duration(cfg.OpenSearch.QueryTimeout) != 12*time.Second {
		t.Errorf("query_timeout = %v", time.Duration(cfg.OpenSearch.QueryTimeout))
	}
	if time.Duration(cfg.OpenSearch.VersionProbeTimeout) != 3*time.Second {
		t.Errorf("version_probe_timeout = %v", time.Duration(cfg.OpenSearch.VersionProbeTimeout))
	}
	if cfg.Metrics.ListenAddr != "127.0.0.1:9090" {
		t.Errorf("listen_addr = %q", cfg.Metrics.ListenAddr)
	}
	if !equalSlices(cfg.Tools.DisabledTools, []string{"GetSegmentsTool"}) {
		t.Errorf("disabled_tools = %v", cfg.Tools.DisabledTools)
	}
}

// The file is the spec's own example, so a key the spec documents but this
// struct cannot decode must fail here rather than in a user's deployment.
func TestFullFileCoversEverySpecKey(t *testing.T) {
	raw, err := os.ReadFile("testdata/full.toml")
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	specKeys := []string{
		"transport", "host", "port", "log_level", "log_format", "listen_addr",
		"url", "discover_nodes", "username", "password", "no_auth", "ssl_verify",
		"ca_cert_path", "client_cert_path", "client_key_path", "timeout",
		"query_timeout", "max_response_size", "version_probe_timeout",
		"enabled_categories", "disabled_categories", "disabled_tools",
		"enabled_tools", "disabled_tools_regex", "enabled_tools_regex",
		"allow_write", "tools", "display_name", "description", "args",
		"max_size_limit",
	}
	for _, key := range specKeys {
		if !bytes.Contains(raw, []byte(key)) {
			t.Errorf("testdata/full.toml is missing the spec key %q", key)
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
	if cfg.OpenSearch.MaxResponseSize != 10*1024*1024 {
		t.Errorf("max_response_size = %d; want 10 MB", cfg.OpenSearch.MaxResponseSize)
	}
	if cfg.OpenSearch.SSLVerify != true {
		t.Error("ssl_verify should default to true")
	}
	if cfg.Tools.EnabledCategories != nil {
		t.Error("enabled_categories must be nil (unset), not empty")
	}
	if cfg.Tools.AllowWrite {
		t.Error("allow_write must default to false")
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

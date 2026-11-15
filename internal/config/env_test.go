package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestApplyEnvOverridesScalars(t *testing.T) {
	cfg := Defaults()
	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_URL":                  "https://a:9200, https://b:9200",
		"OPENSEARCH_USERNAME":             "admin",
		"OPENSEARCH_NO_AUTH":              "true",
		"OPENSEARCH_SSL_VERIFY":           "false",
		"OPENSEARCH_TIMEOUT":              "45s",
		"OPENSEARCH_MAX_RESPONSE_SIZE":    "2048",
		"OPENSEARCH_SETTINGS_ALLOW_WRITE": "true",
		"MCP_TRANSPORT":                   "http",
		"MCP_PORT":                        "9999",
		"MCP_METRICS_LISTEN_ADDR":         "127.0.0.1:9091",
	}))

	if want := []string{"https://a:9200", "https://b:9200"}; !equalSlices(cfg.OpenSearch.URL, want) {
		t.Errorf("url = %v; want %v", cfg.OpenSearch.URL, want)
	}
	if !cfg.OpenSearch.NoAuth || cfg.OpenSearch.SSLVerify {
		t.Errorf("bools not applied: %+v", cfg.OpenSearch)
	}
	if time.Duration(cfg.OpenSearch.Timeout) != 45*time.Second {
		t.Errorf("timeout = %v", time.Duration(cfg.OpenSearch.Timeout))
	}
	if cfg.OpenSearch.MaxResponseSize != 2048 {
		t.Errorf("max_response_size = %d", cfg.OpenSearch.MaxResponseSize)
	}
	if !cfg.Tools.AllowWrite {
		t.Error("allow_write not applied")
	}
	if cfg.Server.Transport != "http" || cfg.Server.Port != 9999 {
		t.Errorf("server = %+v", cfg.Server)
	}
	if cfg.Metrics.ListenAddr != "127.0.0.1:9091" {
		t.Errorf("listen_addr = %q", cfg.Metrics.ListenAddr)
	}
}

func TestApplyEnvListReplacesFileList(t *testing.T) {
	cfg := Defaults()
	tools := []string{"MonitoringOnlyTool"}
	cfg.Tools.EnabledCategories = &tools

	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_ENABLED_CATEGORIES": "core_tools,observability",
	}))

	want := []string{"core_tools", "observability"}
	if cfg.Tools.EnabledCategories == nil || !equalSlices(*cfg.Tools.EnabledCategories, want) {
		t.Errorf("enabled_categories = %v; want %v (replace, not append)", cfg.Tools.EnabledCategories, want)
	}
}

func TestApplyEnvSetButEmptyMeansEmptyList(t *testing.T) {
	cfg := Defaults()
	tools := []string{"core_tools"}
	cfg.Tools.EnabledCategories = &tools

	ApplyEnv(&cfg, lookupFrom(map[string]string{"OPENSEARCH_ENABLED_CATEGORIES": ""}))

	if cfg.Tools.EnabledCategories == nil {
		t.Fatal("enabled_categories is nil; want empty non-nil slice")
	}
	if len(*cfg.Tools.EnabledCategories) != 0 {
		t.Errorf("enabled_categories = %v; want empty", *cfg.Tools.EnabledCategories)
	}
}

func TestApplyEnvUnsetKeepsValue(t *testing.T) {
	cfg := Defaults()
	cfg.Server.Port = 1234

	ApplyEnv(&cfg, lookupFrom(nil))

	if cfg.Server.Port != 1234 {
		t.Errorf("port = %d; want 1234", cfg.Server.Port)
	}
}

func TestApplyEnvAllowWriteAliasPrecedence(t *testing.T) {
	cfg := Defaults()
	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_SETTINGS_ALLOW_WRITE": "false",
		"OPENSEARCH_ALLOW_WRITE":          "true",
	}))
	if cfg.Tools.AllowWrite {
		t.Error("OPENSEARCH_SETTINGS_ALLOW_WRITE must win over the alias")
	}
}

func TestApplyEnvCategoriesJSON(t *testing.T) {
	cfg := Defaults()
	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_TOOL_CATEGORIES": `{"finops":["GetIndexStatsTool","GetAllocationTool"]}`,
	}))

	got := cfg.Tools.Categories["finops"].Tools
	if want := []string{"GetIndexStatsTool", "GetAllocationTool"}; !equalSlices(got, want) {
		t.Errorf("finops = %v; want %v", got, want)
	}
}

func TestApplyEnvRemovedKeysWarnOnce(t *testing.T) {
	// unsetEnv clears the ambient OPENSEARCH_MEMORY_* family so this test's exact
	// warning count cannot depend on the machine it runs on; the prefix rule has
	// its own test below.
	clearRemovedPrefixEnv(t)

	cfg := Defaults()
	warnings := ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_MODE":       "multi",
		"OPENSEARCH_PROFILE":    "prod",
		"OPENSEARCH_AWS_REGION": "us-east-1",
	}))

	if len(warnings) != 3 {
		t.Fatalf("got %d warnings; want 3: %v", len(warnings), warnings)
	}
}

// clearRemovedPrefixEnv keeps the warning-count assertions hermetic: the prefix
// family is read from the real environment, so a developer machine that exports
// OPENSEARCH_MEMORY_* must not change what these tests see.
func clearRemovedPrefixEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, envRemovedPrefix) {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
		t.Cleanup(func() { _ = os.Setenv(name, value) })
	}
}

func TestApplyEnvInvalidValueIsAnError(t *testing.T) {
	cfg := Defaults()
	_, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{"MCP_PORT": "not-a-number"}))
	if err == nil {
		t.Fatal("expected error for invalid port")
	}
}

func TestApplyEnvStrictErrorNamesVariable(t *testing.T) {
	cfg := Defaults()
	_, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{"MCP_PORT": "not-a-number"}))
	if err == nil {
		t.Fatal("expected error for invalid port")
	}
	if !strings.Contains(err.Error(), "MCP_PORT") {
		t.Errorf("error %q does not name MCP_PORT", err)
	}
	if cfg.Server.Port != Defaults().Server.Port {
		t.Errorf("port = %d; a rejected value must leave the default in place", cfg.Server.Port)
	}
}

func TestApplyEnvFoldsParseErrorIntoWarning(t *testing.T) {
	cfg := Defaults()
	warnings := ApplyEnv(&cfg, lookupFrom(map[string]string{"MCP_PORT": "not-a-number"}))

	if len(warnings) != 1 {
		t.Fatalf("got %d warnings; want 1: %v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0], "MCP_PORT") {
		t.Errorf("warning %q does not name MCP_PORT", warnings[0])
	}
}

func TestApplyEnvRemovedMemoryPrefixWarns(t *testing.T) {
	environ := []string{
		"OPENSEARCH_MEMORY_BACKEND=redis",
		"OPENSEARCH_URL=https://a:9200",
		// Named explicitly and matched by the prefix: one warning, not two.
		"OPENSEARCH_MEMORY_CACHE=1",
	}

	keys := removedPrefixKeys(environ, map[string]bool{"OPENSEARCH_MEMORY_CACHE": true})
	if want := []string{"OPENSEARCH_MEMORY_BACKEND"}; !equalSlices(keys, want) {
		t.Errorf("prefix keys = %v; want %v", keys, want)
	}
}

func TestApplyEnvRemovedMemoryPrefixFromRealEnvironment(t *testing.T) {
	clearRemovedPrefixEnv(t)
	t.Setenv("OPENSEARCH_MEMORY_BACKEND", "redis")

	cfg := Defaults()
	warnings := ApplyEnv(&cfg, lookupFrom(nil))

	if len(warnings) != 1 {
		t.Fatalf("got %d warnings; want 1: %v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0], "OPENSEARCH_MEMORY_BACKEND") {
		t.Errorf("warning %q does not name the variable", warnings[0])
	}
}

func TestApplyEnvCategoriesJSONReplacesWholeMap(t *testing.T) {
	cfg := Defaults()
	cfg.Tools.Categories = map[string]Category{"old": {Tools: []string{"StaleTool"}}}

	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_TOOL_CATEGORIES": `{"finops":["GetIndexStatsTool"]}`,
	}))

	if _, ok := cfg.Tools.Categories["old"]; ok {
		t.Errorf("categories = %v; env must replace the map, not merge into it", cfg.Tools.Categories)
	}
	if !equalSlices(cfg.Tools.Categories["finops"].Tools, []string{"GetIndexStatsTool"}) {
		t.Errorf("finops = %v", cfg.Tools.Categories["finops"])
	}
}

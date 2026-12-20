package config

import (
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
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
	}))

	if want := []string{"https://a:9200", "https://b:9200"}; !equalSlices(cfg.OpenSearch.URL, want) {
		t.Errorf("url = %v; want %v", cfg.OpenSearch.URL, want)
	}
	if !cfg.OpenSearch.NoAuth || cfg.OpenSearch.SSLVerify {
		t.Errorf("bools not applied: %+v", cfg.OpenSearch)
	}
	if cfg.OpenSearch.Timeout != 45*time.Second {
		t.Errorf("timeout = %v", cfg.OpenSearch.Timeout)
	}
	if !cfg.Tools.AllowWrite {
		t.Error("allow_write not applied")
	}
	if cfg.Server.Transport != "http" || cfg.Server.Port != 9999 {
		t.Errorf("server = %+v", cfg.Server)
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

// TestApplyEnvAllowWriteAliasAlone proves the alias is a working name and not
// just a string in the table: the precedence test above sets both, so deleting
// alias support entirely would leave it green. The spec mandates the short form
// so a Python-era manifest keeps working.
func TestApplyEnvAllowWriteAliasAlone(t *testing.T) {
	cfg := Defaults()
	if _, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_ALLOW_WRITE": "true",
	})); err != nil {
		t.Fatalf("ApplyEnvStrict: %v", err)
	}
	if !cfg.Tools.AllowWrite {
		t.Error("OPENSEARCH_ALLOW_WRITE=true did not enable writes")
	}

	// And the negative direction, so an alias hard-wired to true cannot pass.
	cfg = Defaults()
	cfg.Tools.AllowWrite = true
	if _, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_ALLOW_WRITE": "false",
	})); err != nil {
		t.Fatalf("ApplyEnvStrict: %v", err)
	}
	if cfg.Tools.AllowWrite {
		t.Error("OPENSEARCH_ALLOW_WRITE=false did not disable writes")
	}
}

func TestApplyEnvCategoriesJSON(t *testing.T) {
	cfg := Defaults()
	ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_TOOL_CATEGORIES": `{"finops":["GetIndexStatsTool","GetAllocationTool"]}`,
	}))

	got := cfg.Tools.Categories["finops"].Tools
	if want := []string{indices.ToolNameGetIndexStats, indices.ToolNameGetAllocation}; !equalSlices(got, want) {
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
		// Was once a removed key ("write policy is global"); now the applied
		// allow_write_categories binding. A migrated manifest must get its
		// value applied, not a warning telling it to delete the line.
		"OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES": "finops",
	}))

	if len(warnings) != 3 {
		t.Fatalf("got %d warnings; want 3: %v", len(warnings), warnings)
	}
	for _, w := range warnings {
		if strings.Contains(w, "OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES") {
			t.Errorf("OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES is applied now; it must not warn: %v", warnings)
		}
	}
	if want := []string{"finops"}; !equalSlices(cfg.Tools.AllowWriteCategories, want) {
		t.Errorf("allow_write_categories = %v; want %v", cfg.Tools.AllowWriteCategories, want)
	}
	// The count alone would still pass if a warning lost the key's name, so pin
	// that the remaining warnings name the setting the user has to delete.
	var named bool
	for _, w := range warnings {
		if strings.Contains(w, "OPENSEARCH_MODE") {
			named = true
			break
		}
	}
	if !named {
		t.Errorf("no warning names OPENSEARCH_MODE: %v", warnings)
	}
}

// TestApplyEnvToolCategoriesSetButEmptyIsANoOp pins the difference between "the
// user did not really set this" and "the user set it to nothing". `-e VAR` in
// Compose and an empty valueFrom in Kubernetes both produce an empty value, and
// Python guarded the same read with `if tool_categories:`. Treating it as
// "replace the file's map with nothing" would delete categories defined in the
// file and leave an enabled_categories entry pointing at a category that no
// longer exists — a silent tool-set change.
//
// The seed matters: from Defaults() the map is nil, so an assertion on the zero
// value cannot tell "left alone" from "wiped".
func TestApplyEnvToolCategoriesSetButEmptyIsANoOp(t *testing.T) {
	for _, raw := range []string{"", " ", "\n"} {
		cfg := Defaults()
		cfg.Tools.Categories = map[string]tools.Category{
			"finops": {Tools: []string{indices.ToolNameGetAllocation}},
		}
		enabled := []string{"finops"}
		cfg.Tools.EnabledCategories = &enabled

		if _, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
			"OPENSEARCH_TOOL_CATEGORIES": raw,
		})); err != nil {
			t.Fatalf("OPENSEARCH_TOOL_CATEGORIES=%q returned %v; want no error", raw, err)
		}
		if got := cfg.Tools.Categories["finops"].Tools; !equalSlices(got, []string{indices.ToolNameGetAllocation}) {
			t.Errorf("OPENSEARCH_TOOL_CATEGORIES=%q wiped the file's categories: %v", raw, cfg.Tools.Categories)
		}
		if cfg.Tools.EnabledCategories == nil || !equalSlices(*cfg.Tools.EnabledCategories, enabled) {
			t.Errorf("OPENSEARCH_TOOL_CATEGORIES=%q changed enabled_categories to %v",
				raw, cfg.Tools.EnabledCategories)
		}
	}
}

// TestApplyEnvToolCategoriesEmptyJSONObjectMeansNone is the other side of the
// same coin: `{}` is a real value the user spelled out, so it does mean "no
// categories" and must replace the file's map. Without this, a lazy fix for the
// no-op above (skipping every empty-ish input) would pass.
func TestApplyEnvToolCategoriesEmptyJSONObjectMeansNone(t *testing.T) {
	cfg := Defaults()
	cfg.Tools.Categories = map[string]tools.Category{
		"finops": {Tools: []string{indices.ToolNameGetAllocation}},
	}

	if _, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_TOOL_CATEGORIES": "{}",
	})); err != nil {
		t.Fatalf("ApplyEnvStrict: %v", err)
	}
	if len(cfg.Tools.Categories) != 0 {
		t.Errorf("categories = %v; want {} to replace the file's map", cfg.Tools.Categories)
	}
}

// TestApplyEnvMalformedToolCategoriesStillFails keeps the leniency from swallowing
// a real mistake: only a whitespace-only value is "none".
func TestApplyEnvMalformedToolCategoriesStillFails(t *testing.T) {
	cfg := Defaults()
	if _, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_TOOL_CATEGORIES": `{"finops":`,
	})); err == nil {
		t.Fatal("truncated JSON returned no error")
	}
}

// TestEnvBindingsTargetFields is the table-level guard. A binding whose apply
// function writes the wrong field is a silent misconfiguration: the value is
// accepted, nothing errors, and the setting simply does not take effect. The
// cert/key pair is the sharpest case, because both are strings on the same
// struct and swapping them breaks mTLS without failing any other test.
func TestEnvBindingsTargetFields(t *testing.T) {
	all := map[string]string{
		"OPENSEARCH_URL":                             "https://a:9200,https://b:9200",
		"OPENSEARCH_USERNAME":                        "admin",
		"OPENSEARCH_PASSWORD":                        "s3cret",
		"OPENSEARCH_NO_AUTH":                         "true",
		"OPENSEARCH_SSL_VERIFY":                      "false",
		"OPENSEARCH_CA_CERT_PATH":                    "/ca.crt",
		"OPENSEARCH_TIMEOUT":                         "11s",
		"OPENSEARCH_MEMORY_CONTAINER_ID":             "abc",
		"OPENSEARCH_SETTINGS_ALLOW_WRITE":            "true",
		"OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES": "finops, search_relevance",
		"OPENSEARCH_ENABLED_TOOLS":                   indices.ToolNameListIndex,
		"OPENSEARCH_DISABLED_TOOLS":                  "DeleteIndexTool",
		"OPENSEARCH_ENABLED_TOOLS_REGEX":             "^Get",
		"OPENSEARCH_DISABLED_TOOLS_REGEX":            "^Delete",
		"OPENSEARCH_ENABLED_CATEGORIES":              "core_tools",
		"OPENSEARCH_DISABLED_CATEGORIES":             "monitoring",
		"OPENSEARCH_TOOL_CATEGORIES":                 `{"finops":["GetAllocationTool"]}`,
		"OPENSEARCH_DISCOVER_NODES":                  "true",
		"MCP_TRANSPORT":                              "http",
		"MCP_HOST":                                   "0.0.0.0",
		"MCP_PORT":                                   "1234",
		"MCP_LOG_LEVEL":                              "warn",
		"MCP_LOG_FORMAT":                             "json",
	}

	cfg := Defaults()
	if _, err := ApplyEnvStrict(&cfg, lookupFrom(all)); err != nil {
		t.Fatalf("ApplyEnvStrict: %v", err)
	}

	checks := []struct {
		field string
		got   any
		want  any
	}{
		{"url", cfg.OpenSearch.URL, []string{"https://a:9200", "https://b:9200"}},
		{"username", cfg.OpenSearch.Username, "admin"},
		{"password", cfg.OpenSearch.Password, "s3cret"},
		{"no_auth", cfg.OpenSearch.NoAuth, true},
		{"ssl_verify", cfg.OpenSearch.SSLVerify, false},
		{"ca_cert_path", cfg.OpenSearch.CACertPath, "/ca.crt"},
		{"timeout", cfg.OpenSearch.Timeout, 11 * time.Second},
		{"agentic_memory.memory_container_id", cfg.Tools.AgenticMemory.MemoryContainerID, "abc"},
		{"allow_write", cfg.Tools.AllowWrite, true},
		{"allow_write_categories", cfg.Tools.AllowWriteCategories, []string{"finops", "search_relevance"}},
		{"enabled_tools", cfg.Tools.EnabledTools, []string{indices.ToolNameListIndex}},
		{"disabled_tools", cfg.Tools.DisabledTools, []string{"DeleteIndexTool"}},
		{"enabled_tools_regex", cfg.Tools.EnabledToolsRegex, []string{"^Get"}},
		{"disabled_tools_regex", cfg.Tools.DisabledToolsRegex, []string{"^Delete"}},
		{"disabled_categories", cfg.Tools.DisabledCategories, []string{"monitoring"}},
		{"discover_nodes", cfg.OpenSearch.DiscoverNodes, true},
		{"transport", cfg.Server.Transport, "http"},
		{"host", cfg.Server.Host, "0.0.0.0"},
		{"port", cfg.Server.Port, 1234},
		{"log_level", cfg.Server.LogLevel, "warn"},
		{"log_format", cfg.Server.LogFormat, "json"},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v; want %v", c.field, c.got, c.want)
		}
	}

	if cfg.Tools.EnabledCategories == nil {
		t.Fatal("enabled_categories is nil")
	}
	if want := []string{"core_tools"}; !equalSlices(*cfg.Tools.EnabledCategories, want) {
		t.Errorf("enabled_categories = %v; want %v", *cfg.Tools.EnabledCategories, want)
	}
	if !equalSlices(cfg.Tools.Categories["finops"].Tools, []string{"GetAllocationTool"}) {
		t.Errorf("categories[finops] = %v", cfg.Tools.Categories["finops"])
	}
}

// TestEnvBindingNamesAreExactlyTheSpecSet pins the negative half of the spec's
// prefix rule: the Python server had no OPENSEARCH_-prefixed transport, host,
// port or log names, so inventing them would look like a compatibility contract
// that does not exist.
func TestEnvBindingNamesAreExactlyTheSpecSet(t *testing.T) {
	var got []string
	for _, b := range envBindings() {
		got = append(got, b.key)
		if b.alias != "" {
			got = append(got, b.alias)
		}
	}
	slices.Sort(got)

	allowed := []string{
		"MCP_HOST", "MCP_LOG_FORMAT", "MCP_LOG_LEVEL", "MCP_METRICS_LISTEN_ADDR",
		"MCP_PORT", "MCP_TRANSPORT",
		"OPENSEARCH_ALLOW_WRITE", "OPENSEARCH_CA_CERT_PATH", "OPENSEARCH_DISABLED_CATEGORIES",
		"OPENSEARCH_DISABLED_TOOLS", "OPENSEARCH_DISABLED_TOOLS_REGEX",
		"OPENSEARCH_DISCOVER_NODES", "OPENSEARCH_ENABLED_CATEGORIES",
		"OPENSEARCH_ENABLED_TOOLS", "OPENSEARCH_ENABLED_TOOLS_REGEX",
		"OPENSEARCH_NO_AUTH", "OPENSEARCH_PASSWORD", "OPENSEARCH_SETTINGS_ALLOW_WRITE",
		"OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES", "OPENSEARCH_SSL_VERIFY",
		"OPENSEARCH_TIMEOUT", "OPENSEARCH_TOOL_CATEGORIES", "OPENSEARCH_URL",
		"OPENSEARCH_USERNAME", "OPENSEARCH_LOG_RESPONSE_BODY",
		"OPENSEARCH_MEMORY_CONTAINER_ID",
		"OPENSEARCH_AWS_ACCESS_KEY_ID", "OPENSEARCH_AWS_REGION",
		"OPENSEARCH_AWS_SECRET_ACCESS_KEY", "OPENSEARCH_AWS_SESSION_TOKEN",
		"OPENSEARCH_ALLOW_AMBIENT_AWS_FALLBACK", "OPENSEARCH_DYNAMIC_CONNECTION",
		"OPENSEARCH_HEADER_AUTH", "OPENSEARCH_MODE", "OPENSEARCH_PROFILE",
		"OPENSEARCH_SERVERLESS", "OPENSEARCH_SSRF_GUARD",
	}
	slices.Sort(allowed)

	if !equalSlices(got, allowed) {
		t.Errorf("binding names = %v;\nwant %v", got, allowed)
	}

	for _, forbidden := range []string{
		"OPENSEARCH_HOST", "OPENSEARCH_PORT", "OPENSEARCH_TRANSPORT",
		"OPENSEARCH_LOG_LEVEL", "OPENSEARCH_LOG_FORMAT",
	} {
		if slices.Contains(got, forbidden) {
			t.Errorf("%s must not exist: Python exposed it as a flag only", forbidden)
		}
	}
}

// TestEnvBindingsInvariant keeps the table from panicking at startup: an entry
// with neither remove nor apply would nil-deref in applyAll, and an entry with
// both would silently decide the outcome by field order.
func TestEnvBindingsInvariant(t *testing.T) {
	for _, b := range envBindings() {
		if b.key == "" {
			t.Error("a binding has no key")
		}
		switch {
		case b.remove && b.apply != nil:
			t.Errorf("%s sets both remove and apply", b.key)
		case !b.remove && b.apply == nil:
			t.Errorf("%s sets neither remove nor apply", b.key)
		}
	}
}

// TestApplyEnvStopsAtFirstError pins the documented fail-fast rule: a later,
// valid key must not be applied once an earlier one was rejected, because the
// resulting config would be half new and half old. MCP_LOG_LEVEL sits after
// MCP_PORT in the binding table, which is what makes the assertion meaningful.
func TestApplyEnvStopsAtFirstError(t *testing.T) {
	cfg := Defaults()
	_, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{
		"MCP_PORT":      "not-a-number",
		"MCP_LOG_LEVEL": "warn",
	}))
	if err == nil {
		t.Fatal("expected an error for the invalid port")
	}
	if cfg.Server.LogLevel != "info" {
		t.Errorf("log_level = %q; a key after the rejected one was applied; the pass must stop",
			cfg.Server.LogLevel)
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

// TestApplyEnvDurationErrorIsReadable pins the message a user sees for the most
// likely migration mistake: a bare number from a Python manifest. Python read
// OPENSEARCH_TIMEOUT as seconds, so "30" is exactly what such a manifest holds.
func TestApplyEnvDurationErrorIsReadable(t *testing.T) {
	cfg := Defaults()
	_, err := ApplyEnvStrict(&cfg, lookupFrom(map[string]string{"OPENSEARCH_TIMEOUT": "30"}))
	if err == nil {
		t.Fatal("expected an error for a bare number")
	}
	msg := err.Error()
	if !strings.Contains(msg, "OPENSEARCH_TIMEOUT") {
		t.Errorf("error %q does not name the variable", msg)
	}
	if !strings.Contains(msg, "30s") {
		t.Errorf("error %q does not show the expected form, e.g. 30s", msg)
	}
	if strings.Count(msg, "invalid") > 1 {
		t.Errorf("error %q repeats the word invalid; the wrapper should not re-prefix", msg)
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

// TestApplyEnvMemoryContainerIDApplied pins the promotion of
// OPENSEARCH_MEMORY_CONTAINER_ID from the removed family to a real applied key:
// the value lands in cfg.Tools.AgenticMemory.MemoryContainerID and the family
// rule must NOT warn for a bound key (Review Focus 6). The key is in both seams
// — the lookup map (so the binding loop applies it) and the ambient environment
// (so the prefix scan sees it) — which is what makes the zero-warning assertion
// a real test of the skip rather than a trivial pass.
func TestApplyEnvMemoryContainerIDApplied(t *testing.T) {
	clearRemovedPrefixEnv(t)
	t.Setenv("OPENSEARCH_MEMORY_CONTAINER_ID", "abc")

	cfg := Defaults()
	warnings := ApplyEnv(&cfg, lookupFrom(map[string]string{
		"OPENSEARCH_MEMORY_CONTAINER_ID": "abc",
	}))

	if len(warnings) != 0 {
		t.Fatalf("got %d warnings; want 0 (the key is bound): %v", len(warnings), warnings)
	}
	if cfg.Tools.AgenticMemory.MemoryContainerID != "abc" {
		t.Errorf("memory_container_id = %q; want \"abc\"", cfg.Tools.AgenticMemory.MemoryContainerID)
	}
}

func TestApplyEnvCategoriesJSONReplacesWholeMap(t *testing.T) {
	cfg := Defaults()
	cfg.Tools.Categories = map[string]tools.Category{"old": {Tools: []string{"StaleTool"}}}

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

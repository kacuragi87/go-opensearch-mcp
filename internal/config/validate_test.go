package config

import (
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"strings"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
)

func validConfig() Config {
	cfg := Defaults()
	cfg.OpenSearch.URL = []string{"https://localhost:9200"}
	return cfg
}

func TestValidateAcceptsDefaults(t *testing.T) {
	cfg := validConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRequiresURL(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.URL = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty url")
	}
}

func TestValidateRejectsBadURLScheme(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.URL = []string{"localhost:9200"}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "scheme") {
		t.Fatalf("want scheme error, got %v", err)
	}
}

func TestValidateRejectsUnknownTransport(t *testing.T) {
	cfg := validConfig()
	cfg.Server.Transport = "stream"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for transport \"stream\"")
	}
}

func TestValidateRejectsReservedCategoryOverride(t *testing.T) {
	cfg := validConfig()
	cfg.Tools.Categories = map[string]tools.Category{"core_tools": {Tools: []string{"X"}}}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("want reserved-name error, got %v", err)
	}
}

func TestValidateRejectsReservedAgenticMemoryCategory(t *testing.T) {
	cfg := validConfig()
	cfg.Tools.Categories = map[string]tools.Category{"agentic_memory": {Tools: []string{"X"}}}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("want reserved-name error, got %v", err)
	}
}

// TestValidateReservedCategoriesTrackBuiltInNames pins the reserved set to the
// tool registry's built-in categories: the Python server's names
// (search_relevance, skills, analytics) are reserved, and monitoring — reserved
// in the old list — is no longer a built-in name, so a user category with that
// name must be accepted.
func TestValidateReservedCategoriesTrackBuiltInNames(t *testing.T) {
	for _, name := range []string{"search_relevance", "skills", "analytics", "observability", "memory"} {
		cfg := validConfig()
		cfg.Tools.Categories = map[string]tools.Category{name: {Tools: []string{"X"}}}
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("category %q passed validation; want a reserved-name error", name)
		}
	}

	cfg := validConfig()
	cfg.Tools.Categories = map[string]tools.Category{"monitoring": {Tools: []string{"X"}}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("category \"monitoring\" rejected: %v; want it accepted (no longer a built-in name)", err)
	}
}

func TestValidateRejectsNonPositiveTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.Timeout = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for zero timeout")
	}
}

// TestValidateRejectsNegativeQueryTimeout pins the query_timeout guard: a
// negative duration is a misconfiguration, not "no timeout".
func TestValidateRejectsNegativeQueryTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.QueryTimeout = -time.Second
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "query_timeout") {
		t.Fatalf("want a query_timeout error, got %v", err)
	}
}

// TestValidateRejectsHalfMTLSConfig pins the mTLS pair rule: a client cert
// without a key (or vice versa) is a misconfiguration the operator must fix, so
// Validate names it at startup rather than letting client.New fail later.
func TestValidateRejectsHalfMTLSConfig(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.ClientCertPath = "/certs/client.crt"
	// ClientKeyPath left empty.
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "client_cert_path") {
		t.Fatalf("want a client_cert_path/client_key_path error, got %v", err)
	}

	cfg = validConfig()
	cfg.OpenSearch.ClientKeyPath = "/certs/client.key"
	// ClientCertPath left empty.
	err = cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "client_key_path") {
		t.Fatalf("want a client_cert_path/client_key_path error, got %v", err)
	}
}

// TestValidateAllowsNoAuthWithUsername pins an explicit non-rule. Per §5,
// no_auth wins and username is ignored, so their coexistence must not be an
// error — a future contributor adding that "obvious" check would break every
// managed-cluster config that sets both.
func TestValidateAllowsNoAuthWithUsername(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.NoAuth = true
	cfg.OpenSearch.Username = "admin"
	cfg.OpenSearch.Password = "secret"

	if err := cfg.Validate(); err != nil {
		t.Errorf("no_auth with username failed validation: %v; want no_auth to win silently", err)
	}
}

// TestValidateAllowsAnonymousAccess pins the other documented non-rule: an empty
// password without no_auth means anonymous access, which managed clusters
// sometimes permit, so it is not an error.
func TestValidateAllowsAnonymousAccess(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.Username = "admin"
	cfg.OpenSearch.Password = ""

	if err := cfg.Validate(); err != nil {
		t.Errorf("empty password failed validation: %v; want anonymous access to be allowed", err)
	}
}

// TestValidateRejectsEmptyHostWithHTTP pins a security-relevant default. Go's
// http.Server turns an empty host into ":port", which listens on every
// interface; `--host "$BIND_ADDR"` with an unset variable would therefore
// publish the server instead of keeping it on loopback.
func TestValidateRejectsEmptyHostWithHTTP(t *testing.T) {
	cfg := validConfig()
	cfg.Server.Transport = "http"

	for _, host := range []string{"", "  "} {
		cfg.Server.Host = host
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "server.host") {
			t.Errorf("host %q gave %v; want an error naming server.host", host, err)
		}
	}

	// stdio binds nothing, so the same value is inert there and must not fail.
	cfg.Server.Transport = "stdio"
	cfg.Server.Host = ""
	if err := cfg.Validate(); err != nil {
		t.Errorf("stdio with an empty host failed: %v", err)
	}
}

// TestValidateRejectsBadRegexFilters pins the check that stops one trailing comma
// from rewriting the tool set: the empty pattern matches every tool name, so in
// the disabled list it would hide the whole registry and in the enabled list it
// would expose every write tool.
func TestValidateRejectsBadRegexFilters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
		pattern string
		want    string
	}{
		{"empty enabled pattern", true, "", "empty pattern"},
		{"whitespace disabled pattern", false, "  ", "empty pattern"},
		{"invalid enabled pattern", true, "([a-z", "invalid pattern"},
		{"invalid disabled pattern", false, "*", "invalid pattern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			if tc.enabled {
				cfg.Tools.EnabledToolsRegex = []string{tc.pattern}
			} else {
				cfg.Tools.DisabledToolsRegex = []string{tc.pattern}
			}
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v; want it to mention %q", err, tc.want)
			}
		})
	}

	// A compilable, anchored pattern must still pass — the check is about
	// unusable filters, not about restricting what a user may write.
	cfg := validConfig()
	cfg.Tools.EnabledToolsRegex = []string{"^Get.*Tool$"}
	cfg.Tools.DisabledToolsRegex = []string{"^Delete"}
	if err := cfg.Validate(); err != nil {
		t.Errorf("valid patterns failed validation: %v", err)
	}
}

// TestValidatePortRangeOnlyForHTTP pins the asymmetry the brief
// states: the port matters only when something binds it. This is also the one
// place where a port typo is not caught, so the rule is written down rather than
// left implicit.
func TestValidatePortRangeOnlyForHTTP(t *testing.T) {
	cfg := validConfig()
	cfg.Server.Port = 70000

	cfg.Server.Transport = "http"
	if err := cfg.Validate(); err == nil {
		t.Error("http with port 70000 passed validation")
	}

	cfg.Server.Transport = "stdio"
	if err := cfg.Validate(); err != nil {
		t.Errorf("stdio with port 70000 failed: %v (stdio binds nothing)", err)
	}
}

// TestValidateRejectsEmptyToolNames keeps an empty entry in the tool lists from
// producing a filter entry that matches nothing and silently hides tools.
func TestValidateRejectsEmptyToolNames(t *testing.T) {
	for _, field := range []string{"enabled", "disabled"} {
		t.Run(field, func(t *testing.T) {
			cfg := validConfig()
			if field == "enabled" {
				cfg.Tools.EnabledTools = []string{indices.ToolNameListIndex, " "}
			} else {
				cfg.Tools.DisabledTools = []string{""}
			}
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), "empty tool name") {
				t.Errorf("err = %v; want an empty-tool-name error", err)
			}
		})
	}
}

// TestValidateRejectsBadLogSettings pins the two closed sets. A wrong value here
// is a typo in a name, not a runtime condition, so it must fail at startup.
func TestValidateRejectsBadLogSettings(t *testing.T) {
	cfg := validConfig()
	cfg.Server.LogLevel = "verbose"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "log_level") {
		t.Errorf("err = %v; want an error naming server.log_level", err)
	}

	cfg = validConfig()
	cfg.Server.LogFormat = "jsonl"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "log_format") {
		t.Errorf("err = %v; want an error naming server.log_format", err)
	}
}

// TestValidateRejectsURLWithoutHost covers the parse case that has a scheme but
// no host ("https://"). net/url accepts it, so without the explicit host check a
// config that cannot reach anything would start.
func TestValidateRejectsURLWithoutHost(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.URL = []string{"https://"}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "no host") {
		t.Errorf("err = %v; want an error saying the URL has no host", err)
	}
}

// TestValidateNamesFirstProblemInServerOrder pins the documented check order:
// server before cluster, so a mistyped --transport is not reported as a missing
// URL.
func TestValidateReportsTransportBeforeMissingURL(t *testing.T) {
	cfg := Defaults()
	cfg.OpenSearch.URL = nil
	cfg.Server.Transport = "stream"

	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "transport") {
		t.Errorf("err = %v; want the transport problem, not the missing url", err)
	}
}

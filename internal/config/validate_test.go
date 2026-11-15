package config

import (
	"strings"
	"testing"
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

func TestValidateRejectsHalfConfiguredMTLS(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.ClientCertPath = "/certs/tls.crt"
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "client_key_path") {
		t.Fatalf("want client_key_path error, got %v", err)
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
	cfg.Tools.Categories = map[string]Category{"core_tools": {Tools: []string{"X"}}}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("want reserved-name error, got %v", err)
	}
}

func TestValidateRejectsNegativeSizesAndTimeouts(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.MaxResponseSize = -1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for negative max_response_size")
	}

	cfg = validConfig()
	cfg.OpenSearch.Timeout = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for zero timeout")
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

// TestValidateRejectsPortForStdioWhenOutOfRange pins the asymmetry the brief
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

// TestValidateRejectsEmptyToolNames keeps a trailing comma in
// OPENSEARCH_ENABLED_TOOLS from producing a filter entry that matches nothing and
// silently hides tools.
func TestValidateRejectsEmptyToolNames(t *testing.T) {
	for _, field := range []string{"enabled", "disabled"} {
		t.Run(field, func(t *testing.T) {
			cfg := validConfig()
			if field == "enabled" {
				cfg.Tools.EnabledTools = []string{"ListIndexTool", " "}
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

// TestValidateAllowsZeroLimits pins the documented meaning of the two "no limit"
// settings: zero is allowed, negative is not.
func TestValidateAllowsZeroLimits(t *testing.T) {
	cfg := validConfig()
	cfg.OpenSearch.QueryTimeout = 0
	cfg.OpenSearch.MaxResponseSize = 0
	if err := cfg.Validate(); err != nil {
		t.Errorf("zero query_timeout/max_response_size failed: %v; want them to mean no limit", err)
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

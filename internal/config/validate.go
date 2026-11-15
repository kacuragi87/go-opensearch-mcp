package config

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// builtinCategories are the categories the tool registry defines itself. Their
// names are reserved because a user category shadows a built-in one silently,
// and a silent change to the tool set is exactly what a startup check must
// prevent.
func builtinCategories() []string {
	return []string{"core_tools", "monitoring", "observability"}
}

// Validate reports the first configuration the server cannot start with. It
// exists so a bad file, env or flag fails at startup with a message naming the
// setting, instead of surfacing as a confusing runtime failure later.
//
// It returns the first problem rather than a list: the caller prints the error
// as one line, and a user fixes the file one key at a time anyway.
//
// The server settings are checked before the cluster ones on purpose: `--transport
// stream` is a mistyped flag and must be reported as such, even though no URL is
// configured yet and that would also be an error.
func (c Config) Validate() error {
	if err := c.validateServer(); err != nil {
		return err
	}
	if err := c.validateOpenSearch(); err != nil {
		return err
	}
	return c.validateTools()
}

// validateOpenSearch covers the cluster connection: a URL is required and must
// be absolute HTTP(S), mTLS must be complete, and the bounds that a request
// relies on must be usable.
func (c Config) validateOpenSearch() error {
	if len(c.OpenSearch.URL) == 0 {
		return fmt.Errorf("opensearch.url is required: set at least one node URL, for example https://localhost:9200")
	}
	for _, raw := range c.OpenSearch.URL {
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("opensearch.url %q is not a valid URL: %w", raw, err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("opensearch.url %q has unsupported scheme %q: want http or https", raw, u.Scheme)
		}
		if u.Host == "" {
			return fmt.Errorf("opensearch.url %q has no host: want an absolute URL such as https://localhost:9200", raw)
		}
	}

	// mTLS needs a pair; one half alone cannot be used and is almost always a
	// copy-paste slip, so name the missing key instead of starting without it.
	if (c.OpenSearch.ClientCertPath == "") != (c.OpenSearch.ClientKeyPath == "") {
		return fmt.Errorf("opensearch.client_cert_path and opensearch.client_key_path must be set together")
	}

	if c.OpenSearch.Timeout <= 0 {
		return fmt.Errorf("opensearch.timeout must be greater than zero, got %s", time.Duration(c.OpenSearch.Timeout))
	}
	if c.OpenSearch.VersionProbeTimeout <= 0 {
		return fmt.Errorf("opensearch.version_probe_timeout must be greater than zero, got %s", time.Duration(c.OpenSearch.VersionProbeTimeout))
	}
	// query_timeout 0 and max_response_size 0 both mean "no limit", so they are
	// allowed to be zero but never negative. The two reach that meaning
	// differently: max_response_size = 0 disables the response limit outright,
	// while query_timeout = 0 means the parameter is not passed to
	// SearchIndexTool at all (spec §5), so Task 9 must omit it rather than render
	// "0s" into cancel_after_time_interval — the cluster reads 0s as "cancel now".
	if c.OpenSearch.QueryTimeout < 0 {
		return fmt.Errorf("opensearch.query_timeout must not be negative, got %s", time.Duration(c.OpenSearch.QueryTimeout))
	}
	if c.OpenSearch.MaxResponseSize < 0 {
		return fmt.Errorf("opensearch.max_response_size must not be negative, got %d", c.OpenSearch.MaxResponseSize)
	}
	return nil
}

// validateServer covers how the server is reached and how it logs. The port and
// the host are only checked for the http transport because stdio binds neither.
func (c Config) validateServer() error {
	switch c.Server.Transport {
	case "stdio", "http":
	default:
		return fmt.Errorf("server.transport %q is not supported: want stdio or http", c.Server.Transport)
	}
	if c.Server.Transport == "http" {
		if c.Server.Port < 1 || c.Server.Port > 65535 {
			return fmt.Errorf("server.port must be between 1 and 65535, got %d", c.Server.Port)
		}
		// An empty host is not "use the default": Go's http.Server turns it into
		// :port, which binds every interface. A deployment with
		// `--host "$BIND_ADDR"` and an unset variable would therefore publish the
		// server on the whole network, so name the setting instead.
		if strings.TrimSpace(c.Server.Host) == "" {
			return fmt.Errorf("server.host must not be empty with the http transport: set an interface address such as 127.0.0.1")
		}
	}

	switch c.Server.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("server.log_level %q is not supported: want debug, info, warn or error", c.Server.LogLevel)
	}
	switch c.Server.LogFormat {
	case "text", "json":
	default:
		return fmt.Errorf("server.log_format %q is not supported: want text or json", c.Server.LogFormat)
	}
	return nil
}

// validateTools covers the tool filter, which is data rather than struct fields
// and therefore cannot be checked by the type system: a reserved category name
// and an empty filter entry are both accepted by TOML and both change the tool
// set in ways the user did not intend.
func (c Config) validateTools() error {
	for name := range c.Tools.Categories {
		if slices.Contains(builtinCategories(), name) {
			return fmt.Errorf("tools.categories.%s uses a reserved built-in category name: enable it with enabled_categories instead", name)
		}
	}

	for _, field := range []struct {
		key   string
		names []string
	}{
		{"tools.enabled_tools", c.Tools.EnabledTools},
		{"tools.disabled_tools", c.Tools.DisabledTools},
	} {
		for _, name := range field.names {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("%s contains an empty tool name", field.key)
			}
		}
	}

	// An empty or invalid pattern is worse than an empty tool name: the empty
	// pattern matches every tool, so one trailing comma in
	// OPENSEARCH_DISABLED_TOOLS_REGEX would disable the whole registry, and in the
	// enabled variant it would expose every write tool. Both fail here rather than
	// silently changing the tool set at startup.
	for _, field := range []struct {
		key      string
		patterns []string
	}{
		{"tools.enabled_tools_regex", c.Tools.EnabledToolsRegex},
		{"tools.disabled_tools_regex", c.Tools.DisabledToolsRegex},
	} {
		for _, pattern := range field.patterns {
			if strings.TrimSpace(pattern) == "" {
				return fmt.Errorf("%s contains an empty pattern, which matches every tool name", field.key)
			}
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("%s contains an invalid pattern: %w", field.key, err)
			}
		}
	}
	return nil
}

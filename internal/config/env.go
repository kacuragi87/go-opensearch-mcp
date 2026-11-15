package config

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file is the env layer of the documented precedence order (flags > env >
// file). Env replaces a TOML value wholesale, never extends it: a merge would
// make "env beats the file" unpredictable.
//
// The variable names are a compatibility contract for the OPENSEARCH_* set that
// exists in the Python server. MCP_* names cover settings that server only had as
// flags (transport, host, port, logging, metrics); calling them OPENSEARCH_HOST
// would read as "the cluster's host" while they mean "the address we bind to".

// envAllowWrite is the canonical spelling of the write switch; the Python server
// also accepted the shorter alias.
const envAllowWrite = "OPENSEARCH_SETTINGS_ALLOW_WRITE"

// envAllowWriteAlias is the shorter spelling from Python-era manifests. Python
// itself only read the long form (and with a default of "true", not "false"), so
// this is a convenience the spec mandates rather than a compatibility name; it
// still yields to envAllowWrite so the two can never contradict each other.
const envAllowWriteAlias = "OPENSEARCH_ALLOW_WRITE"

// envRemovedPrefix covers the whole memory_* family from the Python config. It is
// a prefix rule rather than one binding per key because the family is open-ended:
// a future OPENSEARCH_MEMORY_BACKEND must warn without a code change here.
const envRemovedPrefix = "OPENSEARCH_MEMORY_"

// envBinding is one env variable and how it lands in Config. The table of these
// is the only place that decides which variables exist and in what order they are
// applied; keeping it in one shape is what lets ApplyEnv and ApplyEnvStrict share
// a single pass.
//
// Exactly one of remove and apply is set: a removed key is warned about and never
// applied, and every other key has an apply function. An entry with neither would
// panic at startup, which is why the table has no such entry.
type envBinding struct {
	key string
	// alias is a second spelling of the same setting; key wins when both are set.
	// One binding, not two, because two entries would make the winner depend on
	// iteration order.
	alias string
	// remove marks a Python key whose feature is out of scope: it is warned about
	// and otherwise ignored, never applied.
	remove bool
	apply  func(cfg *Config, raw string) error
}

// value resolves the binding against lookup and reports which spelling supplied
// it, so an error names the variable the user actually set.
func (b envBinding) value(lookup func(string) (string, bool)) (key, raw string, ok bool) {
	if raw, ok := lookup(b.key); ok {
		return b.key, raw, true
	}
	if b.alias != "" {
		if raw, ok := lookup(b.alias); ok {
			return b.alias, raw, true
		}
	}
	return "", "", false
}

// ApplyEnvStrict exists so startup can refuse a configuration it cannot
// interpret: MCP_PORT=not-a-number must stop the process rather than silently
// serve on 9900. It mutates cfg in place and returns the warnings for keys that
// were recognised but deliberately not applied.
func ApplyEnvStrict(cfg *Config, lookup func(string) (string, bool)) ([]string, error) {
	return applyAll(cfg, lookup, os.Environ())
}

// ApplyEnv is the same overlay with a parse failure degraded to a warning, for
// tests and embedders that prefer a partly applied config over no start at all.
// It delegates to the same pass as ApplyEnvStrict so the two can never disagree
// about precedence or about which keys exist.
func ApplyEnv(cfg *Config, lookup func(string) (string, bool)) []string {
	warnings, err := applyAll(cfg, lookup, os.Environ())
	if err != nil {
		return append(warnings, err.Error())
	}
	return warnings
}

// applyAll is the single loop over the binding table. It is the only caller of
// the table, so precedence and the set of known keys have exactly one definition.
//
// environ is a parameter rather than an os.Environ() call so a test can prove the
// open-ended removed-key family without touching the ambient environment.
//
// It stops at the first unparsable value: the returned warnings cover only the
// keys visited before it, and the caller decides whether that is an error
// (ApplyEnvStrict) or one more warning (ApplyEnv).
func applyAll(cfg *Config, lookup func(string) (string, bool), environ []string) ([]string, error) {
	var warnings []string
	warned := make(map[string]bool, 4)

	for _, b := range envBindings() {
		key, raw, ok := b.value(lookup)
		if !ok {
			continue
		}
		if b.remove {
			warnings = append(warnings, removedWarning(key))
			warned[key] = true
			continue
		}
		if err := b.apply(cfg, raw); err != nil {
			return warnings, fmt.Errorf("invalid %s: %w", key, err)
		}
	}

	for _, key := range removedPrefixKeys(environ, warned) {
		warnings = append(warnings, removedWarning(key))
	}
	return warnings, nil
}

// envBindings is a function rather than a package-level variable so the package
// holds no mutable state, and so a table typo cannot be shared across calls.
// The order follows the spec's env table.
func envBindings() []envBinding {
	return []envBinding{
		{key: "OPENSEARCH_URL", apply: func(c *Config, raw string) error {
			c.OpenSearch.URL = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_USERNAME", apply: func(c *Config, raw string) error {
			c.OpenSearch.Username = raw
			return nil
		}},
		{key: "OPENSEARCH_PASSWORD", apply: func(c *Config, raw string) error {
			c.OpenSearch.Password = raw
			return nil
		}},
		{key: "OPENSEARCH_NO_AUTH", apply: setBool(func(c *Config) *bool { return &c.OpenSearch.NoAuth })},
		{key: "OPENSEARCH_SSL_VERIFY", apply: setBool(func(c *Config) *bool { return &c.OpenSearch.SSLVerify })},
		{key: "OPENSEARCH_CA_CERT_PATH", apply: func(c *Config, raw string) error {
			c.OpenSearch.CACertPath = raw
			return nil
		}},
		{key: "OPENSEARCH_CLIENT_CERT_PATH", apply: func(c *Config, raw string) error {
			c.OpenSearch.ClientCertPath = raw
			return nil
		}},
		{key: "OPENSEARCH_CLIENT_KEY_PATH", apply: func(c *Config, raw string) error {
			c.OpenSearch.ClientKeyPath = raw
			return nil
		}},
		{key: "OPENSEARCH_TIMEOUT", apply: setDuration(func(c *Config) *Duration { return &c.OpenSearch.Timeout })},
		{key: "OPENSEARCH_QUERY_TIMEOUT", apply: setDuration(func(c *Config) *Duration { return &c.OpenSearch.QueryTimeout })},
		{key: "OPENSEARCH_MAX_RESPONSE_SIZE", apply: func(c *Config, raw string) error {
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return fmt.Errorf("want an integer number of bytes, got %q", raw)
			}
			c.OpenSearch.MaxResponseSize = v
			return nil
		}},
		{key: envAllowWrite, alias: envAllowWriteAlias, apply: setBool(func(c *Config) *bool { return &c.Tools.AllowWrite })},
		{key: "OPENSEARCH_ENABLED_TOOLS", apply: func(c *Config, raw string) error {
			c.Tools.EnabledTools = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_DISABLED_TOOLS", apply: func(c *Config, raw string) error {
			c.Tools.DisabledTools = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_ENABLED_TOOLS_REGEX", apply: func(c *Config, raw string) error {
			c.Tools.EnabledToolsRegex = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_DISABLED_TOOLS_REGEX", apply: func(c *Config, raw string) error {
			c.Tools.DisabledToolsRegex = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_ENABLED_CATEGORIES", apply: func(c *Config, raw string) error {
			// Always written when the key is present: a set-but-empty value means
			// "no categories", which only the pointer can express.
			list := splitList(raw)
			c.Tools.EnabledCategories = &list
			return nil
		}},
		{key: "OPENSEARCH_DISABLED_CATEGORIES", apply: func(c *Config, raw string) error {
			c.Tools.DisabledCategories = splitList(raw)
			return nil
		}},
		{key: "OPENSEARCH_TOOL_CATEGORIES", apply: func(c *Config, raw string) error {
			// A whitespace-only value is a no-op, not "no categories". `-e VAR`
			// in Compose and an empty valueFrom in Kubernetes both produce one,
			// and Python guarded the same read with `if tool_categories:`, so
			// treating it as "replace the file's map with nothing" would delete
			// categories the user defined in the file and leave any
			// enabled_categories entry pointing at a category that no longer
			// exists. That is a silent tool-set change, which is the failure this
			// package exists to prevent.
			if strings.TrimSpace(raw) == "" {
				return nil
			}
			cats, err := parseCategories(raw)
			if err != nil {
				return err
			}
			c.Tools.Categories = cats
			return nil
		}},
		{key: "OPENSEARCH_DISCOVER_NODES", apply: setBool(func(c *Config) *bool { return &c.OpenSearch.DiscoverNodes })},
		{key: "OPENSEARCH_VERSION_PROBE_TIMEOUT", apply: setDuration(func(c *Config) *Duration { return &c.OpenSearch.VersionProbeTimeout })},
		{key: "MCP_TRANSPORT", apply: func(c *Config, raw string) error {
			c.Server.Transport = raw
			return nil
		}},
		{key: "MCP_HOST", apply: func(c *Config, raw string) error {
			c.Server.Host = raw
			return nil
		}},
		{key: "MCP_PORT", apply: func(c *Config, raw string) error {
			v, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("want an integer port, got %q", raw)
			}
			c.Server.Port = v
			return nil
		}},
		{key: "MCP_LOG_LEVEL", apply: func(c *Config, raw string) error {
			c.Server.LogLevel = raw
			return nil
		}},
		{key: "MCP_LOG_FORMAT", apply: func(c *Config, raw string) error {
			c.Server.LogFormat = raw
			return nil
		}},
		{key: "MCP_METRICS_LISTEN_ADDR", apply: func(c *Config, raw string) error {
			c.Metrics.ListenAddr = raw
			return nil
		}},

		// Keys of features that are out of scope: configs copied from the Python
		// server keep starting, but do not pretend these settings work. The
		// OPENSEARCH_ prefix follows the spec's naming (profile, serverless, aws_*);
		// Python spelled some of them AWS_*, which are ambient names shared with
		// every AWS process, so warning on those would be noise rather than help.
		{key: "OPENSEARCH_MODE", remove: true},
		{key: "OPENSEARCH_PROFILE", remove: true},
		{key: "OPENSEARCH_SERVERLESS", remove: true},
		{key: "OPENSEARCH_AWS_ACCESS_KEY_ID", remove: true},
		{key: "OPENSEARCH_AWS_SECRET_ACCESS_KEY", remove: true},
		{key: "OPENSEARCH_AWS_SESSION_TOKEN", remove: true},
		{key: "OPENSEARCH_AWS_REGION", remove: true},
		{key: "OPENSEARCH_DYNAMIC_CONNECTION", remove: true},
		{key: "OPENSEARCH_HEADER_AUTH", remove: true},
		{key: "OPENSEARCH_SSRF_GUARD", remove: true},
		{key: "OPENSEARCH_ALLOW_AMBIENT_AWS_FALLBACK", remove: true},
		// Python read this one; write policy is global in Go, so the per-category
		// switch has nothing to configure. Silence here would leave a migrated
		// manifest believing its write restrictions still apply.
		{key: "OPENSEARCH_SETTINGS_ALLOW_WRITE_CATEGORIES", remove: true},
	}
}

// setBool adapts a bool field to the binding shape, keeping the "which variable
// names which field" table readable.
func setBool(field func(*Config) *bool) func(*Config, string) error {
	return func(c *Config, raw string) error {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("want true or false, got %q", raw)
		}
		*field(c) = v
		return nil
	}
}

// setDuration adapts a Duration field. It parses directly instead of going
// through Duration.UnmarshalText because the two audiences differ: an env value
// needs "want a duration such as 30s" for a bare "30", while a TOML error already
// carries the file and line. Wrapping UnmarshalText produced
// `invalid OPENSEARCH_TIMEOUT: invalid duration "30": missing unit in duration`.
func setDuration(field func(*Config) *Duration) func(*Config, string) error {
	return func(c *Config, raw string) error {
		v, err := time.ParseDuration(raw)
		if err != nil {
			return fmt.Errorf("want a duration such as 30s or 5m, got %q", raw)
		}
		*field(c) = Duration(v)
		return nil
	}
}

// splitList parses comma-separated env lists. It returns a non-nil slice even for
// an empty string because a set-but-empty variable means "no entries", which must
// stay distinguishable from "not set".
func splitList(raw string) []string {
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseCategories reads the JSON object form env uses for user-defined
// categories, because a nested map has no comma-separated spelling that stays
// readable. The whole map is replaced: env never merges with the file.
//
// The caller decides what a whitespace-only value means (see the
// OPENSEARCH_TOOL_CATEGORIES binding: it is a no-op), so an empty string here is
// simply malformed JSON rather than a special case duplicated in two places.
func parseCategories(raw string) (map[string]Category, error) {
	var tools map[string][]string
	if err := json.Unmarshal([]byte(raw), &tools); err != nil {
		return nil, fmt.Errorf("want a JSON object of category name to tool list: %w", err)
	}
	cats := make(map[string]Category, len(tools))
	for name, list := range tools {
		cats[name] = Category{Tools: list}
	}
	return cats, nil
}

// removedWarning is the one sentence a removed key produces. It names the
// variable so a user copying a Python config into a Compose file can find the
// line to delete.
func removedWarning(key string) string {
	return fmt.Sprintf("%s: this setting belongs to a feature that is not ported; it is ignored", key)
}

// removedPrefixKeys finds the open-ended removed family (OPENSEARCH_MEMORY_*) in
// the environment. alreadyWarned keeps a key that is also named explicitly from
// producing a second warning; the result is sorted so the log order is stable.
//
// It records into alreadyWarned as it goes, so a caller passing the same map to
// two scans gets no duplicates. The mutation is deliberate and private to this
// file: the function never leaves the package.
func removedPrefixKeys(environ []string, alreadyWarned map[string]bool) []string {
	var keys []string
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, envRemovedPrefix) {
			continue
		}
		if alreadyWarned[name] {
			continue
		}
		alreadyWarned[name] = true
		keys = append(keys, name)
	}
	sort.Strings(keys)
	return keys
}

package tools

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
)

// Config is the tool-visibility policy: which tools exist for a given deployment.
// The filters are separate slices rather than one struct so that TOML and env can
// each set a single one without disturbing the rest.
type Config struct {
	// EnabledCategories is a pointer because "unset" means core_tools while an
	// explicit empty list means "no categories at all".
	EnabledCategories  *[]string           `toml:"enabled_categories"`
	DisabledCategories []string            `toml:"disabled_categories"`
	EnabledTools       []string            `toml:"enabled_tools"`
	DisabledTools      []string            `toml:"disabled_tools"`
	EnabledToolsRegex  []string            `toml:"enabled_tools_regex"`
	DisabledToolsRegex []string            `toml:"disabled_tools_regex"`
	AllowWrite         bool                `toml:"allow_write"`
	Categories         map[string]Category `toml:"categories"`
	Overrides          map[string]Override `toml:"overrides"`
	// Indices carries the indices-domain tool configuration (per-tool blocks
	// mapped from TOML).
	Indices indices.Config `toml:"indices"`
}

// Category is a user-named group of tools, so a deployment can enable "finops"
// without listing every tool name.
type Category struct {
	Tools []string `toml:"tools"`
}

// Override renames or re-describes a built-in tool for the model that calls it.
// The map key is the registry name, which is why overrides live in a map: tool
// names are data, not struct fields.
type Override struct {
	DisplayName string            `toml:"display_name"`
	Description string            `toml:"description"`
	Args        map[string]string `toml:"args"`
	// MaxSizeLimit is a pointer because 0 is a valid limit (the spec allows it)
	// and must be distinguishable from "not set".
	MaxSizeLimit *int `toml:"max_size_limit"`
}

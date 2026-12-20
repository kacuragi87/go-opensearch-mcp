package tools

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
)

// Config is the tool-visibility policy: which tools exist for a given deployment.
// The filters are separate slices rather than one struct so that TOML and env can
// each set a single one without disturbing the rest.
type Config struct {
	// EnabledCategories is a pointer because "unset" means core_tools while an
	// explicit empty list means "no categories at all".
	EnabledCategories  *[]string `toml:"enabled_categories"`
	DisabledCategories []string  `toml:"disabled_categories"`
	EnabledTools       []string  `toml:"enabled_tools"`
	DisabledTools      []string  `toml:"disabled_tools"`
	EnabledToolsRegex  []string  `toml:"enabled_tools_regex"`
	DisabledToolsRegex []string  `toml:"disabled_tools_regex"`
	AllowWrite         bool      `toml:"allow_write"`
	// AllowWriteCategories names categories whose tools survive the write
	// filter even when allow_write is false (Python allow_write_categories).
	AllowWriteCategories []string            `toml:"allow_write_categories"`
	Categories           map[string]Category `toml:"categories"`
	// Indices carries the indices-domain tool configuration (per-tool blocks
	// mapped from TOML).
	Indices indices.Config `toml:"indices"`
	// AgenticMemory carries the agentic-memory-domain tool configuration.
	AgenticMemory agenticmemory.Config `toml:"agentic_memory"`
}

// Category is a user-named group of tools, so a deployment can enable "finops"
// without listing every tool name.
type Category struct {
	Tools []string `toml:"tools"`
}

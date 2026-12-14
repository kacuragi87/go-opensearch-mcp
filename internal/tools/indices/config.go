package indices

// Config is the indices-domain tool configuration. Each tool that needs
// settings owns a block here; the aggregator maps the whole group from TOML
// and hands it to Register. The set of tools is static, so typed blocks beat
// a per-tool map.
type Config struct {
	SearchIndex SearchIndexConfig `toml:"search_index"`
}

// SearchIndexConfig configures SearchIndexTool.
type SearchIndexConfig struct {
	// MaxSizeLimit clamps the search size. Nil means the default (100); 0 is
	// a valid limit and must stay distinguishable from "not set".
	MaxSizeLimit *int `toml:"max_size_limit"`
}

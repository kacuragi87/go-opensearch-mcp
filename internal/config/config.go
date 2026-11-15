package config

// Config is the whole of the server's configuration in one value, so that every
// later layer (CLI, logging, tool registry, HTTP client) reads the same snapshot
// instead of re-deriving settings from flags and env on its own.
type Config struct {
	Server     Server     `toml:"server"`
	Metrics    Metrics    `toml:"metrics"`
	OpenSearch OpenSearch `toml:"opensearch"`
	Tools      Tools      `toml:"tools"`
}

// Server holds what makes this an MCP server rather than a cluster client: how it
// is reached and how it logs. These map to MCP_* env names and are not Python
// compatibility names.
type Server struct {
	Transport string `toml:"transport"`
	Host      string `toml:"host"`
	Port      int    `toml:"port"`
	LogLevel  string `toml:"log_level"`
	LogFormat string `toml:"log_format"`
}

// Metrics exists so the optional Prometheus endpoint is configured in the same
// place as everything else; an empty ListenAddr keeps metrics in memory only.
type Metrics struct {
	ListenAddr string `toml:"listen_addr"`
}

// OpenSearch describes the cluster connection: where to connect, how to
// authenticate, how to verify TLS, and which timeouts bound a single call.
// Timeouts are per request, not per server, because an MCP tool call must fail
// before the client gives up.
type OpenSearch struct {
	URL                 []string `toml:"url"`
	DiscoverNodes       bool     `toml:"discover_nodes"`
	Username            string   `toml:"username"`
	Password            string   `toml:"password"`
	NoAuth              bool     `toml:"no_auth"`
	SSLVerify           bool     `toml:"ssl_verify"`
	CACertPath          string   `toml:"ca_cert_path"`
	ClientCertPath      string   `toml:"client_cert_path"`
	ClientKeyPath       string   `toml:"client_key_path"`
	Timeout             Duration `toml:"timeout"`
	QueryTimeout        Duration `toml:"query_timeout"`
	MaxResponseSize     int64    `toml:"max_response_size"`
	VersionProbeTimeout Duration `toml:"version_probe_timeout"`
}

// Tools is the tool-visibility policy: which tools exist for a given deployment.
// The filters are separate slices rather than one struct so that TOML and env can
// each set a single one without disturbing the rest.
type Tools struct {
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

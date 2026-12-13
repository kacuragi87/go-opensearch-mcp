package config

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
)

// Config is the whole of the server's configuration in one value, so that every
// later layer (CLI, logging, tool registry, HTTP client) reads the same snapshot
// instead of re-deriving settings from flags and env on its own.
type Config struct {
	Server     Server        `toml:"server"`
	Metrics    Metrics       `toml:"metrics"`
	OpenSearch client.Config `toml:"opensearch"`
	Tools      tools.Config  `toml:"tools"`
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

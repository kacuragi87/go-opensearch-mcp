package config

import (
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
)

// Config is the whole of the server's configuration in one value, so that every
// later layer (CLI, logging, tool registry, HTTP client) reads the same snapshot
// instead of re-deriving settings on its own.
type Config struct {
	Server     Server        `toml:"server"`
	OpenSearch client.Config `toml:"opensearch"`
	Tools      tools.Config  `toml:"tools"`
}

// Server holds what makes this an MCP server rather than a cluster client: how
// it is reached and how it logs. These are the [server] keys of the TOML
// configuration file.
type Server struct {
	Transport string `toml:"transport"`
	Host      string `toml:"host"`
	Port      int    `toml:"port"`
	LogLevel  string `toml:"log_level"`
	LogFormat string `toml:"log_format"`
	// Opt out of mcp-go's DNS-rebinding protection (loopback listener +
	// non-loopback Host header → 403) for reverse-proxy deployments.
	DisableLocalhostProtection bool `toml:"disable_localhost_protection"`
}

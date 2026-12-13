package config

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tomlutil"
	"github.com/pelletier/go-toml/v2"
)

// Defaults exists so that a config file only lists what differs from a working
// server: the values here are the documented ones, and a missing file behaves
// exactly like an empty one.
func Defaults() Config {
	return Config{
		Server: Server{
			Transport: "stdio",
			Host:      "127.0.0.1",
			Port:      9900,
			LogLevel:  "info",
			LogFormat: "text",
		},
		OpenSearch: client.Config{
			SSLVerify: true,
			Timeout:   30 * time.Second,
		},
		Tools: tools.Config{AllowWrite: false},
	}
}

// Load reads path over the defaults. An empty path is not an error: it is how the
// caller says "no file", which must still yield a usable configuration.
// Unknown keys are rejected by the decoder (tomlutil.Decode) because a silently
// ignored `opensearsh:` typo is the worst failure mode a config layer has: the
// server starts and behaves as if the user had configured nothing.
//
// The [opensearch] block decodes through a shadow struct whose Timeout is a
// tomlutil.Duration: client.Config.Timeout is a plain time.Duration, and
// go-toml cannot decode `timeout = "45s"` into one ("cannot decode TOML string
// into struct field"). The shadow decode keeps the file spelling working without
// changing a field type another package owns.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}

	var shadow struct {
		Server     Server           `toml:"server"`
		Metrics    Metrics          `toml:"metrics"`
		OpenSearch openSearchShadow `toml:"opensearch"`
		Tools      tools.Config     `toml:"tools"`
	}
	if err := toml.NewDecoder(bytes.NewReader(raw)).DisallowUnknownFields().Decode(&shadow); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, tomlutil.NameUnknownKeys(err))
	}

	cfg.Server = shadow.Server
	cfg.Metrics = shadow.Metrics
	cfg.Tools = shadow.Tools
	cfg.OpenSearch = client.Config{
		URL:           shadow.OpenSearch.URL,
		DiscoverNodes: shadow.OpenSearch.DiscoverNodes,
		Username:      shadow.OpenSearch.Username,
		Password:      shadow.OpenSearch.Password,
		NoAuth:        shadow.OpenSearch.NoAuth,
		SSLVerify:     shadow.OpenSearch.SSLVerify,
		CACertPath:    shadow.OpenSearch.CACertPath,
		Timeout:       time.Duration(shadow.OpenSearch.Timeout),
	}
	return cfg, nil
}

// openSearchShadow mirrors client.Config with a tomlutil.Duration Timeout so a
// quoted TOML duration decodes. Field names and toml tags must stay in sync with
// client.Config — a rename there without a rename here silently drops the value.
type openSearchShadow struct {
	URL           []string          `toml:"url"`
	DiscoverNodes bool              `toml:"discover_nodes"`
	Username      string            `toml:"username"`
	Password      string            `toml:"password"`
	NoAuth        bool              `toml:"no_auth"`
	SSLVerify     bool              `toml:"ssl_verify"`
	CACertPath    string            `toml:"ca_cert_path"`
	Timeout       tomlutil.Duration `toml:"timeout"`
}
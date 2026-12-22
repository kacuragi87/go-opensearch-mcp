package config

import (
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config/tomlutil"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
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
		Tools: tools.Config{AllowWrite: true, EnabledCategories: &[]string{"core_tools"}},
	}
}

// Load reads path over the defaults. An empty path is not an error: it is how the
// caller says "no file", which must still yield a usable configuration.
// Unknown keys are rejected by the decoder (tomlutil.Decode) because a silently
// ignored `opensearsh:` typo is the worst failure mode a config layer has: the
// server starts and behaves as if the user had configured nothing.
//
// The decode seeds a shadow struct from Defaults() and decodes over it, so a
// file that lists only what differs keeps every default it does not mention —
// the documented workflow. The [opensearch] block's Timeout is a
// tomlutil.Duration because client.Config.Timeout is a plain time.Duration and
// go-toml cannot decode `timeout = "45s"` into one ("cannot decode TOML string
// into struct field"); the shadow keeps the file spelling working without
// changing a field type another package owns.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}

	// Seed the shadow from the defaults so an absent key keeps its default
	// instead of being zeroed by the decode.
	shadow := configShadow{
		Server: cfg.Server,
		OpenSearch: openSearchShadow{
			URL:                   cfg.OpenSearch.URL,
			DiscoverNodesOnStart:  cfg.OpenSearch.DiscoverNodesOnStart,
			DiscoverNodesInterval: tomlutil.Duration(cfg.OpenSearch.DiscoverNodesInterval),
			Username:              cfg.OpenSearch.Username,
			Password:              cfg.OpenSearch.Password,
			NoAuth:                cfg.OpenSearch.NoAuth,
			SSLVerify:             cfg.OpenSearch.SSLVerify,
			CACertPath:            cfg.OpenSearch.CACertPath,
			Timeout:               tomlutil.Duration(cfg.OpenSearch.Timeout),
			LogResponseBody:       cfg.OpenSearch.LogResponseBody,
			MaxResponseSize:       cfg.OpenSearch.MaxResponseSize,
			QueryTimeout:          tomlutil.Duration(cfg.OpenSearch.QueryTimeout),
			ClientCertPath:        cfg.OpenSearch.ClientCertPath,
			ClientKeyPath:         cfg.OpenSearch.ClientKeyPath,
		},
		Tools: cfg.Tools,
	}
	if err := tomlutil.Decode(path, &shadow); err != nil {
		return cfg, err
	}

	cfg.Server = shadow.Server
	cfg.Tools = shadow.Tools
	cfg.OpenSearch = client.Config{
		URL:                   shadow.OpenSearch.URL,
		DiscoverNodesOnStart:  shadow.OpenSearch.DiscoverNodesOnStart,
		DiscoverNodesInterval: time.Duration(shadow.OpenSearch.DiscoverNodesInterval),
		Username:              shadow.OpenSearch.Username,
		Password:              shadow.OpenSearch.Password,
		NoAuth:                shadow.OpenSearch.NoAuth,
		SSLVerify:             shadow.OpenSearch.SSLVerify,
		CACertPath:            shadow.OpenSearch.CACertPath,
		Timeout:               time.Duration(shadow.OpenSearch.Timeout),
		LogResponseBody:       shadow.OpenSearch.LogResponseBody,
		MaxResponseSize:       shadow.OpenSearch.MaxResponseSize,
		QueryTimeout:          time.Duration(shadow.OpenSearch.QueryTimeout),
		ClientCertPath:        shadow.OpenSearch.ClientCertPath,
		ClientKeyPath:         shadow.OpenSearch.ClientKeyPath,
	}
	return cfg, nil
}

// configShadow is the decode target: Defaults()-shaped, with the [opensearch]
// block's Timeout as a tomlutil.Duration.
type configShadow struct {
	Server     Server           `toml:"server"`
	OpenSearch openSearchShadow `toml:"opensearch"`
	Tools      tools.Config     `toml:"tools"`
}

// openSearchShadow mirrors client.Config with a tomlutil.Duration Timeout so a
// quoted TOML duration decodes. Field names and toml tags must stay in sync with
// client.Config — a rename there without a rename here silently drops the value.
type openSearchShadow struct {
	URL                   []string          `toml:"url"`
	DiscoverNodesOnStart  bool              `toml:"discover_nodes_on_start"`
	DiscoverNodesInterval tomlutil.Duration `toml:"discover_nodes_interval"`
	Username              string            `toml:"username"`
	Password              string            `toml:"password"`
	NoAuth                bool              `toml:"no_auth"`
	SSLVerify             bool              `toml:"ssl_verify"`
	CACertPath            string            `toml:"ca_cert_path"`
	Timeout               tomlutil.Duration `toml:"timeout"`
	LogResponseBody       bool              `toml:"log_response_body"`
	MaxResponseSize       int64             `toml:"max_response_size"`
	QueryTimeout          tomlutil.Duration `toml:"query_timeout"`
	ClientCertPath        string            `toml:"client_cert_path"`
	ClientKeyPath         string            `toml:"client_key_path"`
}

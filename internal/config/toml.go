package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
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
			SSLVerify:           true,
			Timeout:             30 * time.Second,
			QueryTimeout:        10 * time.Second,
			VersionProbeTimeout: 5 * time.Second,
			MaxResponseSize:     10 * 1024 * 1024,
		},
		Tools: Tools{AllowWrite: false},
	}
}

// Load reads path over the defaults. An empty path is not an error: it is how the
// caller says "no file", which must still yield a usable configuration.
// Unknown keys are rejected because a silently ignored `opensearsh:` typo is the
// worst failure mode a config layer has: the server starts and behaves as if the
// user had configured nothing.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	defer f.Close()

	if err = toml.NewDecoder(f).DisallowUnknownFields().Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, nameUnknownKeys(err))
	}

	return cfg, nil
}

// nameUnknownKeys exists because go-toml's strict-mode Error() is the same
// sentence for every document ("fields in the document are missing in the
// target struct"); the offending key survives only in the wrapped DecodeErrors.
// A user who typed `opensearsh:` needs the key, not the sentence.
func nameUnknownKeys(err error) error {
	var missing *toml.StrictMissingError
	if !errors.As(err, &missing) || len(missing.Errors) == 0 {
		return err
	}

	keys := make([]string, 0, len(missing.Errors))
	for i := range missing.Errors {
		keys = append(keys, strings.Join(missing.Errors[i].Key(), "."))
	}
	return fmt.Errorf("unknown configuration key %s: %w",
		strings.Join(keys, ", "), err)
}

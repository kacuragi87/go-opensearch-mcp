package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExampleConfigDecodes pins that config.toml.example is a valid config the
// real loader accepts — so the documented example cannot drift from the schema.
// It also proves every documented key decodes (strict decode rejects unknowns).
func TestExampleConfigDecodes(t *testing.T) {
	path := filepath.Join("..", "..", "config.toml.example")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("config.toml.example not present: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(config.toml.example): %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate(config.toml.example): %v", err)
	}
}

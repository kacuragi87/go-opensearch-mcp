package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/spf13/pflag"
)

func TestFlagsBeatEnv(t *testing.T) {
	cfg := config.Defaults()
	config.ApplyEnv(&cfg, lookupFrom(map[string]string{"MCP_PORT": "9999"}))

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	values := Flags(fs)
	if err := fs.Parse([]string{"--port", "7777"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	values.Apply(&cfg)

	if cfg.Server.Port != 7777 {
		t.Errorf("port = %d; want 7777 (flag beats env)", cfg.Server.Port)
	}
}

func TestUnsetFlagsDoNotOverride(t *testing.T) {
	cfg := config.Defaults()
	cfg.Server.Port = 9999

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	values := Flags(fs)
	if err := fs.Parse(nil); err != nil {
		t.Fatalf("parse: %v", err)
	}
	values.Apply(&cfg)

	if cfg.Server.Port != 9999 {
		t.Errorf("port = %d; want 9999 (unset flag must not apply zero value)", cfg.Server.Port)
	}
}

func TestDebugFlagBehavesAsLogLevelDebug(t *testing.T) {
	cfg := config.Defaults()
	cfg.Server.LogLevel = "info"

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	values := Flags(fs)
	if err := fs.Parse([]string{"--debug"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	values.Apply(&cfg)

	if cfg.Server.LogLevel != "debug" {
		t.Errorf("log level = %q; want %q (--debug is an alias)", cfg.Server.LogLevel, "debug")
	}
}

func TestExplicitLogLevelWinsOverDebug(t *testing.T) {
	// --debug must not clobber a level the user spelled out.
	cfg := config.Defaults()

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	values := Flags(fs)
	if err := fs.Parse([]string{"--debug", "--log-level", "warn"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	values.Apply(&cfg)

	if cfg.Server.LogLevel != "warn" {
		t.Errorf("log level = %q; want %q", cfg.Server.LogLevel, "warn")
	}
}

func TestHelpMentionsEveryFlag(t *testing.T) {
	var out strings.Builder
	root := NewRootCommand(Deps{})
	root.SetOut(&out)
	root.SetErr(&out)

	if err := Execute(context.Background(), root, []string{"--help"}); err != nil {
		t.Fatalf("Execute --help: %v", err)
	}
	for _, name := range []string{"config", "transport", "host", "port", "log-level", "log-format", "debug"} {
		if !strings.Contains(out.String(), name) {
			t.Errorf("help output does not mention --%s:\n%s", name, out.String())
		}
	}
	for _, removed := range []string{"mode", "profile"} {
		if strings.Contains(out.String(), "--"+removed) {
			t.Errorf("help output lists the deprecated flag --%s", removed)
		}
	}
}

// lookupFrom is the cli-local stand-in for the config package's test helper:
// reaching into another package's unexported helper is not possible, and
// duplicating two lines is cheaper than exporting one for tests.
func lookupFrom(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

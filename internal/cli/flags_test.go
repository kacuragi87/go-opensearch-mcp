package cli

import (
	"context"
	"slices"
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
	// --debug must not clobber a level the user spelled out. Both orders are
	// tested: an implementation that applied flags in parse order would pass the
	// forward case and fail the reversed one, and order independence is the whole
	// point of resolving this through Changed.
	for _, args := range [][]string{
		{"--debug", "--log-level", "warn"},
		{"--log-level", "warn", "--debug"},
	} {
		cfg := config.Defaults()

		fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
		values := Flags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatalf("parse %v: %v", args, err)
		}
		values.Apply(&cfg)

		if cfg.Server.LogLevel != "warn" {
			t.Errorf("args %v gave log level %q; want warn", args, cfg.Server.LogLevel)
		}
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
	// Match "--name", not "name": "port" is a substring of "transport", so a
	// bare substring check stays green after the --port registration is deleted.
	for _, name := range []string{"config", "transport", "host", "port", "log-level", "log-format", "debug"} {
		if !strings.Contains(out.String(), "--"+name) {
			t.Errorf("help output does not mention --%s:\n%s", name, out.String())
		}
	}
	for _, removed := range []string{"mode", "profile"} {
		if strings.Contains(out.String(), "--"+removed) {
			t.Errorf("help output lists the deprecated flag --%s", removed)
		}
	}

	// The visible flag set is pinned exactly, so a stray new flag cannot appear
	// unnoticed and a deleted one cannot hide behind a substring of another.
	var visible []string
	root.Flags().VisitAll(func(f *pflag.Flag) {
		if !f.Hidden {
			visible = append(visible, f.Name)
		}
	})
	slices.Sort(visible)
	want := []string{"config", "debug", "help", "host", "log-format", "log-level", "port", "transport", "version"}
	if !slices.Equal(visible, want) {
		t.Errorf("visible flags = %v; want %v", visible, want)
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

// Package cli is the binary's entry point: it parses the flag surface, resolves
// the configuration through the documented precedence (flags > env > file), and
// hands the result to the server. It is stdlib flag only — no cobra, no fang —
// because the flag surface is small enough that the dependency was heavier than
// the feature, and exit codes are returned directly rather than carried in an
// error type.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/kacuragi87/go-opensearch-mcp/internal/mcpserver"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

// Run is the whole of main: parse, resolve, build the client, serve. It returns
// the process exit code directly — 0 for a normal run or a signal shutdown,
// 1 for a runtime failure, 2 for a usage or configuration error. main.go owns
// the signal context; Run's ctx is the shutdown signal.
func Run(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("mcp-opensearch", flag.ContinueOnError)
	// The package prints its own single error line, so the flag set's own output
	// (usage on error) is discarded: one owner of the error text.
	fs.SetOutput(io.Discard)
	registerFlags(fs)

	if err := fs.Parse(args); err != nil {
		// -h/-help is not an error: the flag package signals it as ErrHelp, and
		// the user asked for the usage text. Print it plainly on stdout and exit
		// 0 (spec Decision 7). The flag set's output was discarded at
		// construction, so point it at stdout for this one call.
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stdout, "Usage: mcp-opensearch [flags]")
			printUsage(fs)
			return 0
		}
		fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "mcp-opensearch: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	changed := changedFlags(fs)
	if changed["version"] {
		fmt.Printf("mcp-opensearch %s (%s)\n", buildinfo.Version, runtime.Version())
		return 0
	}

	// Legacy flags are accepted and ignored so a manifest copied from the Python
	// server keeps starting; the warning names the setting because the user is
	// looking at it right now.
	for _, name := range []string{"mode", "profile"} {
		if changed[name] {
			fmt.Fprintf(os.Stderr,
				"mcp-opensearch: %s: this setting belongs to a feature that is not ported; it is ignored\n", name)
		}
	}

	cfg, warnings, err := loadConfig(fs, os.LookupEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
		return 2
	}

	// The logger is built from the resolved level, so -log-level error silences
	// these warnings along with everything else: the flag winning over the file
	// has to mean the whole logging policy, not just the level of the records
	// someone remembered to route through slog.
	//
	// Emitting before validation is load-bearing: a migrated manifest whose URL
	// is also missing has to show both the "not ported" warning and the
	// validation error, not just the latter.
	log := logging.New(os.Stderr, cfg.Server.LogLevel, cfg.Server.LogFormat)
	for _, w := range warnings {
		log.Warn(w)
	}

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
		return 2
	}

	// The client is built after validation, once, here: New re-validates the
	// URLs it is given (it is exported and callable without the config layer)
	// and reads the certificate files, so a failure names the setting instead
	// of surfacing as a dial error on the first request.
	//
	// New makes no request, so an unreachable cluster cannot fail or delay
	// startup here; readiness is not gated on the cluster answering.
	c, err := client.New(cfg.OpenSearch, log)
	if err != nil {
		logging.StartupFailed(log, err)
		return 1 // a runtime failure, not a usage error
	}
	// Deferred, not called at the end: every exit path after this point —
	// including Run's own errors — must release the client's idle connections.
	defer c.Close()

	// Nothing is written on success. In stdio mode stdout is the JSON-RPC
	// channel, so any startup banner here would be protocol corruption.
	//
	// Tool count 43 is the registry catalog size (indices 8 + cluster 7 +
	// search 19 + core 2 + agentic memory 7); the visibility policy filters
	// what a deployment serves — the default core_tools set is 16. The
	// categories count is the user-defined categories this deployment
	// configured; the built-in six are not deployment state, so they are
	// never counted.
	logging.ConfigLoaded(log, cfg.Server.Transport, 43, 0)

	srv := mcpserver.New(mcpserver.Config{
		Transport: cfg.Server.Transport,
		Host:      cfg.Server.Host,
		Port:      cfg.Server.Port,
		Tools:     cfg.Tools,
	}, log, c)
	if err := srv.Run(ctx); err != nil {
		logging.StartupFailed(log, err)
		return 1 // a runtime failure, not a usage error
	}
	return 0
}

// registerFlags binds the whole flag surface. Defaults are empty string / 0 /
// false: an unset flag must never clobber a value from env or the file, which
// is what changedFlags answers.
func registerFlags(fs *flag.FlagSet) {
	fs.String("config", "", "path to the TOML configuration file")
	fs.String("transport", "", "transport: stdio or http")
	fs.String("host", "", "HTTP listen host")
	fs.Int("port", 0, "HTTP listen port")
	fs.String("log-level", "", "log level: debug, info, warn, error")
	fs.String("log-format", "", "log format: text or json")
	fs.Bool("debug", false, "enable debug logging (alias for -log-level debug)")
	fs.Bool("version", false, "print version and exit")
	// Legacy flags stay accepted so a manifest copied from the old server keeps
	// starting. They are hidden by output ownership, not by a name trick: the
	// flag set's output is discarded and this package prints its own errors, so
	// these names never appear in any usage text.
	fs.String("mode", "", "")
	fs.String("profile", "", "")
}

// changedFlags reports which flags the user actually set. An unset flag cannot
// be distinguished from a zero value by its value alone (-host "" and "no -host"
// share a value), so the set is built from Visit, which only visits set flags.
func changedFlags(fs *flag.FlagSet) map[string]bool {
	m := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { m[f.Name] = true })
	return m
}

// hiddenFlags are the legacy settings accepted but not ported. They stay
// registered so a copied manifest parses, but they must not appear in the usage
// text: a user reading -h should see the flags this server actually honours.
var hiddenFlags = map[string]bool{"mode": true, "profile": true}

// printUsage writes the flag surface in flag.PrintDefaults format, skipping the
// hidden legacy flags. PrintDefaults walks every registered flag, so the hidden
// ones are filtered here rather than left to a name trick that does not exist.
func printUsage(fs *flag.FlagSet) {
	fs.VisitAll(func(f *flag.Flag) {
		if hiddenFlags[f.Name] {
			return
		}
		fmt.Fprintf(os.Stdout, "  -%s", f.Name)
		name, usage := flag.UnquoteUsage(f)
		if name != "" {
			fmt.Fprintf(os.Stdout, " %s", name)
		}
		if usage != "" {
			fmt.Fprintf(os.Stdout, "\n    \t%s", usage)
		}
		fmt.Fprintln(os.Stdout)
	})
}

// loadConfig resolves the three configuration sources in precedence order —
// file, then env, then flags — and returns the result with the env warnings. It
// is separate from Run for two reasons: precedence is the whole deliverable of
// this task and is untestable through a stdout banner, and the environment is a
// parameter so a test can be hermetic on a machine that exports OPENSEARCH_*.
//
// Precedence is the order of these calls and nothing else: Load writes the file
// over the defaults, ApplyEnvStrict overwrites with env, the flag pass
// overwrites with flags. No step merges, so "env replaces the list" needs no
// special case, and a flag the user did not set cannot undo an env value.
func loadConfig(fs *flag.FlagSet, lookup func(string) (string, bool)) (config.Config, []string, error) {
	cfg := config.Defaults()
	if path := fs.Lookup("config").Value.String(); path != "" {
		loaded, err := config.Load(path)
		if err != nil {
			return config.Config{}, nil, err
		}
		cfg = loaded
	}
	warnings, err := config.ApplyEnvStrict(&cfg, lookup)
	if err != nil {
		return config.Config{}, nil, err
	}
	applyFlags(&cfg, changedFlags(fs), fs)
	return cfg, warnings, nil
}

// applyFlags overwrites cfg with the flags the user set, which is the last step
// of flags > env > file. Every field is guarded by the changed set: an unset
// flag must leave the value that Load or ApplyEnvStrict produced untouched.
func applyFlags(cfg *config.Config, changed map[string]bool, fs *flag.FlagSet) {
	if changed["transport"] {
		cfg.Server.Transport = fs.Lookup("transport").Value.String()
	}
	if changed["host"] {
		cfg.Server.Host = fs.Lookup("host").Value.String()
	}
	if changed["port"] {
		// A malformed -port is caught by Parse (the flag set rejects a non-int),
		// so the value is always a valid int here.
		n := 0
		fmt.Sscanf(fs.Lookup("port").Value.String(), "%d", &n)
		cfg.Server.Port = n
	}
	if changed["log-format"] {
		cfg.Server.LogFormat = fs.Lookup("log-format").Value.String()
	}
	// -debug is an alias, and an explicit -log-level wins over it regardless
	// of where it appears on the command line: changed answers "did the user
	// spell this out?", which argument order cannot.
	switch {
	case changed["log-level"]:
		cfg.Server.LogLevel = fs.Lookup("log-level").Value.String()
	case changed["debug"] && fs.Lookup("debug").Value.String() == "true":
		cfg.Server.LogLevel = "debug"
	}
	// "config" selects the file and is not a Config field: it is read before
	// this runs, so there is nothing to apply.
}

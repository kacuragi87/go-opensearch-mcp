// Package cli is the binary's entry point: it parses the flag surface, resolves
// the configuration from the TOML file --config names (Defaults for the rest),
// and hands the result to the server. It is stdlib flag only — no cobra, no
// fang — because the flag surface is small enough that the dependency was
// heavier than the feature, and exit codes are returned directly rather than
// carried in an error type.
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

	// --version short-circuits before the config is read: the version must print
	// and exit 0 even when --config names a missing or malformed file.
	changed := changedFlags(fs)
	if changed["version"] {
		fmt.Printf("mcp-opensearch %s (%s)\n", buildinfo.Version, runtime.Version())
		return 0
	}

	cfg, err := loadConfig(fs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
		return 2
	}

	// The logger is built from the resolved level and format. An unknown level
	// falls back to info inside logging.New, so a misspelled log_level still
	// reaches Validate, which is what names the setting.
	log := logging.New(os.Stderr, cfg.Server.LogLevel, cfg.Server.LogFormat)

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
		return 2
	}

	// The client is built after validation, once, here: New re-validates the
	// URLs it is given (it is exported and callable without the config layer)
	// and reads the certificate files, so a failure names the setting instead
	// of surfacing as a dial error on the first request.
	//
	// New itself makes no request, so building the client cannot fail or delay
	// startup on an unreachable cluster: the probe below is the first thing
	// that touches the cluster.
	c, err := client.New(cfg.OpenSearch, log)
	if err != nil {
		logging.StartupFailed(log, err)
		return 1 // a runtime failure, not a usage error
	}
	// Deferred, not called at the end: every exit path after this point —
	// including Run's own errors — must release the client's idle connections.
	defer c.Close()

	// The startup probe reads the cluster version once — the client caches the
	// result, so the per-call checks cost no extra round trip. Failure is
	// fail-open: the version gate is skipped and the full catalog is served,
	// because an unreachable cluster must still start and its tools report
	// the real connection error on first use. The probe is bounded by the
	// client's configured request timeout (opensearch.timeout parity).
	var version *client.Version
	if v, err := c.ClusterVersion(ctx); err != nil {
		log.Warn("could not determine OpenSearch version; version gating is skipped for this connection")
	} else {
		log.Info("Connected OpenSearch version: " + v.String())
		version = &v
	}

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
		Version:   version,
	}, log, c)
	if err := srv.Run(ctx); err != nil {
		logging.StartupFailed(log, err)
		return 1 // a runtime failure, not a usage error
	}
	return 0
}

// registerFlags binds the whole flag surface: --config selects the TOML file,
// --version prints the build version and exits.
func registerFlags(fs *flag.FlagSet) {
	fs.String("config", "", "path to the TOML configuration file")
	fs.Bool("version", false, "print version and exit")
}

// changedFlags reports which flags the user actually set. An unset flag cannot
// be distinguished from a zero value by its value alone, so the set is built
// from Visit, which only visits set flags. Run uses it for the --version
// short-circuit.
func changedFlags(fs *flag.FlagSet) map[string]bool {
	m := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { m[f.Name] = true })
	return m
}

// printUsage writes the flag surface in flag.PrintDefaults format on stdout.
// The walk is manual because the flag set's output is discarded (Run owns the
// error text), so fs.PrintDefaults would write nowhere.
func printUsage(fs *flag.FlagSet) {
	fs.VisitAll(func(f *flag.Flag) {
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

// loadConfig resolves the configuration: the TOML file --config names, decoded
// over Defaults, or Defaults alone when no file is named. It is separate from
// Run so the chain is testable without serving.
//
// The file is decoded over the defaults, not instead of them: Load seeds its
// decode from Defaults(), so a file that lists only what differs keeps every
// default it does not mention.
func loadConfig(fs *flag.FlagSet) (config.Config, error) {
	if path := fs.Lookup("config").Value.String(); path != "" {
		return config.Load(path)
	}
	return config.Defaults(), nil
}

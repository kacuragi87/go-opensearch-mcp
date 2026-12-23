// Package cli is the binary's entry point: it parses the flag surface, resolves
// the configuration from the TOML file --config names (Defaults for the rest),
// and hands the result to the server. Cobra owns the flag surface — help,
// version and unknown-flag rejection belong to it — while exit codes and the
// error line stay owned by this package: cobra does not manage process exit,
// and Run prints the package's single error line.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"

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
	cmd := newRootCommand()
	cmd.SetArgs(args)
	cmd.SetContext(ctx)

	if _, err := cmd.ExecuteC(); err != nil {
		var usage *usageError
		if errors.As(err, &usage) {
			// Flag parse, stray argument, config or validation error: the
			// package prints its own single error line. Client and server
			// failures already logged via logging.StartupFailed, so Run's
			// error line is only for usage-class errors.
			fmt.Fprintf(os.Stderr, "mcp-opensearch: %v\n", err)
			return 2
		}
		// Client construction or server failure: already logged by
		// logging.StartupFailed inside runE. No second line here.
		return 1
	}
	return 0
}

// usageError marks errors that are usage or configuration problems: the exit
// code is 2. Everything else that reaches Run's error path is a runtime
// failure, exited with 1.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// newRootCommand builds the root command. Run uses it once per process; tests
// build the same command, so the flag surface has a single source. The
// version template prints the prebuilt version string verbatim: cobra's
// template data is the *Command itself ({{.Version}}, no runtime field), so
// {{.GoVersion}} does not exist and the full line is built here instead.
func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "mcp-opensearch",
		// Inline: the error is a *usageError (exit 2), unlike cobra.NoArgs.
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return &usageError{fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())}
			}
			return nil
		},
		// The package prints its own single error line, so cobra's usage and
		// error printing is silenced — one owner of the error text.
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       buildinfo.Version,
		// Inline: the whole post-parse flow. Usage-class errors (config/validate)
		// return *usageError (exit 2); client/server failures log through
		// logging.StartupFailed and return plain errors (exit 1).
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			cfg, err := loadConfig(cmd)
			if err != nil {
				return &usageError{err}
			}

			// The logger is built from the resolved level and format. An unknown level
			// falls back to info inside logging.New, so a misspelled log_level still
			// reaches Validate, which is what names the setting.
			log := logging.New(os.Stderr, cfg.Server.LogLevel, cfg.Server.LogFormat)

			if err := cfg.Validate(); err != nil {
				return &usageError{err}
			}

			// The client is built after validation, once, here: New re-validates the
			// URLs it is given (it is exported and callable without the config layer)
			// and reads the certificate files, so a failure names the setting instead
			// of surfacing as a dial error on the first request.
			//
			// New itself makes no request, so building the client cannot fail or delay
			// startup on an unreachable cluster: the probe below is the first thing
			// that touches the cluster.
			c, err := client.New(ctx, cfg.OpenSearch, log)
			if err != nil {
				logging.StartupFailed(log, err)
				return err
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
			// Tool count 47 is the registry catalog size (indices 11 + cluster 8 +
			// search 19 + core 2 + agentic memory 7); the visibility policy filters
			// what a deployment serves — the default core_tools set is 9. The
			// categories count is the user-defined categories this deployment
			// configured; the built-in seven are not deployment state, so they are
			// never counted.
			logging.ConfigLoaded(log, cfg.Server.Transport, 47, 0)

			srv := mcpserver.New(mcpserver.Config{
				Transport:                  cfg.Server.Transport,
				Host:                       cfg.Server.Host,
				Port:                       cfg.Server.Port,
				Tools:                      cfg.Tools,
				Version:                    version,
				DisableLocalhostProtection: cfg.Server.DisableLocalhostProtection,
			}, log, c)
			if err := srv.Run(ctx); err != nil {
				logging.StartupFailed(log, err)
				return err
			}
			return nil
		},
	}
	// Byte-exact to fmt.Printf("mcp-opensearch %s (%s)\n", Version, runtime.Version()):
	// the full string is built at construction because cobra has no template
	// field for the Go version.
	cmd.SetVersionTemplate("mcp-opensearch " + buildinfo.Version + " (" + runtime.Version() + ")\n")
	cmd.Flags().String("config", "", "path to the TOML configuration file")
	// Wrap flag-parse errors in usageError so Run maps them to exit 2.
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return &usageError{err}
	})
	return cmd
}

// loadConfig resolves the configuration: the TOML file --config names, decoded
// over Defaults, or Defaults alone when no file is named. It is separate from
// Run so the chain is testable without serving; the seam is now a cobra command.
//
// The file is decoded over the defaults, not instead of them: Load seeds its
// decode from Defaults(), so a file that lists only what differs keeps every
// default it does not mention.
func loadConfig(cmd *cobra.Command) (config.Config, error) {
	if path, _ := cmd.Flags().GetString("config"); path != "" {
		return config.Load(path)
	}
	return config.Defaults(), nil
}

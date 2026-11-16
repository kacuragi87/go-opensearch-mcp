package cli

import (
	"os"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/kacuragi87/go-opensearch-mcp/internal/mcpserver"
	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
	"github.com/spf13/cobra"
)

// Deps carries what the command needs from the rest of the program. It is
// distinct from mcpserver.Deps even where it holds the same things: this type is
// the CLI's seam for tests, and growing it must not change the server's
// constructor.
type Deps struct{}

// NewRootCommand is the single exported entry point for the command tree: it
// builds the tree, binds the flag surface to it, and points RunE at the startup
// path. The flag values are locals captured by the closure rather than a field
// on Deps: Deps is copied by value, so a field written here would be invisible
// to the caller, and a pointer field would let a caller rebind flags on a tree
// that already owns them.
func NewRootCommand(deps Deps) *cobra.Command {
	root := newRootCommand()
	flags := Flags(root.Flags())
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		return runServer(cmd, deps, flags)
	}
	return root
}

// newRootCommand builds the tree itself: names, usage text, argument policy,
// silence flags, version template and the flag-error mapping. It is separate
// from NewRootCommand so that the parts which do not depend on Deps can be
// extended without growing the exported signature.
func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "mcp-opensearch",
		Short: "MCP server for OpenSearch",
		Long: "MCP server for OpenSearch.\n\n" +
			"Speaks the Model Context Protocol over stdio (default) or streamable HTTP.",
		// A stray positional argument is a usage error, so it must exit 2 like an
		// unknown flag. cobra returns the Args error without passing through
		// FlagErrorFunc, so the classification has to happen here.
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.NoArgs(cmd, args); err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// {{.Version}} rather than the constant: fang.WithVersion sets that field, and
	// a hard-coded string here would make the option dead weight and hide a
	// dropped -ldflags value behind a template that still looked right.
	root.SetVersionTemplate("mcp-opensearch {{.Version}} (" + buildinfo.GoVersion() + ")\n")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &ExitError{Code: 2, Err: err}
	})
	return root
}

// runServer resolves the configuration, logs the env warnings, validates the
// result and then serves the MCP server over the configured transport. It
// returns when the command's context is cancelled — the context fang cancels on
// SIGINT/SIGTERM — so graceful shutdown needs no signal handling here.
func runServer(cmd *cobra.Command, deps Deps, flags *FlagValues) error {
	cfg, warnings, err := loadConfig(flags, os.LookupEnv)
	if err != nil {
		return err
	}

	// The logger is built from the resolved level, so --log-level error
	// silences these warnings along with everything else: the flag winning over
	// the file has to mean the whole logging policy, not just the level of the
	// records someone remembered to route through slog.
	//
	// The writer is the command's stderr, not os.Stderr. Two reasons: fang wraps
	// cmd.ErrOrStderr() for the styled error handler, so one ownership rule
	// covers logging and errors, and a test that installs a buffer with SetErr
	// has to see the warnings (TestRunServerWarningsPrecedeValidation).
	//
	// Emitting before validation is load-bearing: a migrated manifest whose URL
	// is also missing has to show both the "not ported" warning and the
	// validation error, not just the latter.
	log := logging.New(cmd.ErrOrStderr(), cfg.Server.LogLevel, cfg.Server.LogFormat)
	for _, w := range warnings {
		log.Warn(w)
	}

	if err := cfg.Validate(); err != nil {
		return &ExitError{Code: 2, Err: err}
	}

	// The client is built after validation, once, here: New re-validates the
	// URLs it is given (it is exported and callable without the config layer)
	// and reads the certificate files, so a failure names the setting instead
	// of surfacing as a dial error on the first request.
	//
	// New makes no request, so an unreachable cluster cannot fail or delay
	// startup here; readiness is not gated on the cluster answering.
	client, err := opensearch.New(cfg.OpenSearch, nil)
	if err != nil {
		logging.StartupFailed(log, err)
		return err // exit 1: a runtime failure, not a usage error
	}
	// Deferred, not called at the end: every exit path after this point —
	// including Run's own errors — must release the client's idle connections.
	defer client.Close()

	// Nothing is written on success. In stdio mode stdout is the JSON-RPC
	// channel (spec §6, "Output discipline"), so any startup banner here would
	// be protocol corruption.
	//
	// The tool count is the number mcpserver registers (ListIndexTool, so 1);
	// keep it in sync with mcpserver's registerTools list. The category count is
	// 0 until the policy slice lands a filter matrix.
	logging.ConfigLoaded(log, cfg.Server.Transport, 1, 0)
	err = mcpserver.Run(cmd.Context(), mcpserver.Deps{
		Config: cfg,
		Log:    log,
		In:     cmd.InOrStdin(),
		Out:    cmd.OutOrStdout(),
		Client: client,
	})
	if err != nil {
		logging.StartupFailed(log, err)
		return err // exit 1: a runtime failure, not a usage error
	}
	return nil
}

// loadConfig resolves the three configuration sources in precedence order — file,
// then env, then flags — and returns the result with the env warnings. It is
// separate from runServer for two reasons: precedence is the whole deliverable
// of this task and is untestable through a stdout banner, and the environment is
// a parameter so a test can be hermetic on a machine that exports OPENSEARCH_*.
//
// Precedence is the order of these calls and nothing else: Load writes the file
// over the defaults, ApplyEnvStrict overwrites with env, Apply overwrites with
// flags. No step merges, so "env replaces the list" needs no special case, and a
// flag the user did not set cannot undo an env value.
func loadConfig(flags *FlagValues, lookup func(string) (string, bool)) (config.Config, []string, error) {
	cfg := config.Defaults()
	if path := *flags.ConfigPath; path != "" {
		loaded, err := config.Load(path)
		if err != nil {
			return config.Config{}, nil, &ExitError{Code: 2, Err: err}
		}
		cfg = loaded
	}
	warnings, err := config.ApplyEnvStrict(&cfg, lookup)
	if err != nil {
		return config.Config{}, nil, &ExitError{Code: 2, Err: err}
	}
	flags.Apply(&cfg)
	return cfg, warnings, nil
}

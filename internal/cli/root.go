package cli

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/spf13/cobra"
)

// Deps carries what the command needs from the rest of the program. It is
// empty in this task; Task 6 adds the config, logger and server.
type Deps struct{}

// NewRootCommand is the single exported entry point for the command tree. Task 4
// adds the flag binding and Task 6 the RunE that starts the server.
func NewRootCommand(deps Deps) *cobra.Command {
	_ = deps
	return newRootCommand()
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
		Args:          cobra.NoArgs,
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

package mcpserver

import (
	"io"
	"log/slog"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Deps is what Run and New need from the rest of the program. A field appears
// when a transport or a hook is about to read it: Log is here because Task 17
// hands it to the metrics listener, and adding fields as the readers arrive
// keeps every field covered by a test.
//
// In and Out are the stdio streams rather than os.Stdin/os.Stdout so a test can
// drive a whole session through buffers; nil means the process's own streams, so
// production wiring stays implicit.
//
// Client is the cluster connection; nil means "no client". nil is a legal state
// every test that does not construct one runs in, so any code that reads the
// field must nil-check first rather than assume the production wiring.
type Deps struct {
	Config config.Config
	Log    *slog.Logger
	In     io.Reader
	Out    io.Writer
	Client *opensearch.Client
}

// New builds the MCP server: one construction site, so Run never has to reopen a
// value it already holds and there is exactly one place where capabilities are
// added.
//
// The import is aliased mcpgo because this package is itself named mcpserver:
// calling mcpserver.NewMCPServer inside package mcpserver reads like a self-call.
func New(deps Deps) *mcpgo.MCPServer {
	return mcpgo.NewMCPServer(
		"mcp-opensearch",
		buildinfo.Version,
		// No tool or resource is registered until stage 3, so tools/list must
		// answer with an empty list rather than an error; listChanged stays false
		// because nothing will ever be added at runtime.
		mcpgo.WithToolCapabilities(false),
		// Recovery keeps a panicking tool handler from taking the session with it.
		// It wraps handlers, not the transport, and is a no-op until stage 3
		// registers the first tool.
		mcpgo.WithRecovery(),
		// WithLogging is what makes logging/setLevel answer {} instead of
		// -32601: clients send it as a separate request after initialize, and a
		// refusal there is a capability mismatch they did not ask for.
		mcpgo.WithLogging(),
		// Route the library's own records through the configured logger rather
		// than letting it fall back to slog.Default(), which ignores --log-level
		// and --log-format. nil is safe: the library treats it as "no request
		// logger" instead of installing a default.
		mcpgo.WithLogger(deps.Log),
	)
}

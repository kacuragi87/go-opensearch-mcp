// Package hooks builds the mcp-go hook aggregate for one server. It is thin on
// purpose: the counter logic lives in metrics, the tool-call log records in
// logging, and this package only glues the two into one *mcpgo.Hooks that
// mcpserver.New hands to WithHooks.
//
// The sub-package names are metrics and logging, matching the domain packages
// they feed; the import paths disambiguate (internal/mcpserver/hooks/metrics
// vs internal/metrics), so no alias is needed.
package hooks

import (
	"log/slog"

	"github.com/kacuragi87/go-opensearch-mcp/internal/mcpserver/hooks/logging"
	hookmetrics "github.com/kacuragi87/go-opensearch-mcp/internal/mcpserver/hooks/metrics"
	"github.com/kacuragi87/go-opensearch-mcp/internal/metrics"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// New builds ONE Hooks value carrying both groups: the metric counters fed by
// m and the tool-call log records emitted through log. The two groups share
// the slices (OnAfterCallTool, OnError), so mcp-go fires both kinds per call.
func New(m *metrics.Metrics, log *slog.Logger) *mcpgo.Hooks {
	return merge(hookmetrics.Hooks(m), logging.Hooks(log))
}

// merge concatenates the hook slices of each src into one *mcpgo.Hooks, so
// mcp-go fires all groups' hooks per request. The slices are exported on
// mcpgo.Hooks, so this is a plain append per field — no reflection, no magic.
// Variadic so callers can merge any number of sources in one call.
func merge(src ...*mcpgo.Hooks) *mcpgo.Hooks {
	out := &mcpgo.Hooks{}
	for _, s := range src {
		out.OnAfterInitialize = append(out.OnAfterInitialize, s.OnAfterInitialize...)
		out.OnAfterListTools = append(out.OnAfterListTools, s.OnAfterListTools...)
		out.OnAfterListResources = append(out.OnAfterListResources, s.OnAfterListResources...)
		out.OnAfterListPrompts = append(out.OnAfterListPrompts, s.OnAfterListPrompts...)
		out.OnAfterCallTool = append(out.OnAfterCallTool, s.OnAfterCallTool...)
		out.OnAfterGetPrompt = append(out.OnAfterGetPrompt, s.OnAfterGetPrompt...)
		out.OnAfterReadResource = append(out.OnAfterReadResource, s.OnAfterReadResource...)
		out.OnError = append(out.OnError, s.OnError...)
		out.OnBeforeCallTool = append(out.OnBeforeCallTool, s.OnBeforeCallTool...)
	}
	return out
}

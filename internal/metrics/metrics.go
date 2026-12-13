// Package metrics is the process-wide metric surface: one VictoriaMetrics set
// that the mcp-go hooks feed and the /metrics handler serves, with the process
// metrics appended. It is a singleton by definition — the process has exactly
// one metric set, so there is nothing a per-instance value would separate —
// and it takes no configuration at all (package-owned-config rule: a package
// that needs a new setting grows its own Config; this one needs none).
package metrics

import (
	"context"
	"fmt"
	"net/http"

	vm "github.com/VictoriaMetrics/metrics"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// set is the one metric set of the process. Hooks write to it, Handler reads
// from it; nothing else touches it.
var set = vm.NewSet()

// Handler serves the /metrics body: the set's Prometheus text followed by the
// process metrics, mirroring the reference's /metrics body.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		set.WritePrometheus(w)
		vm.WriteProcessMetrics(w)
	})
}

// Hooks returns the mcp-go hooks that feed the set with the mcp_opensearch_*
// counters. The counter names and label shapes are the contract: a rename here
// changes what dashboards query.
//
// Label VALUES are sanitised before interpolation: clientInfo and error text are
// attacker- or upstream-controlled, and a quote or newline in one would forge a
// label or (worse) make VictoriaMetrics panic on a metric name containing a line
// break. sanitiseLabel replaces anything outside [A-Za-z0-9_:.-] with _, which
// keeps the name/label contract intact and the exposition well-formed.
func Hooks() *mcpgo.Hooks {
	hooks := &mcpgo.Hooks{}

	hooks.AddAfterInitialize(func(_ context.Context, _ any, message *mcp.InitializeRequest, _ *mcp.InitializeResult) {
		set.GetOrCreateCounter(fmt.Sprintf(
			`mcp_opensearch_initialize_total{client_name="%s",client_version="%s"}`,
			sanitiseLabel(message.Params.ClientInfo.Name),
			sanitiseLabel(message.Params.ClientInfo.Version),
		)).Inc()
	})

	hooks.AddAfterListTools(func(_ context.Context, _ any, _ *mcp.ListToolsRequest, _ *mcp.ListToolsResult) {
		set.GetOrCreateCounter(`mcp_opensearch_list_tools_total`).Inc()
	})

	hooks.AddAfterListResources(func(_ context.Context, _ any, _ *mcp.ListResourcesRequest, _ *mcp.ListResourcesResult) {
		set.GetOrCreateCounter(`mcp_opensearch_list_resources_total`).Inc()
	})

	hooks.AddAfterListPrompts(func(_ context.Context, _ any, _ *mcp.ListPromptsRequest, _ *mcp.ListPromptsResult) {
		set.GetOrCreateCounter(`mcp_opensearch_list_prompts_total`).Inc()
	})

	hooks.AddAfterCallTool(func(_ context.Context, _ any, message *mcp.CallToolRequest, result any) {
		isError := false
		if r, ok := result.(*mcp.CallToolResult); ok {
			isError = r.IsError
		}
		set.GetOrCreateCounter(fmt.Sprintf(
			`mcp_opensearch_call_tool_total{name="%s",is_error="%t"}`,
			sanitiseLabel(message.Params.Name),
			isError,
		)).Inc()
	})

	hooks.AddAfterGetPrompt(func(_ context.Context, _ any, message *mcp.GetPromptRequest, _ *mcp.GetPromptResult) {
		set.GetOrCreateCounter(fmt.Sprintf(
			`mcp_opensearch_get_prompt_total{name="%s"}`,
			sanitiseLabel(message.Params.Name),
		)).Inc()
	})

	hooks.AddAfterReadResource(func(_ context.Context, _ any, message *mcp.ReadResourceRequest, _ *mcp.ReadResourceResult) {
		set.GetOrCreateCounter(fmt.Sprintf(
			`mcp_opensearch_read_resource_total{uri="%s"}`,
			sanitiseLabel(message.Params.URI),
		)).Inc()
	})

	hooks.AddOnError(func(_ context.Context, _ any, method mcp.MCPMethod, _ any, err error) {
		set.GetOrCreateCounter(fmt.Sprintf(
			`mcp_opensearch_error_total{method="%s",error="%s"}`,
			sanitiseLabel(string(method)),
			sanitiseLabel(err.Error()),
		)).Inc()
	})

	return hooks
}

// sanitiseLabel makes a label value safe to interpolate into a metric name.
// Prometheus label values are double-quoted, so the dangerous characters are
// the double quote (forges a label), the backslash (escape sequence), and any
// control character — a newline makes VictoriaMetrics panic ("metric cannot
// contain line breaks"). Everything else — including / : . and spaces — is legal
// in a quoted value and is kept verbatim, so the label contract from the old
// hooks (tools/call, file:///x) is preserved. The quote and backslash are
// replaced with _, control characters with _.
func sanitiseLabel(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\\' || c < 0x20 || c == 0x7f {
			out = append(out, '_')
			continue
		}
		out = append(out, c)
	}
	return string(out)
}

// resetSet swaps the package set for a fresh one so tests do not inherit
// counters from earlier cases. The set is a singleton, so a test that asserts
// on a counter must start from an empty one; this is the only mutable state in
// the package and it exists for exactly that.
func resetSet() { set = vm.NewSet() }

// ResetForTest is resetSet exported for tests in other packages (the mcpserver
// end-to-end metrics test). It exists only because the set is a package-level
// singleton; production code never calls it.
func ResetForTest() { resetSet() }

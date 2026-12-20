// Package metrics feeds the mcp_opensearch_* counters into a metrics set.
// The counter names and label shapes are the contract: a rename here changes
// what dashboards query. The package owns the hook wiring and the label
// sanitisation, so internal/metrics stays free of mcp-go types.
//
// Counters fed by the hooks below:
//
//	mcp_opensearch_initialize_total{client_name,client_version}
//	mcp_opensearch_list_tools_total
//	mcp_opensearch_list_resources_total
//	mcp_opensearch_list_prompts_total
//	mcp_opensearch_call_tool_total{name,is_error}
//	mcp_opensearch_get_prompt_total{name}
//	mcp_opensearch_read_resource_total{uri}
//	mcp_opensearch_error_total{method}
//
// Not fed here: mcp_opensearch_write_blocked_total{method} is the one counter
// built outside this package. It is incremented by the write-block callback in
// mcpserver.New, which tools.Register threads to the GenericApi runtime gate;
// the gate calls the callback when it rejects POST/PUT/DELETE/PATCH under
// allow_write=false. The domain never references metrics (package-owned-config
// rule), and the gate only ever passes that closed set of methods, so the
// label value needs no sanitisation.
package metrics

import (
	"context"
	"fmt"

	"github.com/kacuragi87/go-opensearch-mcp/internal/metrics"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Attach wires the counter hooks onto hooks. Call it once per aggregate.
func Hooks(m *metrics.Metrics) *mcpgo.Hooks {
	hooks := &mcpgo.Hooks{}

	hooks.AddAfterInitialize(func(_ context.Context, _ any, message *mcp.InitializeRequest, _ *mcp.InitializeResult) {
		m.Count(fmt.Sprintf(
			`mcp_opensearch_initialize_total{client_name="%s",client_version="%s"}`,
			sanitiseLabel(message.Params.ClientInfo.Name),
			sanitiseLabel(message.Params.ClientInfo.Version),
		))
	})

	hooks.AddAfterListTools(func(_ context.Context, _ any, _ *mcp.ListToolsRequest, _ *mcp.ListToolsResult) {
		m.Count(`mcp_opensearch_list_tools_total`)
	})

	hooks.AddAfterListResources(func(_ context.Context, _ any, _ *mcp.ListResourcesRequest, _ *mcp.ListResourcesResult) {
		m.Count(`mcp_opensearch_list_resources_total`)
	})

	hooks.AddAfterListPrompts(func(_ context.Context, _ any, _ *mcp.ListPromptsRequest, _ *mcp.ListPromptsResult) {
		m.Count(`mcp_opensearch_list_prompts_total`)
	})

	hooks.AddAfterCallTool(func(_ context.Context, _ any, message *mcp.CallToolRequest, result any) {
		isError := false
		if r, ok := result.(*mcp.CallToolResult); ok {
			isError = r.IsError
		}
		m.Count(fmt.Sprintf(
			`mcp_opensearch_call_tool_total{name="%s",is_error="%t"}`,
			sanitiseLabel(message.Params.Name),
			isError,
		))
	})

	hooks.AddAfterGetPrompt(func(_ context.Context, _ any, message *mcp.GetPromptRequest, _ *mcp.GetPromptResult) {
		m.Count(fmt.Sprintf(
			`mcp_opensearch_get_prompt_total{name="%s"}`,
			sanitiseLabel(message.Params.Name),
		))
	})

	hooks.AddAfterReadResource(func(_ context.Context, _ any, message *mcp.ReadResourceRequest, _ *mcp.ReadResourceResult) {
		m.Count(fmt.Sprintf(
			`mcp_opensearch_read_resource_total{uri="%s"}`,
			sanitiseLabel(message.Params.URI),
		))
	})

	hooks.AddOnError(func(_ context.Context, _ any, method mcp.MCPMethod, _ any, err error) {
		// Count by method only. err.Error() would create unbounded cardinality:
		// every distinct error message becomes a new series. The method is the
		// stable dimension; the error detail belongs in the log, not the metric.
		m.Count(fmt.Sprintf(
			`mcp_opensearch_error_total{method="%s"}`,
			sanitiseLabel(string(method)),
		))
	})

	return hooks
}

// sanitiseLabel makes a label value safe to interpolate into a metric name.
// Prometheus label values are double-quoted, so the dangerous characters are
// the double quote (forges a label), the backslash (escape sequence), and any
// control character — a newline makes VictoriaMetrics panic ("metric cannot
// contain line breaks"). Everything else — including / : . and spaces — is
// legal in a quoted value and is kept verbatim, so the label contract from the
// old hooks (tools/call, file:///x) is preserved. The quote and backslash are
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

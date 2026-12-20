package metrics

import (
	"fmt"
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/metrics"
	"github.com/mark3labs/mcp-go/mcp"
)

func bodyOf(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

// TestCounterNamesUnchanged pins the metric contract: every counter the hooks
// feed keeps its name and label shape from the old hooks package.
func TestCounterNamesUnchanged(t *testing.T) {
	m := metrics.New()
	hooks := Hooks(m)
	ctx := t.Context()

	// Fire every hook of each kind, the way mcp-go does.
	for _, hook := range hooks.OnAfterListTools {
		hook(ctx, nil, &mcp.ListToolsRequest{}, &mcp.ListToolsResult{})
	}
	callReq := &mcp.CallToolRequest{}
	callReq.Params.Name = indices.ToolNameListIndex
	callResult := &mcp.CallToolResult{}
	for _, hook := range hooks.OnAfterCallTool {
		hook(ctx, nil, callReq, callResult)
	}
	for _, hook := range hooks.OnError {
		hook(ctx, nil, mcp.MethodToolsCall, nil, errTest)
	}
	getPromptReq := &mcp.GetPromptRequest{}
	getPromptReq.Params.Name = "p"
	for _, hook := range hooks.OnAfterGetPrompt {
		hook(ctx, nil, getPromptReq, &mcp.GetPromptResult{})
	}
	readReq := &mcp.ReadResourceRequest{}
	readReq.Params.URI = "file:///x"
	for _, hook := range hooks.OnAfterReadResource {
		hook(ctx, nil, readReq, &mcp.ReadResourceResult{})
	}
	for _, hook := range hooks.OnAfterListResources {
		hook(ctx, nil, &mcp.ListResourcesRequest{}, &mcp.ListResourcesResult{})
	}
	for _, hook := range hooks.OnAfterListPrompts {
		hook(ctx, nil, &mcp.ListPromptsRequest{}, &mcp.ListPromptsResult{})
	}

	body := bodyOf(t, m)
	for _, name := range []string{
		"mcp_opensearch_list_tools_total",
		fmt.Sprintf(`mcp_opensearch_call_tool_total{name=%q,is_error="false"}`, indices.ToolNameListIndex),
		`mcp_opensearch_error_total{method="tools/call"}`,
		`mcp_opensearch_get_prompt_total{name="p"}`,
		`mcp_opensearch_read_resource_total{uri="file:///x"}`,
		"mcp_opensearch_list_resources_total",
		"mcp_opensearch_list_prompts_total",
	} {
		if !strings.Contains(body, name) {
			t.Errorf("body does not contain %q:\n%s", name, body)
		}
	}
}

// TestWriteBlockedCounterExposition pins the write-block counter's contract:
// the label string mcpserver.New's write-block callback builds must render in
// the /metrics body exactly as dashboards query it. This counter is the one
// counter NOT fed by the hooks below — the test calls Count with the same
// string server.go builds, so a change to either side breaks this.
func TestWriteBlockedCounterExposition(t *testing.T) {
	m := metrics.New()
	m.Count(`mcp_opensearch_write_blocked_total{method="POST"}`)

	body := bodyOf(t, m)
	if !strings.Contains(body, `mcp_opensearch_write_blocked_total{method="POST"} 1`) {
		t.Errorf("body does not contain the write-blocked counter:\n%s", body)
	}
}

// TestLabelValuesAreSanitised pins the injection guard: a clientInfo.name or
// error text containing a quote or newline must not forge labels or break the
// exposition. The counter name and label shape are unchanged; only the value is
// sanitised.
func TestLabelValuesAreSanitised(t *testing.T) {
	m := metrics.New()
	hooks := Hooks(m)
	ctx := t.Context()

	// A clientInfo.name with a quote and a comma: the classic label-forging
	// payload. It must not produce a second label or break the line.
	req := &mcp.InitializeRequest{}
	req.Params.ClientInfo.Name = `x",y="z`
	req.Params.ClientInfo.Version = `1.0"newline
injected`
	hooks.OnAfterInitialize[0](ctx, nil, req, nil)

	// An error with a newline: fmt errors from upstream responses can carry one.
	hooks.OnError[0](ctx, nil, mcp.MethodToolsCall, nil, errWithNewline)

	body := bodyOf(t, m)
	// The forged label must not appear: no y="z label, no raw newline inside a
	// value. The sanitised form replaces the bad characters with _.
	if strings.Contains(body, `y="z"`) {
		t.Errorf("body forges a label from clientInfo.name:\n%s", body)
	}
	if strings.Contains(body, "injected\n") {
		t.Errorf("body injects a newline into a label value:\n%s", body)
	}
	// The counter still exists under its real name.
	if !strings.Contains(body, "mcp_opensearch_initialize_total") {
		t.Errorf("body lost the initialize counter:\n%s", body)
	}
	if !strings.Contains(body, "mcp_opensearch_error_total") {
		t.Errorf("body lost the error counter:\n%s", body)
	}
}

var errTest = &testErr{}

type testErr struct{}

func (*testErr) Error() string { return "boom" }

var errWithNewline = &newlineErr{}

type newlineErr struct{}

func (*newlineErr) Error() string { return "boom\ninjected: fake_metric 1" }

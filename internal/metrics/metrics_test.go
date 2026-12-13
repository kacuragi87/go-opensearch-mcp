package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// fireInitialize runs the after-initialize hook the way mcp-go does: the hook
// slice is exported, so the test invokes it directly with a request carrying
// the clientInfo the counter labels read.
func fireInitialize(t *testing.T) {
	t.Helper()
	h := Hooks()
	if len(h.OnAfterInitialize) != 1 {
		t.Fatalf("OnAfterInitialize has %d hooks; want 1", len(h.OnAfterInitialize))
	}
	req := &mcp.InitializeRequest{}
	req.Params.ClientInfo.Name = "test"
	req.Params.ClientInfo.Version = "1.0"
	h.OnAfterInitialize[0](context.Background(), nil, req, nil)
}

func bodyOf(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func TestHandlerServesHookCounters(t *testing.T) {
	resetSet()
	fireInitialize(t)

	body := bodyOf(t, Handler())
	want := `mcp_opensearch_initialize_total{client_name="test",client_version="1.0"} 1`
	if !strings.Contains(body, want) {
		t.Errorf("body does not contain %q:\n%s", want, body)
	}
}

func TestHandlerIncludesProcessMetrics(t *testing.T) {
	resetSet()
	body := bodyOf(t, Handler())
	if !strings.Contains(body, "process_") {
		t.Errorf("body has no process metrics:\n%s", body)
	}
}

// TestHooksCounterNamesUnchanged pins the metric contract: every counter the
// hooks feed keeps its name and label shape from the old hooks package.
func TestHooksCounterNamesUnchanged(t *testing.T) {
	resetSet()
	h := Hooks()
	ctx := context.Background()

	if len(h.OnAfterListTools) == 1 {
		h.OnAfterListTools[0](ctx, nil, &mcp.ListToolsRequest{}, &mcp.ListToolsResult{})
	}
	if len(h.OnAfterCallTool) == 1 {
		req := &mcp.CallToolRequest{}
		req.Params.Name = "ListIndexTool"
		h.OnAfterCallTool[0](ctx, nil, req, &mcp.CallToolResult{})
	}
	if len(h.OnError) == 1 {
		h.OnError[0](ctx, nil, mcp.MethodToolsCall, nil, errTest)
	}
	if len(h.OnAfterGetPrompt) == 1 {
		req := &mcp.GetPromptRequest{}
		req.Params.Name = "p"
		h.OnAfterGetPrompt[0](ctx, nil, req, &mcp.GetPromptResult{})
	}
	if len(h.OnAfterReadResource) == 1 {
		req := &mcp.ReadResourceRequest{}
		req.Params.URI = "file:///x"
		h.OnAfterReadResource[0](ctx, nil, req, &mcp.ReadResourceResult{})
	}
	if len(h.OnAfterListResources) == 1 {
		h.OnAfterListResources[0](ctx, nil, &mcp.ListResourcesRequest{}, &mcp.ListResourcesResult{})
	}
	if len(h.OnAfterListPrompts) == 1 {
		h.OnAfterListPrompts[0](ctx, nil, &mcp.ListPromptsRequest{}, &mcp.ListPromptsResult{})
	}

	body := bodyOf(t, Handler())
	for _, name := range []string{
		"mcp_opensearch_list_tools_total",
		`mcp_opensearch_call_tool_total{name="ListIndexTool",is_error="false"}`,
		`mcp_opensearch_error_total{method="tools/call",error="boom"}`,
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

var errTest = &testErr{}

type testErr struct{}

func (*testErr) Error() string { return "boom" }

// compile-time check that Hooks returns the mcp-go hooks type.
var _ *mcpgo.Hooks = Hooks()

// TestHookLabelValuesAreSanitised pins the injection guard: a clientInfo.name
// or error text containing a quote or newline must not forge labels or break
// the exposition. The counter name and label shape are unchanged; only the
// value is sanitised.
func TestHookLabelValuesAreSanitised(t *testing.T) {
	resetSet()
	h := Hooks()
	ctx := context.Background()

	// A clientInfo.name with a quote and a comma: the classic label-forging
	// payload. It must not produce a second label or break the line.
	req := &mcp.InitializeRequest{}
	req.Params.ClientInfo.Name = `x",y="z`
	req.Params.ClientInfo.Version = `1.0"newline
injected`
	h.OnAfterInitialize[0](ctx, nil, req, nil)

	// An error with a newline: fmt errors from upstream responses can carry one.
	h.OnError[0](ctx, nil, mcp.MethodToolsCall, nil, errWithNewline)

	body := bodyOf(t, Handler())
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

var errWithNewline = &newlineErr{}

type newlineErr struct{}

func (*newlineErr) Error() string { return "boom\ninjected: fake_metric 1" }

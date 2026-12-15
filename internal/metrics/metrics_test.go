package metrics

import (
	"fmt"
	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	vm "github.com/VictoriaMetrics/metrics"
)

func bodyOf(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

// TestHandlerServesCountedMetrics pins that Count writes to the set and
// Handler serves it: the counter the hooks feed appears in the exposition.
func TestHandlerServesCountedMetrics(t *testing.T) {
	m := New()
	m.Count(`mcp_opensearch_initialize_total{client_name="test",client_version="1.0"}`)

	body := bodyOf(t, m.Handler())
	want := `mcp_opensearch_initialize_total{client_name="test",client_version="1.0"} 1`
	if !strings.Contains(body, want) {
		t.Errorf("body does not contain %q:\n%s", want, body)
	}
}

func TestHandlerIncludesProcessMetrics(t *testing.T) {
	m := New()
	body := bodyOf(t, m.Handler())
	if !strings.Contains(body, "process_") {
		t.Errorf("body has no process metrics:\n%s", body)
	}
}

// TestCountAccumulates pins that Count is additive: two calls to the same
// name report 2, not two separate 1s.
func TestCountAccumulates(t *testing.T) {
	m := New()
	m.Count("mcp_opensearch_list_tools_total")
	m.Count("mcp_opensearch_list_tools_total")

	body := bodyOf(t, m.Handler())
	if !strings.Contains(body, "mcp_opensearch_list_tools_total 2") {
		t.Errorf("counter did not accumulate:\n%s", body)
	}
}

// TestNewIsolation pins that two Metrics values never share counters — the
// property that replaced the singleton's reset hook.
func TestNewIsolation(t *testing.T) {
	a := New()
	b := New()
	a.Count("mcp_opensearch_list_tools_total")

	if strings.Contains(bodyOf(t, b.Handler()), "mcp_opensearch_list_tools_total 1") {
		t.Error("a second Metrics value inherited a counter from the first")
	}
}

// TestCountSanitisedName pins the exposition shape the hooks rely on: the
// name passed to Count is used verbatim, labels included.
func TestCountSanitisedName(t *testing.T) {
	m := New()
	m.Count(fmt.Sprintf(`mcp_opensearch_call_tool_total{name=%q,is_error="false"}`, indices.ToolNameListIndex))

	body := bodyOf(t, m.Handler())
	want := fmt.Sprintf(`mcp_opensearch_call_tool_total{name=%q,is_error="false"} 1`, indices.ToolNameListIndex)
	if !strings.Contains(body, want) {
		t.Errorf("body does not contain %q:\n%s", want, body)
	}
}

// compile-time check that the set type is the one VictoriaMetrics serves.
var _ = vm.NewSet

package cluster

import (
	"strings"
	"testing"
)

func TestGetQueryInsightsTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_insights/top_queries": `{"top_queries":[]}`})
	text, isError := call(t, toolGetQueryInsightsHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Query insights from /_insights/top_queries endpoint:\n{\"top_queries\":[]}"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

// TestGetQueryInsightsToolVersionGate pins Review Focus 3: the 2.12.0 gate —
// 2.11.0 is rejected, 2.12.0 succeeds, and a failed probe fails open so the
// request runs and its own error surfaces.
func TestGetQueryInsightsToolVersionGate(t *testing.T) {
	t.Run("below", func(t *testing.T) {
		fc := startCluster(t, "2.11.0", map[string]string{"/_insights/top_queries": `{}`})
		text, isError := call(t, toolGetQueryInsightsHandler, fc.client(t), nil)
		if !isError || !strings.Contains(text, "below the required 2.12.0") {
			t.Errorf("text = %q, isError = %v; want the version gate error", text, isError)
		}
	})
	t.Run("at", func(t *testing.T) {
		fc := startCluster(t, "2.12.0", map[string]string{"/_insights/top_queries": `{}`})
		text, isError := call(t, toolGetQueryInsightsHandler, fc.client(t), nil)
		if isError {
			t.Errorf("tool error: %s", text)
		}
	})
	t.Run("probe failure fails open", func(t *testing.T) {
		// The version probe answers 500: CheckVersion fails open, the tool
		// runs, and the insights call's own error surfaces as a tool error.
		fc := startCluster(t, "", map[string]string{})
		c, err := clientNewVersionBroken(t, fc)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer c.Close()
		text, isError := call(t, toolGetQueryInsightsHandler, c, nil)
		if !isError {
			t.Errorf("text = %q; want a tool error from the failed insights call", text)
		}
	})
}

func TestGetQueryInsightsToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetQueryInsightsHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

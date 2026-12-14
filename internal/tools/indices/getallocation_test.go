package indices

import (
	"net/http"
	"testing"
)

func TestGetAllocation(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/allocation", `[]`)
	text, isErr := callAllocation(t, fc.client(t), nil)
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Empty array → the empty message (Python: `if not result`).
	want := "No allocation information found in the cluster."
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetAllocationKeyOrder(t *testing.T) {
	fc := startCluster(t, http.StatusOK, "", "")
	fc.setCatExtra("/_cat/allocation",
		`[{"disk.percent":"3","shards":"0","ip":"10.0.0.1"},{"disk.percent":"5","shards":"2","ip":"10.0.0.2"}]`)
	text, isErr := callAllocation(t, fc.client(t), nil)
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Header must preserve the first row's key order (non-alphabetical).
	want := "Allocation information from /_cat/allocation endpoint:\n" +
		"disk.percent | shards | ip\n" +
		"3 | 0 | 10.0.0.1\n" +
		"5 | 2 | 10.0.0.2\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestGetAllocationNilClientIsToolError(t *testing.T) {
	text, isErr := callAllocation(t, nil, nil)
	if !isErr {
		t.Fatalf("expected tool error, got: %s", text)
	}
}

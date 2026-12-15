package cluster

import (
	"strings"
	"testing"
)

// threeTasks is a _cat/tasks body. The SDK's CatTaskResp decodes start_time
// with the `string` tag (a JSON string holding a number), so the fixture
// answers the string form — matching what the cluster sends for that field.
const threeTasks = `[{"id":"n1:1","action":"search","start_time":"1734264000000"},` +
	`{"id":"n1:2","action":"bulk","start_time":"1734264000001"},` +
	`{"id":"n1:3","action":"refresh","start_time":"1734264000002"}]`

func TestGetLongRunningTasksToolDefaultLimit(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/tasks": threeTasks})
	text, isError := call(t, toolGetLongRunningTasksHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Top 3 long-running tasks sorted by running time:\nid | action | start_time\n" +
		"n1:1 | search | 1734264000000\nn1:2 | bulk | 1734264000001\nn1:3 | refresh | 1734264000002\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	last := fc.lastRequest(t)
	if !strings.Contains(last.Query, "s=running_time%3Adesc") {
		t.Errorf("query = %q; want s=running_time:desc (percent-escaped)", last.Query)
	}
}

func TestGetLongRunningTasksToolExplicitLimit(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/tasks": threeTasks})
	text, isError := call(t, toolGetLongRunningTasksHandler, fc.client(t), map[string]any{"limit": 2})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "Top 2 long-running tasks sorted by running time:\nid | action | start_time\n" +
		"n1:1 | search | 1734264000000\nn1:2 | bulk | 1734264000001\n"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

// TestGetLongRunningTasksToolLimitEdges pins Review Focus 4: limit 0 does not
// truncate (Python's falsy check) and a limit above the row count returns all.
func TestGetLongRunningTasksToolLimitEdges(t *testing.T) {
	for name, limit := range map[string]int{"zero": 0, "above": 99} {
		t.Run(name, func(t *testing.T) {
			fc := startCluster(t, "", map[string]string{"/_cat/tasks": threeTasks})
			text, isError := call(t, toolGetLongRunningTasksHandler, fc.client(t), map[string]any{"limit": limit})
			if isError {
				t.Fatalf("tool error: %s", text)
			}
			if !strings.Contains(text, "Top 3 long-running tasks") {
				t.Errorf("text = %q; want all 3 rows (limit %d must not truncate)", text, limit)
			}
		})
	}
}

// TestGetLongRunningTasksToolEmpty pins Review Focus 2: no tasks → the fixed
// message, never an empty table.
func TestGetLongRunningTasksToolEmpty(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/tasks": `[]`})
	text, isError := call(t, toolGetLongRunningTasksHandler, fc.client(t), nil)
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if text != "No tasks found in the cluster." {
		t.Errorf("text = %q; want the no-tasks message", text)
	}
}

func TestGetLongRunningTasksToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetLongRunningTasksHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

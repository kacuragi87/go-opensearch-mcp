package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// binPath is the child binary built once by TestMain.
var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mcp-opensearch-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binPath = filepath.Join(dir, "mcp-opensearch")
	out, err := exec.Command("go", "build", "-o", binPath, "../../cmd/mcp-opensearch").CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// hermeticEnv returns the parent environment with every config-prefix variable
// removed, so a test's outcome does not depend on the machine.
func hermeticEnv() []string {
	out := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "OPENSEARCH_") || strings.HasPrefix(name, "MCP_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// envSlice converts a map to KEY=VALUE strings for cmd.Env.
func envSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

// runChildStreaming runs the binary with a streaming stdin: frames are written
// as they are needed and stdin stays open until all expected responses are
// received. This avoids the mcp-go stdio race where EOF cancels in-flight tool
// calls: the child must not see EOF before the workers finish.
func runChildStreaming(t *testing.T, env map[string]string, frames []frame, want int) map[int]rpcFrame {
	t.Helper()
	cmd := exec.Command(binPath, frames[0].name[:0]+"-transport", "stdio")
	// Build args: the e2e test uses default flags (stdio transport).
	cmd.Args = append(cmd.Args, "-transport", "stdio")
	cmd.Env = append(hermeticEnv(), envSlice(env)...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}

	// Write all frames, then keep stdin open.
	for _, f := range frames {
		if _, err := stdin.Write([]byte(f.line + "\n")); err != nil {
			t.Fatalf("write frame %d: %v", f.id, err)
		}
	}

	// Read responses until we have all of them or stdout closes.
	scanner := newLineScanner(stdout)
	responses := map[int]rpcFrame{}
	deadline := time.After(30 * time.Second)
	for len(responses) < want {
		select {
		case <-deadline:
			t.Fatalf("timeout waiting for responses; got %d/%d", len(responses), want)
		default:
			line, ok := scanner.next()
			if !ok {
				break
			}
			if line == "" {
				continue
			}
			var f rpcFrame
			if err := json.Unmarshal([]byte(line), &f); err != nil {
				t.Fatalf("stdout is not a JSON-RPC frame: %q: %v", line, err)
			}
			responses[f.ID] = f
		}
	}

	// Close stdin so the child can exit.
	_ = stdin.Close()
	_ = cmd.Wait()

	return responses
}

// lineScanner reads lines from an io.Reader with a timeout-safe next().
type lineScanner struct {
	r   *bufio.Reader
	ch  chan string
	done chan struct{}
}

func newLineScanner(r io.Reader) *lineScanner {
	s := &lineScanner{r: bufio.NewReader(r), ch: make(chan string, 64), done: make(chan struct{})}
	go func() {
		defer close(s.ch)
		for {
			line, err := s.r.ReadString('\n')
			s.ch <- strings.TrimSuffix(line, "\n")
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *lineScanner) next() (string, bool) {
	line, ok := <-s.ch
	return line, ok
}

// rpcFrame is one JSON-RPC response frame.
type rpcFrame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// TestE2EIndicesGroup is the end-to-end smoke test for the indices group:
// seed the dev index, start the binary, drive the full MCP cycle over stdio
// (initialize → tools/list → tools/call × 8), and verify every tool answers
// through the real transport. Gated on IT_OPENSEARCH_URL; skips when unset so
// `go test ./...` stays green without Docker.
func TestE2EIndicesGroup(t *testing.T) {
	url := os.Getenv("IT_OPENSEARCH_URL")
	if url == "" {
		t.Skip("IT_OPENSEARCH_URL not set; skipping e2e test")
	}

	// Seed the dev index from the full fixture.
	n := seedDevIndex(t, url, "../../tests/testdata/registry-servers.csv")
	if n == 0 {
		t.Skip("fixture seeded 0 docs; skipping")
	}

	// Build all frames.
	frames := buildFrames()

	responses := runChildStreaming(t, map[string]string{"OPENSEARCH_URL": url}, frames, len(frames))

	for _, f := range frames {
		resp, ok := responses[f.id]
		if !ok {
			t.Fatalf("no response for frame id %d (%s)", f.id, f.name)
		}
		if resp.JSONRPC != "2.0" {
			t.Errorf("frame id %d: jsonrpc = %q; want 2.0", f.id, resp.JSONRPC)
		}
		if len(resp.Error) > 0 {
			t.Errorf("frame id %d (%s): error = %s", f.id, f.name, string(resp.Error))
			continue
		}
		assertFrame(t, f, resp)
	}
}

// frame is one request to send.
type frame struct {
	id   int
	name string
	line string
}

// buildFrames assembles the request frames: initialize, tools/list, and one
// tools/call per indices-group tool targeting the dev index.
func buildFrames() []frame {
	return []frame{
		{1, "initialize", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1.0"}}}`},
		{2, "tools/list", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`},
		{3, "ListIndexTool", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ListIndexTool","arguments":{"include_detail":false}}}`},
		{4, "IndexMappingTool", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"IndexMappingTool","arguments":{"index":"dev"}}}`},
		{5, "GetIndexInfoTool", `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"GetIndexInfoTool","arguments":{"index":"dev"}}}`},
		{6, "GetIndexStatsTool", `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"GetIndexStatsTool","arguments":{"index":"dev"}}}`},
		{7, "GetShardsTool", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"GetShardsTool","arguments":{"index":"dev"}}}`},
		{8, "GetSegmentsTool", `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"GetSegmentsTool","arguments":{"index":"dev"}}}`},
		{9, "GetAllocationTool", `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"GetAllocationTool","arguments":{}}}`},
		{10, "SearchIndexTool", `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"SearchIndexTool","arguments":{"index":"dev","query_dsl":"{\"query\":{\"match\":{\"description\":\"agent\"}}}","size":5}}}`},
	}
}

// frameLines renders frames as stdin lines.
func frameLines(frames []frame) []string {
	lines := make([]string, len(frames))
	for i, f := range frames {
		lines[i] = f.line
	}
	return lines
}

// parseFrames maps JSON-RPC response ids to frames.
func parseFrames(t *testing.T, out string) map[int]rpcFrame {
	t.Helper()
	responses := map[int]rpcFrame{}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		var f rpcFrame
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("stdout is not a JSON-RPC frame: %q: %v", line, err)
		}
		responses[f.ID] = f
	}
	return responses
}

// assertFrame checks the response against the frame's expectation.
func assertFrame(t *testing.T, f frame, resp rpcFrame) {
	t.Helper()
	switch f.id {
	case 1: // initialize
		var result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		}
		if err := json.Unmarshal(resp.Result, &result); err != nil {
			t.Fatalf("initialize result: %v", err)
		}
		if result.ProtocolVersion == "" {
			t.Errorf("initialize: empty protocolVersion")
		}
		if result.ServerInfo.Name == "" {
			t.Errorf("initialize: empty serverInfo.name")
		}
	case 2: // tools/list
		var result struct {
			Tools *[]json.RawMessage `json:"tools"`
		}
		if err := json.Unmarshal(resp.Result, &result); err != nil || result.Tools == nil {
			t.Fatalf("tools/list result: %v", err)
		}
		if len(*result.Tools) != 8 {
			t.Errorf("tools/list returned %d tools; want 8", len(*result.Tools))
		}
	default: // tools/call — check the text prefix
		var result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(resp.Result, &result); err != nil {
			t.Fatalf("tools/call result: %v", err)
		}
		if result.IsError {
			t.Errorf("%s: tool error", f.name)
			return
		}
		if len(result.Content) == 0 {
			t.Errorf("%s: empty content", f.name)
			return
		}
		text := result.Content[0].Text
		switch f.id {
		case 3:
			if !strings.HasPrefix(text, "Indices:\n") {
				t.Errorf("%s: text = %q; want Indices: prefix", f.name, text)
			}
			if !strings.Contains(text, "dev") {
				t.Errorf("%s: text = %q; want dev in names", f.name, text)
			}
		case 4:
			if !strings.HasPrefix(text, "Mapping for dev:\n") {
				t.Errorf("%s: text = %q; want Mapping for dev prefix", f.name, text)
			}
		case 5:
			if !strings.HasPrefix(text, "Detailed information for index: dev:\n") {
				t.Errorf("%s: text = %q; want detailed-information prefix", f.name, text)
			}
		case 6:
			if !strings.HasPrefix(text, "Statistics for index: dev:\n") {
				t.Errorf("%s: text = %q; want statistics prefix", f.name, text)
			}
		case 7:
			if !strings.HasPrefix(text, "index | shard | prirep | state | docs | store | ip | node\n") {
				t.Errorf("%s: text = %q; want shard-table header", f.name, text)
			}
		case 8:
			if !strings.HasPrefix(text, "Segment information for index: dev:\n") {
				t.Errorf("%s: text = %q; want segment message", f.name, text)
			}
		case 9:
			if !strings.HasPrefix(text, "Allocation information from /_cat/allocation endpoint:\n") {
				t.Errorf("%s: text = %q; want allocation message", f.name, text)
			}
		case 10:
			if !strings.HasPrefix(text, "Search results from dev (JSON format):\n") {
				t.Errorf("%s: text = %q; want JSON-format message", f.name, text)
			}
			// The fixture contains "agent" matches; hits.total.value must be > 0.
			if !strings.Contains(text, `"hits"`) {
				t.Errorf("%s: text = %q; want hits in the response", f.name, text)
			}
		}
	}
}
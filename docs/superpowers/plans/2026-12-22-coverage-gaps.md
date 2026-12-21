# Coverage Gaps Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the real coverage gaps in `internal/tools/format` (ToolError 0%, CatCell 60%) and `internal/tools/core` (bodyBytes 35%, headersMap 29%, queryParams 61%) with behaviour tests through the existing harness.

**Architecture:** Tests follow the existing style — `format` uses table-driven cases; `core` drives handlers through the `call()` helper with `fakeCluster` and asserts the wire request or the error message. Only branches reachable through `call()` are covered; non-raw defensive branches stay uncovered by choice.

**Tech Stack:** Go 1.27.3, `github.com/mark3labs/mcp-go`, standard `testing`.

**Spec:** `docs/superpowers/specs/2026-12-22-coverage-gaps-design.md`

## Global Constraints

- Go 1.27.3. Module `github.com/kacuragi87/go-opensearch-mcp`.
- Tests are local; e2e gated on Docker. `go test ./...` must stay green.
- `core` tests use the `call()` helper in `internal/tools/core/testhelpers_test.go` (it fills both `RawArguments` and `Arguments`); `recordedRequest` records Method/Path/Query/Body.
- Specs and plans are English only.

## Review Focus

- A test that passes before the branch is exercised proves nothing — every new test must be watched failing for the right reason first (TDD).
- The headers-sent test depends on `recordedRequest` gaining a Headers field; if the fake cluster does not record headers, the test silently passes without asserting. Pinned by Task 2's assertion on `last.Headers`.
- `CatCell` bool/default branches must assert the exact Python-parity strings (`True`/`False`, missing), not just "not empty". Pinned by Task 1.
- The `queryParams` not-an-object error must surface as a tool error (isError), not a Go error — `call()` fails on Go errors. Pinned by Task 2.

---

### Task 1: format package — ToolError and CatCell coverage

**Files:**
- Modify: `internal/tools/format/format_test.go` (add `TestToolError`; extend `TestCatCell` cases)

**Interfaces:**
- Consumes: nothing.
- Produces: passing tests; no downstream task depends on these names.

- [ ] **Step 1: Write the failing `TestToolError`**

Append to `format_test.go`:

```go
func TestToolError(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		err       error
		want      string
	}{
		{"nil err", "searching", nil, ""},
		{"empty operation", "", errors.New("boom"), "Error: boom"},
		{"with operation", "searching index", errors.New("boom"), "Error searching index: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ToolError(tc.operation, tc.err); got != tc.want {
				t.Errorf("ToolError(%q, %v) = %q; want %q", tc.operation, tc.err, got, tc.want)
			}
		})
	}
}
```

Add `"errors"` to the import block.

- [ ] **Step 2: Run it to verify it passes (the function exists; this pins behaviour)**

Run: `go test ./internal/tools/format/ -run TestToolError -v`
Expected: PASS (3 subtests). If it fails, the assertion strings are wrong — fix the test, not the code.

- [ ] **Step 3: Extend `TestCatCell` cases with bool and default branches**

Add to the existing `cases` slice in `TestCatCell`:

```go
{"bool true", true, "N/A", "True"},
{"bool false", false, "N/A", "False"},
{"slice uses missing", []string{"x"}, "N/A", "N/A"},
```

- [ ] **Step 4: Run the format suite**

Run: `go test ./internal/tools/format/ -v`
Expected: PASS, and coverage rises above 61.5% (check with `go test ./internal/tools/format/ -cover`).

- [ ] **Step 5: Commit**

```bash
git add internal/tools/format/format_test.go
git commit -m "test(format): cover ToolError and CatCell bool/default branches"
```

---

### Task 2: core package — bodyBytes, headersMap, queryParams coverage

**Files:**
- Modify: `internal/tools/core/testhelpers_test.go` (extend `recordedRequest` + fake cluster to record headers)
- Modify: `internal/tools/core/genericapi_test.go` (add the new tests)

**Interfaces:**
- Consumes: the `call()` helper and `fakeCluster` in `testhelpers_test.go`; `toolGenericOpenSearchAPIHandler`.
- Produces: `recordedRequest` gains a `Headers http.Header` field. No downstream task depends on these names.

- [ ] **Step 1: Extend `recordedRequest` and the fake cluster to record headers**

In `testhelpers_test.go`, add `Headers http.Header` to the `recordedRequest` struct, and in `handle` record `r.Header.Clone()` alongside the other fields:

```go
type recordedRequest struct {
	Method  string
	Path    string
	Query   string
	Body    string
	Headers http.Header
}
```

In `handle`, change the append to include `r.Header.Clone()`:

```go
fc.seen = append(fc.seen, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()})
```

- [ ] **Step 2: Write the failing tests in `genericapi_test.go`**

Append five tests, each following the existing `call()` + `lastRequest` pattern:

```go
func TestGenericOpenSearchAPIBodyAsString(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/dev/_doc": `{"_index":"dev"}`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
		"body":   "raw text",
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Body != "raw text" {
		t.Errorf("body = %q; want raw text verbatim", last.Body)
	}
}

func TestGenericOpenSearchAPIBodyNull(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "/_cat/indices",
		"body": nil,
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Body != "" {
		t.Errorf("body = %q; want empty", last.Body)
	}
}

func TestGenericOpenSearchAPIHeadersInvalid(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": "not-an-object",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "headers must be an object") {
		t.Errorf("text = %q; want the headers-object message", text)
	}
}

func TestGenericOpenSearchAPIHeadersNonString(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": map[string]any{"X": 1},
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "must be a string") {
		t.Errorf("text = %q; want the header-string message", text)
	}
}

func TestGenericOpenSearchAPIHeadersSent(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/_cat/indices": `[]`})
	_, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":    "/_cat/indices",
		"headers": map[string]any{"X-Test": "1"},
	})
	if isError {
		t.Fatalf("tool error")
	}
	if last := fc.lastRequest(t); last.Headers.Get("X-Test") != "1" {
		t.Errorf("X-Test header = %q; want 1", last.Headers.Get("X-Test"))
	}
}

func TestGenericOpenSearchAPIQueryParamsNotObject(t *testing.T) {
	fc := startCluster(t, "", map[string]string{"/dev/_search": `{}`})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"query_params": "not-an-object",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
}
```

- [ ] **Step 3: Run the new tests**

Run: `go test ./internal/tools/core/ -run 'TestGenericOpenSearchAPI(Body|Headers|QueryParamsNotObject)' -v`
Expected: PASS for all six. If any fails, the assertion is wrong or the branch is unreachable — investigate before proceeding.

- [ ] **Step 4: Run the core suite and check coverage**

Run: `go test ./internal/tools/core/ -cover`
Expected: PASS, coverage rises above 66.9%.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/core/testhelpers_test.go internal/tools/core/genericapi_test.go
git commit -m "test(core): cover body, headers and query-param branches via call()"
```

---

## Self-Review

**1. Spec coverage:** every spec goal maps — format ToolError/CatCell (Task 1), core bodyBytes/headersMap/queryParams (Task 2). Non-goals (non-raw branches, cli) correctly untouched.

**2. Step scan:** each step is one action with a checkable result. Test code is given verbatim (the spec pins exact strings); no step decides nothing.

**3. Type consistency:** `recordedRequest.Headers http.Header` used in Task 2 Step 1 and asserted in Step 2. `call()`/`fakeCluster`/`lastRequest` signatures unchanged.

**4. Review Focus:** TDD-watched-fail, headers assertion on `last.Headers`, exact Python-parity strings, isError-not-Go-error — each pinned in the tasks.

**5. Proportion:** plan is proportionate to the small spec; test bodies are given because the spec pins exact assertion strings.
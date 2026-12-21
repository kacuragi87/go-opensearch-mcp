# Review Fixes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the three review findings (GenericApi query_params bug, lint/gofmt gap, missing max_response_size) plus ship a config.toml.example, in one slice.

**Architecture:** Four independent tasks, each a small self-contained change with its own test cycle. Task 1 fixes a decode bug in the core tool; Task 2 adds tooling; Task 3 ports a response-size cap through a wrapping RoundTripper; Task 4 writes the example config and README notes. Tasks 1–3 touch different packages; Task 4 depends on Task 3's new config key existing.

**Tech Stack:** Go 1.27, mcp-go v1.5.0, opensearch-go/v4 v4.8.1, golangci-lint 2.15.0 (v2 config format), go-toml/v2.

**Spec:** `docs/superpowers/specs/2026-12-21-review-fixes-design.md`

## Global Constraints

- Go 1.27; `github.com/mark3labs/mcp-go` v1.5.0; `github.com/opensearch-project/opensearch-go/v4` v4.8.1; `github.com/spf13/cobra` v1.10.2; `github.com/pelletier/go-toml/v2`.
- Tool error contract: handlers return `mcp.NewToolResultError(msg), nil` — never `(nil, err)` (bare Go error → JSON-RPC INTERNAL_ERROR, breaks the `is_error` metric contract).
- Error type strings are a closed metric set (`errors.go:24-32`): validation, auth, not_found, timeout, upstream, too_large, unsupported_version — pinned by `TestErrorTypeStringsMatchMetricLabels`.
- Big integers must survive the JSON wire path: decode numbers with `json.Number` / `UseNumber`, never round-trip through float64.
- Config decode is strict (`tomlutil.Decode` uses `DisallowUnknownFields`); a new `[opensearch]` key must be added to `client.Config`, `openSearchShadow`, `Defaults()`, and the `Load()` mapping in lockstep or decode breaks.
- Specs and plans are English-only (AGENTS.md). Conversation may be any language.
- `make lint` must pass `go vet` + `golangci-lint run`; `make test` (`go test -race ./...`) must stay green; e2e skips without Docker.

## Review Focus

- A `query_params` value that is a JSON string or bool (the most common real
  call, e.g. `{"format":"json","v":true}`) must reach the cluster, not error.
  Pinned by Task 1's new test.
- A response larger than `max_response_size` must fail as `too_large`, not be
  buffered whole or mislabelled `upstream`. Pinned by Task 3's client test.
- `max_response_size = 0` (or absent) must mean "no cap" — the default — so an
  unconfigured server behaves exactly as today. Pinned by Task 3.
- The config example must decode cleanly against the real loader, so it cannot
  drift from `config.Load`. Pinned by Task 4's decode test.
- A string `query_params` value must render in the message suffix the same way
  the existing number path does (no exponent, no quoting surprises). Pinned by
  Task 1's assertion on the message text.

---

### Task 1: Fix GenericApi query_params decode (Must fix)

**Files:**
- Modify: `internal/tools/core/genericapi.go` (`queryParams`, lines ~130-155)
- Test: `internal/tools/core/genericapi_test.go`

**Interfaces:**
- Consumes: existing `queryParams(tcr mcp.CallToolRequest) (url.Values, map[string]any, error)` and `formatParamValue(val any) string` (both in `genericapi.go`); the fake-cluster `call(t, handler, client, args map[string]any) (string, bool)` and `startCluster(t, version string, bodies map[string]string)` helpers in `testhelpers_test.go`.
- Produces: nothing new for other tasks — this is an internal fix. The message-suffix format (`{key:value ...}`, sorted keys) stays unchanged.

- [ ] **Step 1: Write the failing test**

Add to `internal/tools/core/genericapi_test.go`:

```go
// TestGenericOpenSearchAPIQueryParamsStringAndBool pins that non-number
// query_params values reach the wire: Python urlencode accepts strings and
// bools, and so must this tool. The raw-envelope path (production wire) must
// not reject them.
func TestGenericOpenSearchAPIQueryParamsStringAndBool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"method":       "GET",
		"query_params": map[string]any{"format": "json", "v": true},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if last := fc.lastRequest(t); last.Query != "format=json&v=true" {
		t.Errorf("query = %q; want format=json&v=true", last.Query)
	}
	if !strings.Contains(text, " with query params: {format:json v:true}") {
		t.Errorf("text = %q; want the query-params suffix", text)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/tools/core/ -run TestGenericOpenSearchAPIQueryParamsStringAndBool -v`
Expected: FAIL — the handler returns `Error: json: cannot unmarshal string "json" into Go value of type json.Number: invalid syntax`.

- [ ] **Step 3: Implement the fix in `queryParams`**

In `internal/tools/core/genericapi.go`, replace the raw-envelope decode block (currently `var m map[string]json.Number` + `dec.UseNumber()` + `dec.Decode(&m)`) with a decode into `map[string]json.RawMessage`, then render each value:

- If the raw value is a JSON string (`b[0] == '"'`): `json.Unmarshal` into a `string`, store the string in `out[k]` and `values[k]`.
- If it is a JSON number: keep the literal — `json.Number` is a string type; render via the raw bytes directly (no re-parse), store in `out[k]` and `values[k]` as `json.Number(string(b))`.
- If it is `true`/`false`: store the literal `"true"`/`"false"` in `out[k]`, and the Go bool in `values[k]` (so `formatQueryParams` renders it through `formatParamValue`).
- Otherwise (null, object, array): return an error `fmt.Errorf("query_params value for %q must be a string, number, or boolean", k)`.

Keep the existing `GetArguments()` fallback branch unchanged — it already renders strings/bools via `formatParamValue`. The returned `url.Values` and `map[string]any` shapes are identical to today, so `formatQueryParams` and the message suffix need no change.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/tools/core/ -run TestGenericOpenSearchAPIQueryParams -v`
Expected: PASS — both the new string/bool test and the existing number tests (`TestGenericOpenSearchAPIQueryParams`, `TestGenericOpenSearchAPIQueryParamsLargeNumber`) pass.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/core/genericapi.go internal/tools/core/genericapi_test.go
git commit -m "fix(core): accept string and bool query_params in GenericOpenSearchApiTool"
```

---

### Task 2: Enforce gofmt + add golangci-lint

**Files:**
- Modify: `Makefile` (`lint` target)
- Create: `.golangci.yml` (repo root)
- Modify (format-only): the 14 currently-unformatted files (`internal/config/toml.go`, `internal/tools/cluster/{getclusterstate,getnodes,getnodeshotthreads,getqueryinsights}.go`, `internal/tools/indices/{getindexinfo,getindexstats,indexmapping,searchindex}.go`, `tests/e2e/{cluster,indices,seed,seed_test}.go`)

**Interfaces:**
- Consumes: nothing.
- Produces: `make lint` runs `go vet ./... && golangci-lint run`; the tree is gofmt-clean.

- [ ] **Step 1: Record the current unformatted set**

Run: `gofmt -l internal cmd tests`
Expected: the 14 files listed above (verify the list matches; if it differs, use the actual output).

- [ ] **Step 2: Format the tree**

Run: `gofmt -w internal cmd tests`
Expected: `gofmt -l internal cmd tests` now prints nothing. Confirm the diff is import-group ordering only (no behaviour change) with `git diff --stat`.

- [ ] **Step 3: Verify the suite is still green after formatting**

Run: `go test ./...`
Expected: PASS (format-only diff; e2e skips without Docker).

- [ ] **Step 4: Create `.golangci.yml` (v2 format)**

Create `.golangci.yml` at repo root:

```yaml
version: "2"
linters:
  default: standard
  enable:
    - gofmt
  settings:
    gofmt:
      simplify: true
```

`default: standard` is golangci-lint v2's built-in set (errcheck, govet, ineffassign, staticcheck, unused); `gofmt` is added explicitly per the maintainer's ask. Tune the list after the first run (maintainer: "по факту прогона подкрутим").

- [ ] **Step 5: Update the Makefile lint target**

In `Makefile`, change:

```makefile
lint:
	go vet ./...
```

to:

```makefile
lint:
	go vet ./...
	golangci-lint run
```

- [ ] **Step 6: Run lint and fix or suppress real findings**

Run: `make lint`
Expected: `go vet` clean; `golangci-lint run` either passes or reports findings. For each finding: if it is a real bug, fix it in the owning file (smallest change); if it is a false positive on existing code, add a targeted `//nolint:<linter> // <reason>` comment on that line — do not disable a linter globally. Re-run `make lint` until clean.

- [ ] **Step 7: Commit**

```bash
git add Makefile .golangci.yml
git add -u internal cmd tests   # the gofmt -w changes
git commit -m "chore: enforce gofmt and golangci-lint in make lint"
```

---

### Task 3: Port max_response_size + wire ErrTooLarge

**Files:**
- Modify: `internal/opensearch_client/client.go` (`Config` struct + `New` transport wiring)
- Create: `internal/opensearch_client/size_limit.go` (the wrapping RoundTripper + sentinel)
- Modify: `internal/opensearch_client/errors.go` (`Classify` maps the sentinel)
- Modify: `internal/config/toml.go` (`Defaults` + `openSearchShadow` + `Load` mapping)
- Modify: `internal/config/validate.go` (`validateOpenSearch`: reject negative `max_response_size`)
- Modify: `internal/config/testdata/full.toml` (add the key)
- Test: `internal/opensearch_client/size_limit_test.go` (new), `internal/opensearch_client/errors_test.go` (Classify case)

**Interfaces:**
- Consumes: `opensearch.Config.Transport http.RoundTripper` (SDK `opensearch.go:224`) — the SDK wraps whatever RoundTripper we hand it; `Classify(err error) ErrorType` and `NewError(t ErrorType, status int, msg string, cause error) *Error` in `errors.go`; `ErrTooLarge ErrorType = "too_large"` (already declared, `errors.go:31`).
- Produces: `client.Config.MaxResponseSize int64` (`toml:"max_response_size"`); TOML key `[opensearch] max_response_size` (bytes, 0/absent = no cap); a package-level sentinel `ErrResponseTooLarge` in `opensearch_client` that `Classify` maps to `ErrTooLarge`.

- [ ] **Step 1: Write the failing client test**

Create `internal/opensearch_client/size_limit_test.go`:

```go
package opensearch_client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestMaxResponseSizeEnforced pins that a response over the cap fails as
// ErrTooLarge (via the sentinel), and that the cap does not fire when the
// response is under it or when the cap is 0 (no limit).
func TestMaxResponseSizeEnforced(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":{"number":"2.19.0","distribution":"opensearch"},"cluster_name":"c"}`))
	}))
	defer srv.Close()

	t.Run("over cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(cfg *Config) { cfg.MaxResponseSize = 10 })
		_, err := c.ClusterVersion(context.Background())
		if !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("err = %v; want ErrResponseTooLarge", err)
		}
		if got := Classify(err); got != ErrTooLarge {
			t.Errorf("Classify = %q; want too_large", got)
		}
	})

	t.Run("under cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(cfg *Config) { cfg.MaxResponseSize = 1 << 20 })
		v, err := c.ClusterVersion(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v.String() != "2.19.0" {
			t.Errorf("version = %v; want 2.19.0", v)
		}
	})

	t.Run("no cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, nil) // MaxResponseSize 0 = unset
		if _, err := c.ClusterVersion(context.Background()); err != nil {
			t.Fatalf("unexpected error with no cap: %v", err)
		}
	})
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/opensearch_client/ -run TestMaxResponseSizeEnforced -v`
Expected: FAIL — `cfg.MaxResponseSize` undefined (compile error) and `ErrResponseTooLarge` undefined.

- [ ] **Step 3: Add the sentinel + wrapping RoundTripper in `size_limit.go`**

Create `internal/opensearch_client/size_limit.go`:

```go
package opensearch_client

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrResponseTooLarge is the sentinel returned when a response body exceeds
// opensearch.max_response_size. It carries no HTTP status — the cap fires
// mid-stream, before a status is meaningful — mirroring Python's
// ResponseSizeExceededError. Classify maps it to ErrTooLarge.
var ErrResponseTooLarge = errors.New("response too large")

// sizeLimitedTransport wraps an http.RoundTripper and caps the response body
// at max bytes. Past the cap it stops reading and returns ErrResponseTooLarge,
// so an oversized dump is never fully buffered. max <= 0 means no cap.
type sizeLimitedTransport struct {
	base http.RoundTripper
	max  int64
}

func (t *sizeLimitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || t.max <= 0 {
		return resp, err
	}
	resp.Body = &limitReader{rc: resp.Body, max: t.max, read: 0}
	return resp, nil
}

// limitReader counts bytes read and fails past max.
type limitReader struct {
	rc    io.ReadCloser
	max   int64
	read  int64
	erred bool
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.erred {
		return 0, l.err
	}
	n, err := l.rc.Read(p)
	l.read += int64(n)
	if l.read > l.max {
		l.erred = true
		l.err = fmt.Errorf("%w: response exceeded %d bytes", ErrResponseTooLarge, l.max)
		_ = l.rc.Close()
		return n, l.err
	}
	return n, err
}

func (l *limitReader) Close() error { return l.rc.Close() }
```

- [ ] **Step 4: Map the sentinel in `Classify` (`errors.go`)**

In `internal/opensearch_client/errors.go`, add to `Classify` before the final `return ErrUpstream`:

```go
	if errors.Is(err, ErrResponseTooLarge) {
		return ErrTooLarge
	}
```

Add a row to the `TestClassify` table in `errors_test.go` pinning that the sentinel classifies as `ErrTooLarge`. `TestClassify`'s table rows are `{description string, err error, want ErrorType}` — add `{"response too large", ErrResponseTooLarge, ErrTooLarge}` (verify the field order against the existing rows and follow it).

- [ ] **Step 5: Wire the transport in `client.New` (`client.go`)**

In `internal/opensearch_client/client.go`:

1. Add to `Config` (after `LogResponseBody`):
```go
	// MaxResponseSize caps the response body in bytes; 0 means no cap
	// (Python's OPENSEARCH_MAX_RESPONSE_SIZE default is also unlimited).
	MaxResponseSize int64 `toml:"max_response_size"`
```
2. In `New`, after building `api`, if `cfg.MaxResponseSize > 0` wrap the SDK's transport. The SDK stores `Client.Transport`; wrap it in place:
```go
	if cfg.MaxResponseSize > 0 {
		api.Client.Transport = &sizeLimitedTransport{base: api.Client.Transport, max: cfg.MaxResponseSize}
	}
```
(Verify `api.Client` is the exported `*opensearch.Client` field and `Transport` is settable — it is, per `opensearch.go:224` and `client.go`'s existing `api.Client.Close()` usage. If the field is unexported or the SDK builds the transport lazily, instead pass `Transport: &sizeLimitedTransport{...}` in the `opensearch.Config` literal — builder verifies which and uses the one that compiles.)

- [ ] **Step 6: Add the config key through the chain (`toml.go`, `validate.go`, `full.toml`)**

In `internal/config/toml.go`:
- `Defaults()`: no change needed (zero `MaxResponseSize` = no cap, the default).
- `openSearchShadow` struct: add `MaxResponseSize int64 \`toml:"max_response_size"\``.
- `Load()` shadow seed: add `MaxResponseSize: cfg.OpenSearch.MaxResponseSize,`.
- `Load()` mapping back to `client.Config`: add `MaxResponseSize: shadow.OpenSearch.MaxResponseSize,`.

In `internal/config/validate.go` `validateOpenSearch`, after the timeout check:
```go
	if c.OpenSearch.MaxResponseSize < 0 {
		return fmt.Errorf("opensearch.max_response_size must not be negative, got %d", c.OpenSearch.MaxResponseSize)
	}
```

In `internal/config/testdata/full.toml`, add under `[opensearch]`:
```toml
max_response_size = 1048576
```
(Update the config tests' expected-key lists if they enumerate keys — `toml_test.go` `TestFullFileCoversEverySpecKey` and `TestLoadFullFile`; add `max_response_size` to both.)

- [ ] **Step 7: Run tests to verify they pass**

Run: `go test ./internal/opensearch_client/ ./internal/config/ -v`
Expected: PASS — `TestMaxResponseSizeEnforced` (all three subtests), `TestClassify`, `TestErrorTypeStringsMatchMetricLabels`, and the config tests all green.

- [ ] **Step 8: Commit**

```bash
git add internal/opensearch_client/size_limit.go internal/opensearch_client/size_limit_test.go internal/opensearch_client/client.go internal/opensearch_client/errors.go internal/opensearch_client/errors_test.go internal/config/toml.go internal/config/validate.go internal/config/testdata/full.toml internal/config/toml_test.go
git commit -m "feat(client): enforce opensearch.max_response_size, wire ErrTooLarge"
```

---

### Task 4: config.toml.example + README Known limitations

**Files:**
- Create: `config.toml.example` (repo root)
- Modify: `README.md` (config section link + Known limitations entries)
- Test: `internal/config/example_test.go` (new — decodes the example against the real loader)

**Interfaces:**
- Consumes: `config.Load(path)` and `config.Defaults()`; the `[opensearch] max_response_size` key from Task 3.
- Produces: `config.toml.example` at repo root; a test pinning that it decodes cleanly.

- [ ] **Step 1: Write the failing decode test**

Create `internal/config/example_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExampleConfigDecodes pins that config.toml.example is a valid config the
// real loader accepts — so the documented example cannot drift from the schema.
// It also proves every documented key decodes (strict decode rejects unknowns).
func TestExampleConfigDecodes(t *testing.T) {
	path := filepath.Join("..", "..", "config.toml.example")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("config.toml.example not present: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(config.toml.example): %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate(config.toml.example): %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/config/ -run TestExampleConfigDecodes -v`
Expected: FAIL (or SKIP if the file is absent — either way the example does not exist yet).

- [ ] **Step 3: Create `config.toml.example`**

Create `config.toml.example` at repo root — fully commented, every key with its default and an example value. Every key must be one the loader accepts (strict decode rejects unknowns), so copy key names verbatim from `client.Config`, `Server`, and `tools.Config`:

```toml
# mcp-opensearch configuration example.
# Copy to config.toml and edit. Every key below is optional unless marked
# required; the values shown are the defaults. The server reads no environment
# variables — this file is the only configuration path.

[opensearch]
# REQUIRED. One or more node URLs.
url = ["https://localhost:9200"]
# Basic-auth credentials (ignored when no_auth = true).
# username = "admin"
# password = "secret"
# Connect without authentication (strips any userinfo from the URLs).
# no_auth = false
# Verify the cluster's TLS certificate (default true).
# ssl_verify = true
# Path to a private CA certificate for a self-signed cluster.
# ca_cert_path = "/etc/ssl/certs/ca.crt"
# Per-request timeout (Go duration string, e.g. "30s").
# timeout = "30s"
# Cap the response body in bytes; 0 (default) means no cap. Oversized
# responses fail as a too_large tool error.
# max_response_size = 0
# Duplicate the response body in the opensearch_request log record so
# response_size is measured (off by default).
# log_response_body = false

[server]
# "stdio" (default) or "http".
# transport = "stdio"
# Interface to bind (http only).
# host = "127.0.0.1"
# Port to bind (http only, 1-65535).
# port = 9900
# Log level: debug | info | warn | error (default info).
# log_level = "info"
# Log format: text | json (default text).
# log_format = "text"

[tools]
# Permit write operations (default true). When false, write-only tools are
# dropped at registration and GenericOpenSearchApiTool rejects write methods.
# allow_write = true
# Categories whose tools are visible (default ["core_tools"]). An explicit
# empty list means no categories are visible.
# enabled_categories = ["core_tools"]
# Categories to remove after the enabled filter.
# disabled_categories = []
# Individual tools to keep (case-insensitive).
# enabled_tools = []
# Individual tools to remove (disabled wins).
# disabled_tools = []
# Regex patterns (anchored, case-insensitive) of tools to keep.
# enabled_tools_regex = []
# Regex patterns of tools to remove.
# disabled_tools_regex = []
# Categories exempt from the write filter when allow_write = false.
# allow_write_categories = []

# User-defined category. Built-in names (core_tools, search_relevance,
# agentic_memory, observability, skills, analytics) are reserved.
# [tools.categories.finops]
# tools = ["GenericOpenSearchApiTool"]

[tools.indices.search_index]
# Cap the SearchIndexTool result size (default 100). The only per-tool
# setting this server exposes.
# max_size_limit = 100

[tools.agentic_memory]
# Default memory container for agentic-memory calls that pass none.
# memory_container_id = "your-container-id"
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/config/ -run TestExampleConfigDecodes -v`
Expected: PASS — the example decodes and validates. If it fails on an unknown key, the example names a key the loader does not accept — fix the key name to match the struct tag.

- [ ] **Step 5: Update README**

In `README.md`:
1. In the **Configuration** section, after the TOML structure block, add a line: `See \`config.toml.example\` for a fully commented copy of every available key.`
2. In **Known limitations**, add two entries:
   - **Per-tool configuration is reduced to `max_size_limit`.** Python's per-tool config (YAML `tools:` block) can override `display_name`, `description`, `args`, and `max_size_limit` on any tool; only `SearchIndexTool` reads `max_size_limit`. This server exposes `max_size_limit` only as `[tools.indices.search_index]`; the override mechanism is absent by design.
   - **Unported Python configuration keys.** `OPENSEARCH_QUERY_TIMEOUT` (cancel_after_time_interval), mTLS client certificates, dynamic per-call connection arguments, multi-cluster mode, and the AWS/memory tool groups are not ported (see the tool-group notes above).

- [ ] **Step 6: Commit**

```bash
git add config.toml.example internal/config/example_test.go README.md
git commit -m "docs: add config.toml.example and record config-scope limitations"
```

---

## Self-Review

**1. Spec coverage:** Goal 1 (query_params) → Task 1. Goal 2 (lint/gofmt) → Task 2. Goal 3 (max_response_size + ErrTooLarge) → Task 3. Goal 4 (README Known limitations) → Task 4 Step 5. Goal 5 (config.toml.example) → Task 4 Steps 1-4. Exception (max_size_limit mechanism not ported) → documented in Task 4 Step 5 (README entry) — no code, correct. Every spec section maps to a task.

**2. Step scan:** Each step is one action with a checkable result. Test steps carry the test as code with exact values. Code steps carry signatures and the specific algorithm (the limitReader, the Classify arm, the transport wrap) without writing the whole function. No "TBD" or "handle edge cases" lines.

**3. Type consistency:** `MaxResponseSize int64` is consistent across Task 3 Steps 3/5/6 (Config, shadow, Load mapping, validate). `ErrResponseTooLarge` is declared in Step 3 and used in Steps 1/4. `sizeLimitedTransport`/`limitReader` names are consistent. Task 4's test uses `Load`/`Validate`/`Defaults` as they exist.

**4. Review Focus:** All five focus lines have a pinning test: string/bool query_params (Task 1 Step 1), over-cap → too_large (Task 3 Step 1), cap 0 = no cap (Task 3 Step 1 "no cap" subtest), example decodes (Task 4 Step 1), message-suffix render (Task 1 Step 1 assertion on text).

**5. Proportion:** The plan is ~1.5× the spec length, mostly test code (which the spec requires) and exact config key lists (which the implementer cannot guess). Code bodies appear only where the algorithm is not obvious (limitReader, the per-value query_params render). Acceptable.
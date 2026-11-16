# Slice 1: ListIndexTool — client wiring, minimal registry, the tool

**Spec:** `docs/superpowers/specs/2026-11-14-go-opensearch-mcp-core-design.md` (§10 delivery
model, "Notes on individual tools", "Output format"). This plan supersedes tasks 12–19 of
`2026-11-15-core-stages-0-2.md`; that plan is no longer executed.

**Goal:** the binary serves one real tool end to end: the client is constructed in `runServer`,
`tools/list` names ListIndexTool with the Python-parity schema, and a `tools/call` answers from
a live cluster (httptest in tests) with the output formats the spec pins.

**Not in this slice:** metrics hooks, `/metrics`, the full filter matrix, overrides,
`max_size_limit`, every other tool.

## Global constraints (inherited from the spec; each task repeats the relevant ones)

- Package dependencies point downward: `cli` → `mcpserver` → `opensearch` → `config`,
  `buildinfo`. No cycles; `make deps` must stay green.
- No `init()`, no package-level mutable state, no panic outside `main`.
- In stdio mode stdout carries only JSON-RPC frames. Logs go to stderr.
- Tests are hermetic (`go test -race ./...` with no network, no Docker); `make all` is the gate
  after every task.
- Tool contracts (name, schema fields, output text prefixes, the fallback note) come from the
  spec verbatim. If code and spec disagree, fix the spec first, then the code.
- Dependencies are added by the task that first imports them; no `go get` for anything this
  slice does not import.

## Review focus (failure modes no happy-path test catches)

1. A `tools/call` arriving before the client is constructed must not panic — `Deps.Client` nil
   is a legal state and must produce a JSON-RPC tool error, not a crash. Owned by T1/T2.
2. The 403-fallback path must be classified by *status*, not by error string, and the fallback
   note must be appended exactly once (not once per index). Owned by T3.
3. `include_detail=false` on a fallback must still return the names-only format — the fallback
   returns `[{index: name}]`, and both paths map over it the same way. Owned by T3.
4. Registering the same tool name twice must be a startup error, not a silent overwrite.
   Owned by T2.
5. A tool handler must never log or echo tool arguments that could contain credentials; the
   arguments in this slice (index pattern) are safe, but the logging helper must already take
   that stance. Owned by T2/T3.

---

## Task 1: Wire the client into the binary (the former deferred task 19)

**Files:**
- Modify: `internal/mcpserver/server.go` — `Deps` gains `Client *opensearch.Client`
- Modify: `internal/cli/root.go` (or wherever `runServer` lives) — construct the client,
  defer `Close`, start discovery
- Test: `internal/cli/run_test.go`, `internal/mcpserver/transport_test.go`

**Interfaces:**
- `mcpserver.Deps.Client *opensearch.Client` — `nil` means "no client"; every existing test
  that does not set it keeps passing, and nothing may dereference it blindly.
- `runServer` calls `opensearch.New(cfg.OpenSearch, nil)` (the metrics recorder interface is
  nil-safe by design) and defers `Close` so idle connections are released on every exit path,
  including startup errors.
- `startDiscovery(ctx, deps)` — internal helper in `mcpserver`, no return value: a discovery
  failure is logged on stderr, never returned. Called after `health.SetReady(true)` in both
  `runStdio` and `runHTTP`, and only when `deps.Client != nil &&
  deps.Config.OpenSearch.DiscoverNodes`.

**Rules pinned by tests:**
- `tools/list` answers with the client present (it already must answer empty without one).
- A startup with a syntactically valid but unreachable `OPENSEARCH_URL` still starts: the
  client does no I/O in `New`, readiness is not gated on the cluster, `tools/list` works.
- A client construction failure (bad URL list that passes config validation cannot happen, but
  `New` still validates scheme/host) exits non-zero with the error on stderr, and stdout stays
  JSON-RPC-pure.
- Discovery failure does not crash the server nor flip readiness.

**Definition of done:** `make all` green; `tools/list` over stdio against a httptest-backed
`OPENSEARCH_URL` works; `go list -deps ./cmd/mcp-opensearch | grep internal/opensearch` is
non-empty.

## Task 2: Minimal tool registry

**Files:**
- Create: `internal/mcpserver/registry.go` (the registry lives in `mcpserver` because a tool
  handler consumes `*opensearch.Client` and registers with mcp-go; no downward package may
  import mcp-go)
- Modify: `internal/mcpserver/server.go` — registration call site
- Test: `internal/mcpserver/registry_test.go`

**Interfaces:**
- One type describing a tool: name (exact MCP name, e.g. `ListIndexTool`), description,
  input schema (static JSON, hand-written — schema parity with Python is asserted by a test),
  and a handler `func(ctx context.Context, args json.RawMessage, deps ToolDeps) (string, error)`
  where `ToolDeps` carries the client (and later the logger). Arguments are parsed against the
  schema type inside the handler.
- `RegisterTool(server, deps, tool)` — panics-free: duplicate names return an error that fails
  startup (`tools/list` must never silently shadow a tool).
- Category filters are **stubbed**: every registered tool is enabled. A single comment marks
  the seam where the policy slice will insert the filter matrix.

**Rules pinned by tests:**
- `tools/list` returns the registered tool with name/description/schema exactly as given.
- Duplicate registration is an error.
- A handler receiving malformed JSON arguments returns a tool-level error (isError), not a
  panic and not an empty success.
- Schema parity test: the `ListIndexTool` schema object equals the Python baseline —
  properties `index` (string, default "", description verbatim from
  `refs/opensearch-mcp-server-py/src/tools/tool_params.py`), `include_detail` (boolean,
  default true, description verbatim); neither in `required`.

**Definition of done:** `tools/list` over stdio shows ListIndexTool; `make all` green.

## Task 3: ListIndexTool itself

**Files:**
- Create: `internal/mcpserver/tool_listindex.go` (placement follows T2's registry decision;
  the spec's §11 leaves domain-file layout to the implementer)
- Test: `internal/mcpserver/tool_listindex_test.go` (+ golden files if the implementer finds
  them clearer than inline literals)

**Behaviour (from the spec and the Python reference, all pinned by tests):**
- Version gate: `CheckVersion(ctx, min 1.0.0)` — fail-open, effectively a no-op, but the call
  site exists so a later tool with a real `min_version` has the pattern.
- `include_detail=false`: `GET /_cat/indices?format=json` (+`/{index}` when an index or
  pattern is given). Response is `Indices:\n` + a JSON array of the `index` field values.
- `include_detail=true` with `index`: `GET /{index}`; response is
  `Index information for <index>:\n` + pretty JSON of the response body.
- `include_detail=true` without `index`: `GET /_cat/indices?format=json`; response is
  `All indices information:\n` + pretty JSON of the response body.
- On HTTP 403 from `_cat/indices`: fall back to `GET /_resolve/index/<pattern or *>`, build
  `[{index: name}]` from `indices[].name`, append the spec's fallback note verbatim
  ("Note: insufficient permissions for _cat/indices ... health, size, and doc count are
  unavailable."), and treat the result as the include_detail=false shape even when
  include_detail is true.
- Errors (non-403): returned as tool-level errors via the registry's error path, mapped
  through the client's typed errors; the message must not include a stack trace.
- Fanout: this tool makes 1 request normally, 2 on the fallback path (spec §fanout) — nothing
  to instrument yet, but a comment on the handler states the counts so the metrics slice
  finds them.

**Rules pinned by tests:**
- Every branch above through `httptest.Server`, asserting both the exact prefix text and the
  JSON payload.
- The 403 fallback: note appended exactly once; names-only shape even with include_detail=true.
- A non-JSON `_cat` body (empty index list `[]`) renders as `Indices:\n[]`.
- The tool error path: a 500 returns an isError result whose text names the status, classified
  by the client's error mapping, and `Classify` answers `upstream`.

**Definition of done:** `make all` green; end-to-end: binary against a httptest cluster,
`tools/call ListIndexTool {"include_detail": false}` prints `Indices:\n[...]` on stdout.

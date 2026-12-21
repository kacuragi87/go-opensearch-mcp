# Review fixes — design

Date: 2026-12-21. Status: approved by maintainer (decisions recorded in
conversation). Source: whole-repo architecture + parity review at master
`e243420` (43 tools), findings 1–3 plus the `max_size_limit` scope ruling.

## Intent

Close the three findings from the review that the maintainer accepted, in one
slice:

1. **Must fix** — GenericApi `query_params` rejects string/bool values on the
   production wire path.
2. **Should fix** — `gofmt` is not enforced (14 files unformatted); add
   `golangci-lint`.
3. **Should fix** — port Python's `max_response_size` (response-size cap) so
   the reserved `ErrTooLarge` error type has a producer; document the
   per-tool-config scope ruling in the README.

The `max_size_limit` mechanism is explicitly **not** ported — see the
Exception section.

## Goals

1. GenericApi `query_params` accepts every JSON scalar (string, number, bool)
   on the wire path, matching Python `urlencode`; big integers keep their exact
   form.
2. `make lint` runs `go vet` + `golangci-lint run`; the tree is gofmt-clean and
   the default linter set passes.
3. `[opensearch] max_response_size` (bytes) caps the response body; exceeding
   it returns a typed error classified as `ErrTooLarge`, giving
   `tool_errors_total{error_type="too_large"}` a producer. Default 0 = no cap
   (Python's default is also unlimited).
4. README Known limitations records: per-tool config Python reduced to
   `max_size_limit`; `display_name`/`description`/`args` not ported.
5. A `config.toml.example` at repo root documents every available TOML key with
   a commented example, referenced from the README — living documentation of
   the full config surface.

## Non-goals

- No per-tool YAML config mechanism (`display_name`/`description`/`args`
  overrides) — see Exception.
- No env layer, no new CLI flags (standing 2026-12-21 ruling).
- No `max_version` gating, no version-drift detection (standing rulings).
- No SSE transport, no multi-cluster (slice D), no AWS/memory group (deferred).
- No response-body streaming redesign — the cap is a size guard, not a
  streaming change.

## Exception — max_size_limit scope (maintainer ruling, 2026-12-21)

Python's per-tool config sets `display_name`/`description`/`args`/
`max_size_limit` on **any** tool; only `search_index` reads `max_size_limit`
(`helper.py:131`), the rest are silently ignored. Go exposes
`max_size_limit` **only** as `[tools.indices.search_index]`, already implemented
with clamping and a test (`TestSearchIndexMaxSizeLimitOverride`). The
settable-anywhere semantics are **not** ported — Go's strict decode
(`DisallowUnknownFields`) already rejects `max_size_limit` outside its one
home, which is a config-quality improvement, not a gap. The mechanism is
absent; the parameter is available in config only for its target tool. Recorded
in README Known limitations.

## Design

### 1. GenericApi query_params (Must fix)

`internal/tools/core/genericapi.go`, `queryParams()` raw-envelope branch
(lines ~138-155): decode `query_params` into `map[string]json.RawMessage`
instead of `map[string]json.Number`. For each value:

- JSON string → unquote, store the string verbatim (Python `urlencode` on a
  str).
- JSON number → keep the literal bytes via `json.Number.String()` (no exponent,
  no rounding — the existing big-integer contract, pinned by
  `TestGenericOpenSearchAPIQueryParamsLargeNumber`).
- JSON bool → `formatParamValue` renders `fmt.Sprint(true)` → `"true"`
  (Python renders `True`; the wire value `true` is what OpenSearch query
  parsers accept — noted as an accepted cosmetic divergence, same as the
  existing fallback path).
- null / object / array → rejected with a clear error (Python `urlencode` also
  rejects non-scalar values; keep the existing error shape).

The `GetArguments()` fallback branch already handles strings/bools via
`formatParamValue`; the fix aligns the raw branch to it. The message renderer
(`formatQueryParams`) is unchanged — it reads the decoded `map[string]any`.

Test: add a string-valued and a bool-valued `query_params` case to
`genericapi_test.go` (e.g. `{"format":"json","v":true}`), asserting the wire
query string and the message suffix.

### 2. Lint + gofmt (Should fix)

- `Makefile`: `lint` target becomes `go vet ./... && golangci-lint run`.
- Add `.golangci.yml` (v2 format, golangci-lint 2.15.0 installed): default
  linter set (`errcheck`, `gosimple`, `govet`, `ineffassign`, `staticcheck`,
  `unused`) + `gofmt` (the gofmt check the maintainer asked for). Tuned after
  the first run per the maintainer's "по факту прогона подкрутим".
- One-time `gofmt -w internal cmd tests` to clean the 14 currently-unformatted
  files (import-group ordering only; no behaviour change).
- Verify `go test ./...` stays green after the format pass (format-only diff).

### 3. max_response_size + ErrTooLarge (Should fix)

Approach **(a) — wrapping RoundTripper** (chosen; the alternatives in
`do`/`doRaw` do not cover typed SDK calls, which decode the body before our
code sees it).

- `internal/opensearch_client`: a `sizeLimitedTransport` wrapping the SDK's
  `http.RoundTripper`. It counts response-body bytes and, past
  `cfg.MaxResponseSize`, stops reading and returns a sentinel error. The SDK's
  transport invokes `RoundTrip`; the wrapper returns the sentinel, which
  surfaces through `do`/`doRaw` error handling.
- `Classify` maps the sentinel to `ErrTooLarge` (no HTTP status — mirrors
  Python `ResponseSizeExceededError`, which has no status). `ErrTooLarge`
  already exists (`errors.go:31`) and is already in the closed error_type set;
  this gives it a producer.
- Config: `[opensearch] max_response_size` (bytes, `*int` or `int64`; 0/absent
  = no cap). Wired in `client.New` by wrapping the transport the SDK builds.
  The SDK accepts a custom `Transport http.RoundTripper`
  (`opensearch.go:224`), so we wrap the default transport rather than replace
  it — keeping TLS/retry/discovery behaviour.
- Error message names the limit and the bytes read (actionable for the agent).

Tests:
- `client_test.go` / `errors_test.go`: a response over the cap → `ErrTooLarge`;
  under the cap → success; cap 0 → no cap.
- Handler-level: one tool (e.g. SearchIndex or GenericApi) against a fake
  cluster returning an oversized body → tool error classifying `too_large`.

README: document `[opensearch] max_response_size` and the `too_large` error
type; note Python parity (`OPENSEARCH_MAX_RESPONSE_SIZE`, default unlimited).

### 4. README Known limitations + config.toml.example

README Known limitations entries:
- Per-tool config (Python YAML `tools:` block: `display_name`/`description`/
  `args`/`max_size_limit`) is reduced to `[tools.indices.search_index]
  max_size_limit`; the override mechanism is absent by design.
- `max_response_size` ported (this slice) — so it is NOT a limitation; instead
  document the remaining Python config gaps that stay unported: `query_timeout`
  (cancel_after_time_interval), mTLS client certs, dynamic per-call connection
  args, multi-mode, AWS/memory groups (already listed).

New deliverable — `config.toml.example` at repo root: a fully commented TOML
document covering **every** available key with its default and an example
value, so an operator can copy it and edit. Sections mirror the config
structure:

```toml
[opensearch]
url = ["https://localhost:9200"]      # required; array of node URLs
# username = "admin"
# password = "secret"
# no_auth = false
# ssl_verify = true
# ca_cert_path = "/path/to/ca.crt"
# timeout = "30s"
# max_response_size = 0               # bytes; 0 = no cap (this slice)
# log_response_body = false

[server]
# transport = "stdio"                 # "stdio" (default) or "http"
# host = "127.0.0.1"                  # http only
# port = 9900                         # http only, 1-65535
# log_level = "info"                  # debug|info|warn|error
# log_format = "text"                 # text|json

[tools]
# allow_write = true
# enabled_categories = ["core_tools"]
# disabled_categories = []
# enabled_tools = []
# disabled_tools = []
# enabled_tools_regex = []
# disabled_tools_regex = []
# allow_write_categories = []

[tools.categories.<name>]             # user-defined category
# tools = ["ToolNameTool"]

[tools.indices.search_index]
# max_size_limit = 100                # the only per-tool setting (see Exception)

[tools.agentic_memory]
# memory_container_id = "..."
```

The README config section links to it ("see `config.toml.example` for the full
key surface"). The example must stay in sync with `config.Load`/`Defaults` —
a test or a lint step should catch drift (builder's call: a test that decodes
the example, or a comment tying it to the config package).

## Approaches considered

- **max_response_size placement:** (a) wrapping RoundTripper — chosen, covers
  typed + raw calls; (b) cap in `do`/`doRaw`/`HijackBody` — rejected, typed SDK
  calls decode the body before our code; (c) document-only — rejected by
  maintainer.
- **query_params decode:** (a) `map[string]json.RawMessage` + per-value
  rendering — chosen, preserves big integers; (b) `map[string]any` with
  `UseNumber` — equivalent, also fine; (a) chosen for byte-exactness symmetry
  with the body/raw-envelope pattern used everywhere else.
- **max_size_limit mechanism:** port the Python settable-anywhere mechanism —
  rejected (no consumers, config-quality regression); document the scope
  instead — chosen (maintainer ruling).

## What's left to the builder

- Exact `.golangci.yml` linter list — start with defaults + gofmt, tune after
  the first run (maintainer: "по факту прогона подкрутим").
- Sentinel-error shape for the size cap (a package-level `var ErrResponseTooLarge`
  vs a typed `*Error` with `ErrTooLarge`) — builder's call; keep `Classify`
  working and the message actionable.
- Whether `max_response_size` is `*int` (nil = unset) or `int` (0 = unset) —
  builder's call; prefer the form that keeps "unset" distinct from "0" if the
  SDK/config layer needs it.
- How `config.toml.example` stays in sync — a test that decodes it, a lint
  step, or a comment tying it to `config.Load`; builder's call, smallest wins.
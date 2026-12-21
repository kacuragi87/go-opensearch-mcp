# Web server assembly and CLI simplification — design

## Intent and why

The binary has three web-surface concerns the maintainer wants assembled in one
place — metrics, health probes, MCP handler — plus a CLI layer that has grown
heavier than it needs to be. This design:

1. Reassembles the web server as one struct, `mcpserver.Server`, with methods
   instead of free functions sharing a `Deps` bag.
2. Serves metrics on the same listener as the MCP handler and the health
   probes: `/mcp`, `/health/*` and `/metrics` are one web server.
3. Drops cobra and fang. The CLI becomes stdlib `flag` behind
   `cli.Run(ctx, args []string) int`, with the same flag surface, precedence
   and exit-code contract as today.

> **Superseded (2026-12-14):** the package-layout sections below (the flattened
> `internal/tools` single-package layout) are superseded by
> `2026-12-14-tools-indices-package-design.md`, which moves tool logic into
> per-domain packages under `internal/tools/`. Behaviour contracts (ListIndexTool
> branches, fanout, fallback note) remain authoritative.

> **Superseded (2026-12-21):** the flag surface, precedence chain and
> exit-code contract above, and the `loadConfig(fs, lookup)` seam below —
> removed by `2026-12-21-config-and-version-gating-design.md` (config =
> TOML + `--config`/`--version` only; no env layer). The 0/1/2 exit-code
> table itself is unchanged: only the env input died.

## Current state (the builder must know this)

The tree is mid-refactor and does not compile:

- `internal/cli/root.go` calls `runServer(cmd, deps, flags)` — 3 args against a
  2-arg signature, `deps` undefined; tests call `NewRootCommand(Deps{})`
  against a no-arg `NewRootCommand()`.
- `internal/cli/root.go` calls `client.New(cfg.OpenSearch, nil)` — the current
  `client.New` takes one argument (`client.go:52`).
- `internal/mcpserver/server.go` calls `indices.Register(...)` — the `indices`
  package no longer exists (flattened into `internal/tools`);
  `internal/tools` exposes only an unexported `registerToolListIndex`.
- `internal/tools/listindex.go` references a client API that no longer exists
  (`client.OpenSearch`, `client.Request`, `client.Do`, `client.Version`): the
  client was rewritten onto the official OpenSearch SDK
  (`client.go:1-7`) and keeps only `ListIndices`, `Close`, `New` plus typed
  errors.
- `internal/mcpserver/transport.go` calls `deps.Client.DiscoverNodes(ctx)` —
  no longer on `client.Client`; `client.Config.DiscoverNodes` documents the
  feature as pinned off (`client.go:32-35`).
- `internal/metrics` is an unused stub (`Start(ctx)` has an empty body).

This slice therefore replaces the broken assembly rather than patching it.
The existing tests (`cli`, `tools`, `client`, `mcpserver`) encode the target
behaviour and are the behavioural anchors throughout.

## Goals

- One `mcpserver.Server` value holds the whole web surface; the CLI starts it
  with two calls.
- Metrics: mcp-go hooks feed a `VictoriaMetrics/metrics` set; `/metrics` is
  served on the same main port as `/mcp` and the health probes.
- Health probes and shutdown behaviour stay exactly as pinned by
  `mcpserver` tests: one main port carries `/mcp`, `/health/liveness`,
  `/health/readiness`; bind-before-ready; streamable-session drain before
  `http.Server.Shutdown`.
- stdio transport unchanged in behaviour: mcp-go v1.5.0
  `StdioServer.Listen(ctx, os.Stdin, os.Stdout)` — validated by the maintainer
  against that version; no `ServeStdio` (it installs a second SIGINT/SIGTERM
  handler that would fight the one in `main.go`), no stream injection fields.
- CLI: stdlib `flag` only; no cobra, no fang, no `ExitError`/`exitCodeOf`
  apparatus — exit codes are returned directly.

## Non-goals

- Tool visibility policy: `config.Tools` (categories, overrides, allow_write)
  stays unwired; `tools.Register` gains it in a later slice.
- SSE transport, auth middleware, resources, prompts.
- Python manifest compatibility beyond the flag/env keys already accepted.
- Styled terminal output (fang's colouring is dropped by design).
- Node discovery: pinned off per `client.Config.DiscoverNodes`; the config key
  stays accepted, `mcpserver` stops calling a nonexistent method.

## Approaches considered

1. **Everything in `main.go`, reference-style**
   (`refs/mcp-victoriametrics/cmd/.../main.go`): mux, health handlers, MCP
   handler, shutdown all inline. Rejected: this project has two transports
   (stdio and http) and an already-separated CLI layer; the inline form is
   untestable and the departure from it was made deliberately
   (commit `dd879e`).
2. **Free functions + `Deps` bag (current `mcpserver`)**: rejected by the
   maintainer — the state (health flag, listeners, metric set) lives in
   parameters instead of in an instance, and `Deps` is threaded through five
   functions.
3. **Struct with methods + stdlib-flag CLI (chosen)**: one `Server` struct
   owns its parts; the CLI is a thin `flag` wrapper. Chosen because it matches
   the maintainer's stated taste ("structure with methods"), keeps every
   existing behavioural test meaningful, and deletes two dependencies
   (cobra, fang) and their test plumbing.

## Target design

### Package and file map

| File | Responsibility |
|---|---|
| `internal/mcpserver/server.go` | package-owned `Config` (only the fields the server reads), `Server` struct, `New`, `Run` (transport dispatch) |
| `internal/mcpserver/transport.go` | `serveStdio`, `serveHTTP` methods; shutdown constants |
| `internal/mcpserver/health.go` | `Health` — unchanged (`SetReady`, `Mux`, `writeHealth`) |
| `internal/metrics/metrics.go` | replaces the stub: the metric set (one `Metrics` value per server) and the `/metrics` handler; no mcp-go hooks — the hooks live in `internal/mcpserver/hooks` |
| `internal/mcpserver/hooks/` | **revived** (revised 2026-12-13): a thin aggregate plus two sub-packages — `hooks.New(m *metrics.Metrics, log *slog.Logger) *mcpgo.Hooks` builds ONE `*mcpgo.Hooks` from `metricshook.New(m)` and `logginghook.New(log)`; `metricshook` owns the counter logic, `logginghook` the tool-call log records. `mcpserver.New` builds the aggregate and hands it to `WithHooks`. The old `hooks/logs.go` (slog globals) stays dead. |
| `internal/cli/run.go` | replaces `root.go` + `execute.go` + `flags.go`: `Run`, flag registration, `loadConfig` |
| `cmd/mcp-opensearch/main.go` | signal context, `os.Exit(cli.Run(...))` |
| `internal/tools/listindex.go` | handler finished against the SDK client; exported `Register` |

### `internal/mcpserver`

```go
// Config is what this package reads. It never sees the process-wide
// config.Config: the CLI maps the global value onto this type at assembly time.
type Config struct {
    Transport string // "stdio" | "http"
    Host      string
    Port      int
}

type Server struct {
    cfg    Config
    log    *slog.Logger
    client *client.Client
    mcp    *mcpgo.MCPServer
    health *Health
}

func New(cfg Config, log *slog.Logger, client *client.Client) *Server
func (s *Server) Run(ctx context.Context) error
func (s *Server) serveStdio(ctx context.Context) error
func (s *Server) serveHTTP(ctx context.Context) error
```

- `New` builds the mcp-go server: name `"mcp-opensearch"`, version
  `buildinfo.Version`, `WithToolCapabilities(false)`, `WithRecovery()`,
  `WithLogging()`, `WithLogger(log)`, `WithHooks(hooks.New(m, log))` where
  `m := metrics.New()` and `hooks.New` is the package that builds ONE
  `*mcpgo.Hooks` carrying both the metric counters and the tool-call log
  records (see Decision 3); `WithHooks` exists in mcp-go v1.5.0,
  `server/server.go:596`; registers tools via `tools.Register(s.mcp, client)`;
  creates `Health`. The package-level `Config` is the only configuration
  `mcpserver` sees: log level/format and OpenSearch connection settings never
  enter this package.
- `Run` contract (unchanged): a cancelled context is the normal shutdown path
  and returns `nil`; only startup or serve failures are errors.
- Metrics are served by the transport's own listener: `/metrics` is mounted on
  the same mux as `/mcp` and `/health/*` in http mode. In stdio mode there is
  no HTTP surface, so the set is fed by the hooks but not exposed.
- `serveStdio`: `health.SetReady(true)` first (no listener to bind), then
  `mcpgo.NewStdioServer(s.mcp).Listen(ctx, os.Stdin, os.Stdout)`;
  `errors.Is(err, context.Canceled)` → `nil`. No `discoverNodes` call (pinned
  off).
- `serveHTTP`: behaviour copied verbatim from the current `runHTTP`
  (`transport.go:107-196`): `net.Listen` on
  `net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))` before
  reporting ready; `mux := health.Mux()`; `mux.Handle("/metrics",
  s.metrics.Handler())`; stateless streamable handler at
  `/mcp` with `WithStreamableHTTPLogger(log)`; `http.Server` with
  `ReadHeaderTimeout: 10 * time.Second` and no `Addr`; buffered `serveErr`
  channel; ready after the serve goroutine starts; on shutdown, streamable
  `handler.Shutdown` before `srv.Shutdown`, then drain `serveErr`.
  Log level/format are not consulted here: the logger arrives ready-made, and
  the package never reads a key it does not use.
- `Deps` and the free functions `New(deps)`, `Run(ctx, deps)`, `runStdio`,
  `runHTTP`, `startDiscovery` are deleted.

### `internal/metrics`

```go
type Metrics struct{ set *vm.Set }
func New() *Metrics                      // a fresh, empty set
func (m *Metrics) Handler() http.Handler // /metrics body: set + process metrics
func (m *Metrics) Count(name string)     // one counter: GetOrCreateCounter(name).Inc()
```

- One `Metrics` value per server, constructed by `mcpserver.New` (the only
  consumer outside the package): a test binary that builds two servers never
  shares counters, so the singleton's reset hooks disappear with the
  singleton. No configuration (package-owned-config rule: this package needs
  none).
- `Handler` writes the set's Prometheus text followed by the process metrics
  (`vm.WriteProcessMetrics`), mirroring the reference's `/metrics` body.
- `Count` is the package's whole write surface: one `GetOrCreateCounter(name).Inc()`
  per call. The counter NAMES and label shapes are the contract and live in
  `internal/mcpserver/hooks` (the hooks package), not here — this package owns
  the set and the exposition, the hooks own what gets counted.
- No listener, no address, no lifecycle, no mcp-go import: `mcpserver` mounts
  `m.Handler()` on its mux and hands `hooks.New(m, log)` to mcp-go.
- `internal/mcpserver/hooks/logs.go` is not carried over (Decisions 2).

### `internal/cli` (stdlib flag, no cobra, no fang)

> **Superseded (2026-12-21):** the flag layer moved to cobra per the
> `2026-12-21-cli-cobra-design.md` ruling — `--config`/`--version` and
> cobra's automatic `-h`/`--help` only. `Run(ctx, args) int`, the 0/1/2
> exit codes, and the child-process tests are unchanged.

```go
func Run(ctx context.Context, args []string) int
func loadConfig(fs *flag.FlagSet, lookup func(string) (string, bool)) (config.Config, []string, error)
```

`Run`, in order:

1. `flag.NewFlagSet("mcp-opensearch", flag.ContinueOnError)` with
   `SetOutput(io.Discard)` — the package prints its own single error line.
2. Flag surface (defaults: empty string / 0 / false): `-config`,
   `-transport`, `-host`, `-port`, `-log-level`, `-log-format`, `-debug`
   (alias: implies `-log-level debug`; an explicit `-log-level` wins),
   `-version` (prints `mcp-opensearch <version> (<go version>)` to stdout,
   exits 0). Hidden legacy flags `-mode` and `-profile` stay accepted and
   ignored: registered under names with a leading non-printable rune
   (`flag.PrintDefaults` skips those in usage) and, when set, a stderr
   warning that the setting is not ported.
3. `Parse` error or `fs.NArg() > 0` → one line on stderr, return 2.
4. `loadConfig`: `config.Defaults()`, then file (`config.Load`) if
   `-config`, then `config.ApplyEnvStrict`, then the flags `fs.Visit` reports
   as changed — precedence flags > env > file, a changed flag overwrites, an
   unset flag never clobbers. File read/parse errors and
   `ApplyEnvStrict` errors → usage (2); `Validate()` errors → usage (2).
5. `log := logging.New(os.Stderr, cfg.Server.LogLevel, cfg.Server.LogFormat)`;
   env warnings go through `log.Warn` **before** validation, so both are seen.
6. `client.New(cfg.OpenSearch, log)` — two arguments (the logger emits an
   `opensearch_request` record per HTTP round-trip); failure →
   `logging.StartupFailed(log, err)`, return 1; `defer client.Close()`.
7. `logging.ConfigLoaded(log, cfg.Server.Transport, 1, 0)` — nothing on
   stdout on success (stdio mode: stdout is the JSON-RPC channel).
8. `mcpserver.New(mcpserver.Config{Transport: cfg.Server.Transport, Host:
   cfg.Server.Host, Port: cfg.Server.Port}, log, client)`, then
   `srv.Run(ctx)`: error → `logging.StartupFailed` + return 1; `nil` →
   return 0.

Exit-code table:

| Outcome | Code |
|---|---|
| normal run; shutdown by SIGINT/SIGTERM | 0 |
| client build failure; serve/shutdown failure | 1 |
| unknown flag, stray positional, unreadable/unparsable config file, invalid value | 2 |

### `cmd/mcp-opensearch/main.go`

```go
func main() {
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()
    os.Exit(cli.Run(ctx, os.Args[1:]))
}
```

Signals are owned here and only here; `Run`'s context is the shutdown signal.

### Tools/client completion (prerequisite, not new design)

The binary cannot build until `internal/tools` speaks the current SDK client:

- `tools.Register(s *mcpgo.MCPServer, c *client.Client)` — exported, one call
  site; registers `ListIndexTool`.
- `toolListIndexHandler` takes `c *client.Client` end to end (the mixed
  `deps.Client` / `o client.OpenSearch` references disappear).
- `client` gains domain wrappers built on the existing `do[T]` helper:
  - index detail for a name/pattern (raw JSON body of `GET /{index}`),
  - `GET /_resolve/index/{pattern}` index names (the 403 fallback),
  - lazy cached version probe, fail-open (a probe error does not block the
    tool) — the `min_version 1.0.0` gate from the Python registry entry.
- Behaviour stays pinned by the existing `tools` tests: names-only output,
  detail output, the 403 fallback note exactly once, schema parity, version
  gate happy path, nil-client tool error.

## Test strategy

- **cli**: `TestMain` builds the binary once into a temp dir
  (`go build -o <tmp>/mcp-opensearch ./cmd/mcp-opensearch`); tests exec it
  with controlled args, env and stdin, and assert exit code plus real
  stdout/stderr. This deletes all buffer plumbing (`newTestRoot`,
  `SetIn/SetOut/SetErr`, `__FANG_TEST_WIDTH`, `clearConfigEnv`,
  `t.Setenv`-based env scrubbing — the child gets an explicit env). The three
  stdio tests become child-process tests and are *stronger*: they exercise
  the real `os.Stdin`/`os.Stdout` the production code now uses.
  `loadConfig` precedence stays unit-testable in-process via
  `flag.NewFlagSet`.
- **mcpserver**: `stream_test.go`'s shutdown-with-open-stream case is kept,
  re-targeted at `New` + `Run`; `health_test.go` unchanged;
  `transport_test.go` re-targeted at the new API.
- **metrics**: `Handler` serves the Prometheus text incl. a counter the
  `Hooks` produced; end-to-end: an initialize+tools/list over `/mcp` makes
  `mcp_opensearch_initialize_total` appear at `/metrics` on the same port.
  Each server constructs its own `Metrics`, so a test asserting on counters
  simply builds a fresh `Metrics` (or `Server`) per case; no reset hook exists.
- **client/tools**: domain wrappers against the existing httptest fake cluster
  pattern.

## Global constraints

- Go 1.27; `github.com/mark3labs/mcp-go` pinned at v1.5.0 — the stdio transport
  was validated against this version; do not change its call shape.
- `VictoriaMetrics/metrics` for the set; counter prefix `mcp_opensearch_`.
- Main port (http mode) carries exactly `/mcp`, `/health/liveness`,
  `/health/readiness`, `/metrics`. One listener, one web server; stdio mode
  has no HTTP surface.
- No global loggers: everything logs through the `*slog.Logger` built in
  `cli` from `--log-level`/`--log-format` (mcp-go gets it via `WithLogger`
  and `WithStreamableHTTPLogger`).
- No package-level mutable state anywhere: `Health` is a per-`Server`
  instance, and the `internal/metrics` set lives in a per-`Server`
  `Metrics` value too (the singleton was removed 2026-12-13, maintainer
  ruling).
- Precedence: flags > env > file; a source only overwrites the keys it sets.
- Output discipline: stdout carries JSON-RPC (stdio mode) or the `-version`
  line, nothing else.
- Tests are local by default; cluster integration stays gated on
  `IT_OPENSEARCH_URL`.
- Package dependency direction stays downward: `cli` → `mcpserver`,
  `client`, `config`, `logging`; `mcpserver` → `hooks`, `metrics`, `tools`,
  `client`; `hooks` → `metrics`, `logging`; `metrics` (hook) → `metrics`;
  `logging` (hook) → `logging`; `client` → `logging`; no cycles.
- **Package-owned config**: `mcpserver` does not import `config` at all — it
  defines its own `Config` with only the fields it reads (`Transport`,
  `Host`, `Port`), and the CLI maps the global `config.Config` onto it. A
  package that needs a new setting grows it in its own `Config`; it never
  starts reading a field it does not own. The same rule applies to `metrics`:
  it takes no configuration at all.

## Decisions made by the agent (flagged for veto at review)

1. **Metrics live on the main listener**: `/metrics` is mounted next to
   `/mcp` and `/health/*` on the same mux, like the reference. There is no
   `[metrics] listen_addr` knob for this package and no second listener.
2. **Tool-call logging hook, on the parameter logger** (revised
   2026-12-13, maintainer ruling — replaces "no logging hooks"):
   `internal/mcpserver/hooks/logginghook` builds the log hooks into the
   aggregate returned by `hooks.New`: the before-hook stores the call start in
   a `sync.Map` keyed by the request id (concurrent calls must not share one
   variable), the after-hook `LoadAndDelete`s it and calls
   `logging.ToolCalled(log, name, elapsed, err)`, the error text being the
   result's first `TextContent` when `IsError` is set. The event is the same
   `tool_call`/`duration_ms` record the Python `tool_executor` emits; it goes
   through the `log` parameter, so it honours `--log-level`/`--log-format` —
   unlike the deleted `internal/mcpserver/hooks/logs.go`, which used `slog`
   global functions. Error path: mcp-go fires `afterCallTool` only when the
   request succeeded, so tool-level errors (`IsError` results — this port's
   tool handlers return errors as results, never Go errors) are logged by the
   after-hook, while protocol-level failures (tool not found, unparsable
   request) reach `onError`, where the metric hook already counts
   `error_total` — no second `tool_call` record for those, and the start
   entry is dropped there so it cannot leak. `WithLogging` still covers
   protocol-level logging; this hook adds the per-tool-call record.
2b. **OpenSearch request logging, via the SDK's Logger** (revised
   2026-12-13, maintainer ruling): `client.New(cfg, log)` takes the logger as
   a second argument and wires an adapter (`internal/client/logger.go`) into
   `opensearch.Config.Logger`. The SDK calls `LogRoundTrip` on every HTTP
   round-trip with the full `*http.Request` and `*http.Response`; the adapter
   emits `logging.RequestDone(log, method, endpoint, statusCode, duration,
   size, err)` — the `opensearch_request` event the Python connection emits.
   A non-2xx status is treated as an error even when the transport succeeded
   (the SDK only sets `err` on transport failures; a 404 is an application
   failure), matching the Python `not (200 <= status < 300)` check. No changes
   to `do()` or its five call sites: the SDK's logger hook carries every
   request. `response_size` is measured only when `Config.LogResponseBody` is
   true (the SDK transport does not preserve `Content-Length`, so the header is
   not a source); when true the SDK duplicates the response body and the
   adapter reads the copy, when false (the default) no duplication happens and
   `response_size` is omitted.

   **`log_response_body` / `OPENSEARCH_LOG_RESPONSE_BODY`** (default `false`):
   when enabled, every OpenSearch HTTP response body is duplicated in memory so
   the `opensearch_request` log record can carry `response_size`. Purpose:
   operators who need per-request payload sizes for capacity planning or
   debugging large responses. Risk: duplicating every body costs memory and CPU
   proportional to response size — a cluster returning 10 MB index listings
   will allocate 10 MB per call. Off by default because the common case (tool
   calls returning modest JSON) does not need sizes, and the cost is real on
   large responses. Enable only when sizes are actively queried.
3. **Hooks live in `internal/mcpserver/hooks`, split into two sub-packages**
   (revised 2026-12-13, maintainer ruling — replaces the earlier "hooks in
   metrics" split): `hooks.New(m *metrics.Metrics, log *slog.Logger)
   *mcpgo.Hooks` is a thin aggregate that builds ONE `Hooks` value from
   `metricshook.New(m)` (counter logic) and `logginghook.New(log)` (tool-call
   log records); `mcpserver.New` constructs the aggregate and hands it to
   `WithHooks`. The sub-package names are `metricshook` and `logginghook`, not
   `metrics`/`logging`, so importing them next to `internal/metrics` and
   `internal/logging` needs no alias and no stutter. `internal/metrics` keeps
   only the set and the `/metrics` handler plus a minimal `Count(name string)`
   write seam — it no longer imports mcp-go. `metrics.New()`, `metricshook`
   and `logginghook` all run per server, so tests start from empty counters;
   the singleton's reset hooks are gone. The old `hooks/logs.go` (slog
   globals) stays dead.
4. **Discovery is dead, not deferred**: `client.Config.DiscoverNodes` says
   pinned off; `mcpserver` stops the startup probe and the CLI test
   "discovery failure still serves tools/list" becomes "legacy key accepted,
   server starts".
5. **CLI tests move to exec'd child processes** — one `go build` in
   `TestMain`, then real stdin/env/exit-code assertions; the buffer seam
   disappears with cobra.
6. **Tools/client completion is in this slice** — without it the binary does
   not build; behaviour is pinned by the existing tests, so it is
   restoration, not new design.
7. **Usage output is plain**: no styling, `flag.PrintDefaults` format; legacy
   flags hidden via the non-printable-rune name prefix.
8. **`mcpserver` owns its config type**: `Config{Transport, Host, Port}`
   lives in the package; `mcpserver` does not import
   `internal/config` at all. The CLI does the mapping, so the package cannot
   silently grow a dependency on keys it never reads (log level, URL list,
   tool policy).

## Left to the builder (and to the plan)

- Exact SDK method names behind the new client domain wrappers (the package
  comment already names the pattern: `client.Cat.Indices`,
  `client.Indices.Get`).
- The precise hidden-flag spelling (`"\x00mode"` or equivalent) and whether
  the legacy-flag warning text reuses the existing `MarkDeprecated` strings.
- Task ordering: tools/client completion first (everything else compiles on
  it), then `internal/metrics`, then `mcpserver` reassembly, then the CLI,
  then the test rewrites.

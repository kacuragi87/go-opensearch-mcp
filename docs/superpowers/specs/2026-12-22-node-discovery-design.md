# Node discovery — design

Date: 2026-12-22. Status: awaiting maintainer approval.

## Intent and why

Wire the dormant node-discovery config keys into the SDK's node discovery, so
the client refreshes its active endpoints from the cluster in the background. Today `client.New` pins discovery off (`client.go:159`,
`DiscoverNodesOnStart: &noDiscovery`); the key is accepted by the config layer
but does nothing.

This is a Go-SDK feature with **no Python reference**: the Python server builds
a single-host `AsyncOpenSearch(hosts=[url])` with no sniffing
(`refs/.../client.py:885-894`). The maintainer asked for a recurring background
task that updates the cluster's active endpoints.

## Goals

1. `discover_nodes_on_start = true` runs a one-shot discovery on start
   (`DiscoverNodesOnStart`), populating the connection pool from `/_nodes/http`.
2. `discover_nodes_interval = "<dur>"` runs a recurring discovery loop
   (`DiscoverNodesInterval`), re-resolving the endpoint set on every tick.
3. Discovery goroutines are bound to the server's lifecycle context and stop on
   `Close()`.
4. Defaults keep behaviour unchanged (discovery off); existing deployments that
   do not set the keys see no new background traffic.

## Non-goals

- Multi-cluster / `--mode single|multi` (a Python concept absent from this port;
  node discovery is per-transport-pool and independent of cluster selection).
- A custom `Router` / scored routing: the default pool swap is sufficient for
  "update active endpoints". The SDK's router-aware extras (shard placement,
  standby rotation) stay off.
- Exposing discovered nodes as a tool (CatNodes/GetNodes already cover that).

## Approaches considered

1. **SDK-native fields, config-driven (chosen).** Pass `DiscoverNodesOnStart`,
   `DiscoverNodesInterval` and `Context` straight through from `Config`/`New` to
   `opensearch.Config`. The SDK already implements the loop, the pool swap and
   the lifecycle cancellation (`opensearchtransport.go:1061`, `discovery.go`).
   Chosen because it is the smallest complete change: no new goroutine, no new
   abstraction, and it reuses the platform feature the project already depends
   on.
2. **Hand-rolled discovery loop.** Rejected: re-implements `discoveryLoop` and
   pool swapping the SDK already provides, for no benefit.
3. **Drop the key entirely** (Python has no equivalent). Rejected by the
   maintainer, who wants the feature.

## Target design

### `internal/opensearch_client`

- `Config`: rename `DiscoverNodes` → `DiscoverNodesOnStart bool`
  (`toml:"discover_nodes_on_start"`); add `DiscoverNodesInterval time.Duration`
  (`toml:"discover_nodes_interval"`). Update the stale comment on
  `DiscoverNodesOnStart` (the "cannot change routing without a Router" claim is
  false for v4.8.1: discovery swaps `c.mu.connectionPool`, which is the routing
  path when no Router is set).
- `New(ctx context.Context, cfg Config, log *slog.Logger)`: context is the first
  argument (Go convention); pass it as `opensearch.Config.Context`, map
  `DiscoverNodesOnStart` → `DiscoverNodesOnStart` (as `*bool`) and
  `DiscoverNodesInterval` → `DiscoverNodesInterval`. A nil/absent interval keeps
  the loop off.

### `internal/config`

- `openSearchShadow` + `Load`: add `DiscoverNodesInterval` as a
  `tomlutil.Duration` and rename `DiscoverNodes` → `DiscoverNodesOnStart`
  (mirrors `Timeout`), so `discover_nodes_interval = "60s"` decodes.
- `Defaults()`: leave both off (zero value).

### `internal/cli`

- `run.go:107`: `client.New(ctx, cfg.OpenSearch, log)` — `ctx` is already in
  scope (`run.go:83`, the signal context).

### Tests

- Rewrite `TestDiscoverNodesTrueKeepsBackgroundTrafficOff`
  (`client_test.go:242`): it pins the old pinned-off behaviour. Replace with a
  test that `discover_nodes_on_start = true` issues a `/_nodes/http` discovery
  request, and a second that `discover_nodes_interval` triggers a recurring
  discovery.
- `TestLegacyKeyAcceptedServerStarts` (`run_test.go:485`): the key is renamed,
  so the legacy-spelling test needs updating; still asserts the server starts.
- `config.toml.example`: document `discover_nodes_on_start` and
  `discover_nodes_interval`, each with a one-line description of what it
  controls.

## Decisions (maintainer, in conversation)

- Two explicit config parameters: `discover_nodes_on_start` (toggle) and
  `discover_nodes_interval` (duration).
- Context is the first argument of `opensearch_client.New`.
- Recurring background task that updates the active endpoints (not one-shot
  only).

## Left to the builder

- Exact test shape for the recurring case (timing-sensitive; may use a short
  interval and a request counter rather than wall-clock assertions).
- Whether `DiscoverNodesOnStart` should also fire when only
  `DiscoverNodesInterval` is set (SDK treats them independently; recommend
  leaving them independent).
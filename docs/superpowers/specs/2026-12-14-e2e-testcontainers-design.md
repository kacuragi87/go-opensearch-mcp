# Design: e2e tests — testcontainers-go + Dockerfile + mcp-go client

Date: 2026-12-14. Status: proposed. Supersedes `2026-12-14-e2e-test-design.md`
(the docker-compose + stdio-frames approach).

## Intent and why

There are no end-to-end tests in this project. The existing tests cover unit
and handler level (tool logic against httptest, CLI flags, config parsing), but
nothing exercises the full stack: a real MCP client talking to a real server
container talking to a real OpenSearch cluster over the wire. A regression in
protocol negotiation, the HTTP transport, the container build, or the tool
registration would not be caught until a user hits it.

This slice creates the project's first e2e test from scratch: testcontainers-go
starts the OpenSearch cluster, a Dockerfile builds the server image, and the
mcp-go client drives a full MCP session (initialize → tools/list → tools/call × 8)
over streamable HTTP. Everything the production path touches — Dockerfile,
container, HTTP transport, client library, tool handlers, cluster — is
exercised in one test.

## Goals

- Self-contained e2e test: testcontainers starts OpenSearch, no manual steps.
- Server runs as a container built from a Dockerfile — the deployment artifact
  is exercised.
- Real MCP client (mcp-go `client.NewStreamableHttpClient`) — protocol
  negotiation, HTTP transport, and client library all exercised.
- Every indices-group tool called through the client and asserted.
- Gated on Docker availability; skips when Docker is absent so `make all` stays
  green without it.

## Non-goals

- Testing the HTTP transport's SSE/streaming paths (out of scope for the
  indices group).
- Testing error paths through the client (handler-level tests own those).
- Other domains (cluster, documents, observability) — future slices extend the
  same harness.

## Approaches

1. **Both containers in one testcontainers network (chosen).** OpenSearch and
   the server image are started by testcontainers on a shared Docker network.
   The server reaches OpenSearch by container name; the test reaches the server
   via `PortEndpoint` (host-mapped port). Full production path: Dockerfile-built
   image, HTTP transport, real client.
2. **Server as subprocess, OpenSearch in testcontainers.** Faster (no docker
   build), but does not exercise the Dockerfile or the container deployment.
   Rejected: the Dockerfile is a goal.
3. **In-process client (`NewInProcessClient`).** No transport, no CLI, no
   container. Rejected: not e2e.

## The how, as decided

### Dockerfile

`Dockerfile` at the repo root — multi-stage build:

```dockerfile
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /mcp-opensearch ./cmd/mcp-opensearch

FROM alpine:3.20
COPY --from=build /mcp-opensearch /mcp-opensearch
ENTRYPOINT ["/mcp-opensearch"]
```

The image is built by testcontainers (`WithDockerfile`), not by a separate
`docker build` step. `KeepImage: true` so repeated test runs reuse the image.

### Testcontainers network

> **Superseded (2026-12-21):** the server container's `WithEnv` configuration
> below is replaced by a TOML file injected via `WithFiles` + `--config`
> (`2026-12-21-config-and-version-gating-design.md`). The OpenSearch
> container's env is untouched — that config belongs to the OpenSearch image.

- One Docker network created via `network.New(ctx)` (testcontainers-go).
- OpenSearch container: `Run(ctx, "opensearchproject/opensearch:2.19.0", WithEnv(...),
  WithExposedPorts("9200"), WithWaitStrategy(wait.ForHTTP("/")),
  network.WithNetwork(aliases, nw))` — alias `opensearch`.
- Server container: `Run(ctx, "", WithDockerfile(FromDockerfile{Context: ".",
  KeepImage: true}), WithEnv({"OPENSEARCH_URL": "http://opensearch:9200",
  "MCP_TRANSPORT": "http", "MCP_HOST": "0.0.0.0", "MCP_PORT": "9200"}),
  WithExposedPorts("9200"), WithWaitStrategy(wait.ForHTTP("/health/liveness")),
  network.WithNetwork(aliases, nw))` — alias `mcp-server`.
- The test connects the mcp-go client to `http://<host>:<mapped-port>/mcp`
  via `serverCtr.PortEndpoint(ctx, "9200", "http")`.

### Seed data

The existing `seedDevIndex` helper is reused, pointed at the OpenSearch
container's host-mapped URL (`opensearchCtr.PortEndpoint(ctx, "9200", "http")`).
The `dev` index is seeded from the full CSV fixture before the server container
starts (or after — the server reads the cluster on demand, so seeding before or
after does not matter; seeding before is cleaner).

### Test suite structure (testify/suite)

The test uses `testify/suite.Suite` so the stand is built once in `SetupSuite`
and torn down once in `TearDownSuite`; every `Test*` method shares the same
OpenSearch cluster, server container, and MCP client. This avoids rebuilding the
stand per test (docker build + OpenSearch startup + seed ≈ 30s each).

```go
type E2ESuite struct {
    suite.Suite
    ctx    context.Context
    cancel context.CancelFunc
    client *mcpclient.Client
}

func TestE2ESuite(t *testing.T) { suite.Run(t, new(E2ESuite)) }

func (s *E2ESuite) SetupSuite() {
    // Docker availability check → s.T().Skip if absent.
    // Network, OpenSearch, seed, server container, client, Initialize.
}

func (s *E2ESuite) TearDownSuite() {
    // client.Close(), cancel context.
}

func (s *E2ESuite) TestListTools()        { /* ListTools → 8 tools */ }
func (s *E2ESuite) TestListIndexTool()    { /* CallTool ListIndexTool */ }
// ... one Test* method per tool
```

The client negotiates the modern protocol (server/discover) automatically;
the server's `WithStateLess(true)` streamable HTTP handler supports it.

### Assertions

One `Test*` method per tool; each calls through the shared client and asserts
the text prefix via `s.Require()`:

- ListTools → 8 tools.

- ListIndexTool `{"include_detail": false}` → text prefix `Indices:\n`, `dev` in names.
- IndexMappingTool `{"index": "dev"}` → prefix `Mapping for dev:\n`.
- GetIndexInfoTool `{"index": "dev"}` → prefix `Detailed information for index: dev:\n`.
- GetIndexStatsTool `{"index": "dev"}` → prefix `Statistics for index: dev:\n`.
- GetShardsTool `{"index": "dev"}` → shard-table header prefix.
- GetSegmentsTool `{"index": "dev"}` → `Segment information for index: dev:\n`.
- GetAllocationTool `{}` → `Allocation information from /_cat/allocation endpoint:\n`.
- SearchIndexTool `{"index": "dev", "query_dsl": "{\"query\":{\"match\":{\"description\":\"agent\"}}}", "size": 5}` → `Search results from dev (JSON format):\n` with hits > 0.

### Gating

- Docker availability check in `SetupSuite`: if the Docker daemon is
  unreachable, `s.T().Skip("Docker not available; skipping e2e test")`.
- The test does NOT depend on `IT_OPENSEARCH_URL` — testcontainers starts its
  own cluster. The old `IT_OPENSEARCH_URL` gating is removed from this test
  (the integration tests in `internal/tools/indices/` keep theirs).

### Cleanup

- `SetupSuite` registers `testcontainers.CleanupContainer` and
  `testcontainers.CleanupNetwork` via `t.Cleanup` — they run after
  `TearDownSuite`.
- `TearDownSuite` closes the MCP client and cancels the context.
- The server image is kept (`KeepImage: true`) for reuse across runs.

## What's left to the builder

- The Dockerfile (above — mechanical).
- The testcontainers setup: network, two containers, wait strategies, seed.
- The mcp-go client loop: Initialize, ListTools, CallTool × 8, assertions.
- go.mod: add `github.com/testcontainers/testcontainers-go` (and its deps).
- The old `tests/e2e/e2e_test.go` (stdio frames) is deleted — this spec
  creates the first e2e test from scratch; `seed.go` is reused.
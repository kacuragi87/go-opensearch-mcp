# E2E Tests (testcontainers + Dockerfile + mcp-go client) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create the project's first end-to-end test: testcontainers-go starts OpenSearch, a Dockerfile-built server container runs the MCP server, and the mcp-go client drives a full MCP session (initialize → tools/list → tools/call × 8) over streamable HTTP, asserting every indices-group tool.

**Architecture:** Two containers on one testcontainers Docker network. OpenSearch `2.19.0` (alias `opensearch`) and the server image (alias `mcp-server`, built from the repo's Dockerfile). The server reaches OpenSearch by container name; the test reaches the server via host-mapped port. The mcp-go streamable HTTP client negotiates the modern protocol automatically. The test is structured as a `testify/suite.Suite`: `SetupSuite` builds the stand once (network, OpenSearch, seed, server, client, initialize), `TearDownSuite` tears it down, and each `Test*` method exercises one tool against the shared stand.

**Tech Stack:** Go 1.27, mcp-go v1.5.0 (client + server), testcontainers-go v0.45.0, testify v1.12.1 (suite), OpenSearch 2.19.0 image, Docker.

**Spec:** `docs/superpowers/specs/2026-12-14-e2e-testcontainers-design.md`

## Global Constraints

- Gated on Docker availability; `s.T().Skip` in `SetupSuite` when the Docker daemon is unreachable.
- Server image built from `Dockerfile` at repo root, `KeepImage: true`.
- OpenSearch container version pinned to `2.19.0` (maintainer ruling: explicit version, not a floating `2` tag).
- Index name `dev` (maintainer ruling). Fixture: `tests/testdata/registry-servers.csv` (full export, already committed).
- All 8 indices-group tools exercised: ListIndexTool, IndexMappingTool, GetIndexInfoTool, GetIndexStatsTool, GetShardsTool, GetSegmentsTool, GetAllocationTool, SearchIndexTool.
- SearchIndexTool query_dsl uses the `{"query":{...}}` envelope.
- Test code in `tests/e2e/`, NOT in `internal/`.
- `seedDevIndex` helper reused from the previous slice.
- Test structure: `testify/suite.Suite` — `SetupSuite`/`TearDownSuite` for one-time stand build; one `Test*` method per tool.

## Review Focus

- **Docker availability check:** the suite must skip cleanly in `SetupSuite` when Docker is absent, not fail.
- **Network creation:** both containers must join the same testcontainers network; aliases must resolve.
- **Server readiness:** the server container's wait strategy must confirm the MCP server is listening (health endpoint), not just that the container started.
- **Client protocol negotiation:** the mcp-go client must successfully Initialize against the stateless streamable HTTP server; if negotiation fails, the test must report it clearly.
- **Seed data:** the `dev` index must be seeded and refreshed before the tool calls, so SearchIndexTool finds hits.
- **Image rebuild:** `KeepImage: true` must not cause stale-image issues across runs (the Dockerfile context includes the source; a code change should trigger a rebuild).
- **Suite lifecycle:** `SetupSuite` runs once, `TearDownSuite` runs once; containers and network are cleaned via `t.Cleanup` registered in `SetupSuite`, not per-test.

---

### Task 1: Dockerfile

**Files:**
- Create: `Dockerfile` (repo root)

**Interfaces:**
- Consumes: nothing.
- Produces: a multi-stage Dockerfile that builds `cmd/mcp-opensearch` into a minimal image.

- [x] **Step 1: Write the Dockerfile**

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

- [x] **Step 2: Verify the build**

```bash
docker build -t mcp-opensearch:e2e-test .
docker run --rm mcp-opensearch:e2e-test -version
```

Expected: build succeeds; `-version` prints the version.

- [x] **Step 3: Commit**

```bash
git add Dockerfile
git commit -m "build: Dockerfile for the MCP server image"
```

---

### Task 2: Add testcontainers-go dependency

**Files:**
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- Consumes: nothing.
- Produces: `github.com/testcontainers/testcontainers-go` in the module.

- [x] **Step 1: Add the dependency**

```bash
go get github.com/testcontainers/testcontainers-go@v0.45.0
```

- [x] **Step 2: Verify**

```bash
go mod tidy && go build ./...
```

Expected: build succeeds.

- [x] **Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "build: add testcontainers-go dependency"
```

---

### Task 3: E2E test — testify suite with testcontainers + mcp-go client

**Files:**
- Create: `tests/e2e/e2e_test.go` (package `e2e`)

**Interfaces:**
- Consumes: `seedDevIndex` from `seed.go`; the Dockerfile from Task 1; testcontainers-go from Task 2; the CSV fixture at `tests/testdata/registry-servers.csv`.
- Produces: `E2ESuite` (testify suite) with `TestE2ESuite` entry point and one `Test*` method per tool.

- [x] **Step 1: Write the suite**

The test file contains:

1. **`E2ESuite` struct** — embeds `suite.Suite`, holds `ctx`, `cancel`, `client`.
2. **`TestE2ESuite`** — `suite.Run(t, new(E2ESuite))`.
3. **`SetupSuite`** — Docker availability check (`s.T().Skip` if absent); context with 5-minute timeout; `network.New(ctx)`; OpenSearch container `opensearchproject/opensearch:2.19.0` with `WithEnv`, `WithExposedPorts("9200")`, `WithWaitStrategy(wait.ForHTTP("/").WithPort("9200"))`, `network.WithNetwork([]string{"opensearch"}, nw)`; `seedDevIndex`; server container from Dockerfile with `WithEnv({"OPENSEARCH_URL": "http://opensearch:9200", "MCP_TRANSPORT": "http", "MCP_HOST": "0.0.0.0", "MCP_PORT": "9200"})`, `WithWaitStrategy(wait.ForHTTP("/health/liveness"))`, `network.WithNetwork([]string{"mcp-server"}, nw)`; `mcpclient.NewStreamableHttpClient(serverURL + "/mcp")`; `client.Start(ctx)`; `client.Initialize(ctx, ...)`. Containers and network registered via `testcontainers.CleanupContainer`/`CleanupNetwork` (`t.Cleanup`).
4. **`TearDownSuite`** — `client.Close()`, `cancel()`.
5. **`Test*` methods** — one per tool, each calls `s.callTool(name, args, wantPrefix)` which invokes `client.CallTool` and asserts the text prefix via `s.Require()`:
   - `TestListTools` → `client.ListTools` → 8 tools.
   - `TestListIndexTool` → `Indices:\n`, `dev` in names.
   - `TestIndexMappingTool` → `Mapping for dev:\n`.
   - `TestGetIndexInfoTool` → `Detailed information for index: dev:\n`.
   - `TestGetIndexStatsTool` → `Statistics for index: dev:\n`.
   - `TestGetShardsTool` → shard-table header.
   - `TestGetSegmentsTool` → `Segment information for index: dev:\n`.
   - `TestGetAllocationTool` → `Allocation information from /_cat/allocation endpoint:\n`.
   - `TestSearchIndexTool` → `Search results from dev (JSON format):\n` with hits > 0.

- [x] **Step 2: Run to verify gating (no Docker)**

If Docker is unavailable, the suite skips in `SetupSuite`. If Docker is available, proceed to Step 3.

- [x] **Step 3: Run against Docker**

```bash
go test ./tests/e2e/ -run TestE2ESuite -v -count=1 -timeout 300s
```

Expected: PASS — `SetupSuite` builds the stand once, all 9 test methods pass, `TearDownSuite` closes the client.

- [x] **Step 4: Run full suite**

```bash
go test ./... -count=1
```

Expected: PASS (e2e skipped without Docker, everything else green).

- [x] **Step 5: Commit**

```bash
git add tests/e2e/ go.mod go.sum
git commit -m "test(e2e): testify suite + testcontainers + Dockerfile + mcp-go client end-to-end test"
```

---

## Execution order

Tasks 1 → 2 → 3, strictly sequential: Task 3 consumes the Dockerfile from Task 1 and the testcontainers dependency from Task 2.
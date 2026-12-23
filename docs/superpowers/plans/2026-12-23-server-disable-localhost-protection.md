# server.disable_localhost_protection Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `server.disable_localhost_protection` TOML flag (default `false`) that turns off mcp-go's DNS-rebinding protection, so a reverse proxy in front of a loopback bind no longer gets 403 on `/mcp`.

**Architecture:** One bool threaded along the existing config path: `config.Server` → CLI mapping → `mcpserver.Config` → one option arg on `NewStreamableHTTPServer`. No new packages, no validation (bool), no shadow-struct change (`[server]` decodes directly).

**Tech Stack:** Go 1.27, mcp-go v1.5.0 (`WithDisableLocalhostProtection`, `server/streamable_http.go:171`), stdlib `testing`.

**Spec:** `docs/superpowers/specs/2026-12-23-server-disable-localhost-protection-design.md`

## Global Constraints

- TOML key name is exactly `disable_localhost_protection` in `[server]` (binding maintainer ruling; mirrors the library option).
- Default `false` — protection stays on; the flag only disables it. No `Defaults()` entry needed (zero value is the default).
- Package-owns-its-keys rule: `mcpserver` gets its own `Config` field; it never imports `internal/config`.
- Spec and docs in English only (AGENTS.md).
- No new dependencies. Go 1.27.

## Review Focus

- Proxy shape (loopback listener + non-loopback `Host`) with flag on must reach the handler, not 403 — pinned by Task 1's enabled-case test.
- Same shape with flag off must stay 403 — Task 1's default-case test (regression guard on the default posture).
- A typo'd key must be rejected, not silently ignored — the existing full-coverage fixture test (Task 2) covers this: unknown keys fail `tomlutil.Decode`.
- stdio transport unaffected — no code path touches it; no new test needed.

---

### Task 1: Config plumbing + transport option + Host-header tests

**Files:**
- Modify: `internal/config/config.go` (`Server` struct, lines 20–26)
- Modify: `internal/mcpserver/server.go` (`Config` struct, lines 23–34)
- Modify: `internal/mcpserver/transport.go` (`NewStreamableHTTPServer` options, lines 63–68)
- Modify: `internal/cli/run.go` (`mcpserver.Config{...}` literal, lines 141–147)
- Test: `internal/mcpserver/transport_test.go` (new tests; pattern from `TestHTTPTransportServesMCPAndHealth`, lines 18–139)

**Interfaces:**
- Consumes: existing `mcpgo.NewStreamableHTTPServer`, existing `waitFor`/`portOf` helpers in `transport_test.go`.
- Produces: `config.Server.DisableLocalhostProtection bool` (toml tag `disable_localhost_protection`); `mcpserver.Config.DisableLocalhostProtection bool`. Task 2 reads both field names verbatim.

- [ ] **Step 1: Write the failing tests** in `internal/mcpserver/transport_test.go`

Two tests, following the existing serve-and-request pattern (free port via `net.Listen("127.0.0.1:0")`, `New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx)` in a goroutine, `waitFor` on `/health/readiness`, `client.Post(base+"/mcp", ...)` with the initialize body used in `TestHTTPTransportServesMCPAndHealth`, then `tr.CloseIdleConnections()` + `cancel()` + assert `Run` returned nil):

```go
// TestHTTPTransportRejectsNonLocalhostHost pins the default posture: the
// DNS-rebinding protection answers 403 when a loopback listener sees a
// non-loopback Host header — the reverse-proxy shape this package must keep.
func TestHTTPTransportRejectsNonLocalhostHost(t *testing.T) { ... }

// TestHTTPTransportDisableLocalhostProtection flag lets the same request
// through: with the flag set the proxy-shaped request reaches the handler
// (200 on initialize) instead of being rejected.
func TestHTTPTransportDisableLocalhostProtection(t *testing.T) { ... }
```

Both tests build `cfg := Config{Transport: "http", Host: "127.0.0.1", Port: portOf(t, addr)}` (second one adds `DisableLocalhostProtection: true`), build the request with `http.NewRequestWithContext`, set the initialize JSON body, then **override `req.Host = "mcp.example.com"`** before `client.Do(req)` — that is the whole trick; the connection itself stays loopback. Assertions: first test `resp.StatusCode == http.StatusForbidden`; second `resp.StatusCode == http.StatusOK`. Comments must say why (loopback listener + non-loopback Host = `rejectDNSRebinding` path in mcp-go).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/mcpserver/ -run 'TestHTTPTransportRejectsNonLocalhostHost|TestHTTPTransportDisableLocalhostProtection' -v`
Expected: FAIL to compile — `unknown field DisableLocalhostProtection in struct literal`.

- [ ] **Step 3: Add the field to `internal/config/config.go`**

In `Server` struct: `DisableLocalhostProtection bool \`toml:"disable_localhost_protection"\`` with a one-line comment: the DNS-rebinding protection opt-out for reverse-proxy deployments (why: loopback bind + proxied Host header → 403 otherwise).

- [ ] **Step 4: Add the field to `internal/mcpserver/server.go`**

In package-owned `Config`: `DisableLocalhostProtection bool` with a one-line comment referencing the library option it maps to.

- [ ] **Step 5: Wire the option in `internal/mcpserver/transport.go`**

In the `mcpgo.NewStreamableHTTPServer(s.mcp, ...)` options add `mcpgo.WithDisableLocalhostProtection(s.cfg.DisableLocalhostProtection)` — one line, comment: why it exists (reverse proxy behind a loopback bind; see spec).

- [ ] **Step 6: Map it in `internal/cli/run.go`**

Add `DisableLocalhostProtection: cfg.Server.DisableLocalhostProtection,` to the `mcpserver.Config{...}` literal.

- [ ] **Step 7: Run tests and full suite**

Run: `go test ./internal/mcpserver/ -run 'TestHTTPTransportRejectsNonLocalhostHost|TestHTTPTransportDisableLocalhostProtection' -v` → PASS.
Run: `go test ./...` → all green. `go vet ./...` clean. `gofmt -l internal/` clean on touched files.

- [ ] **Step 8: Commit**

```bash
git add internal/config/config.go internal/mcpserver/server.go internal/mcpserver/transport.go internal/cli/run.go internal/mcpserver/transport_test.go
git commit -m "feat(server): disable_localhost_protection flag for reverse-proxy deployments"
```

---

### Task 2: Config fixture coverage + docs

**Files:**
- Modify: `internal/config/testdata/full.toml` (`[server]` block, lines 1–6)
- Modify: `internal/config/toml_test.go` (`specKeys` slice, lines 89–98)
- Modify: `README.md` (`[server]` block, lines 84–89; "HTTP endpoints" section)
- Modify: `config.toml.example` (`[server]` section, lines 41–51)

**Interfaces:**
- Consumes: field name `DisableLocalhostProtection` / toml key `disable_localhost_protection` from Task 1.
- Produces: nothing for later tasks.

- [ ] **Step 1: Extend `testdata/full.toml`**

Add under `[server]` (match the aligned-equals style of the block):
`disable_localhost_protection = true`

- [ ] **Step 2: Add the key to `specKeys` in `internal/config/toml_test.go`**

Append `"disable_localhost_protection"` to the `specKeys` slice (first line, with the other `[server]` keys). The existing `TestFullFileCoversEverySpecKey` anchors the pattern at line start, so this now fails until Step 1 lands — do Step 1 first if running tests mid-task.

- [ ] **Step 3: Run the config tests**

Run: `go test ./internal/config/ -v`
Expected: PASS (fixture coverage + all existing config tests).

- [ ] **Step 4: Document in `README.md`**

In the `[server]` block add:
`disable_localhost_protection = false  # http only; disable mcp-go DNS-rebinding protection (default false)`
In the "HTTP endpoints" section add one sentence: set it when a reverse proxy forwards a non-localhost `Host` header to a loopback bind — the library's default protection then answers 403 on every request.

- [ ] **Step 5: Document in `config.toml.example`**

In `[server]`, commented line matching the file's style:
`## Disable the DNS-rebinding protection (default false). Enable when a reverse`
`## proxy forwards a non-localhost Host header to a loopback bind.`
`# disable_localhost_protection = false`

- [ ] **Step 6: Commit**

```bash
git add internal/config/testdata/full.toml internal/config/toml_test.go README.md config.toml.example
git commit -m "docs(server): document disable_localhost_protection"
```

---

## Verification (whole branch)

`go test ./...`, `go vet ./...`, `gofmt -l` on all touched files. E2E suite untouched (no cluster behavior involved).
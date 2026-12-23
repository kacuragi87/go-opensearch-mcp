# Design: `server.disable_localhost_protection`

Date: 2026-12-23. Size: small change. Status: awaiting maintainer approval.

## Intent and why

Behind a reverse proxy the MCP HTTP endpoint answers `403 Forbidden` on every
request. Cause: mcp-go v1.5.0 enables DNS-rebinding protection by default —
`rejectDNSRebinding` (`server/http_localhost.go:46`, called from
`streamable_http.go:414`) rejects any request whose listener address is
loopback while the request's `Host` header is not loopback. A proxy on
`127.0.0.1` forwarding `Host: mcp.example.com` hits exactly that case.

The library exposes `WithDisableLocalhostProtection(bool)`
(`server/streamable_http.go:171`). This change surfaces it as a config flag in
the `[server]` group and threads it to the HTTP transport.

## Goals / non-goals

- Goal: one opt-out TOML key; default keeps the protection on (zero value).
- Non-goals: host allow-list, CORS, env variables (project is TOML-only),
  stdio changes (no HTTP surface there), validation (bool, nothing to check).

## Naming (binding, maintainer's pick)

`disable_localhost_protection` in `[server]` — mirrors the library option name.

## Approaches considered

1. **Single bool flag, default false (chosen).** Matches the library option
   1:1, no new semantics, keeps today's security posture by default.
2. Host allow-list (`allowed_hosts = [...]`). More correct for proxies, but a
   feature nobody asked for; the flag covers the reported case.
3. Auto-disable when `host` is non-loopback. Magic behavior that changes
   security silently — rejected.

## How

The mapping path `config.Server -> cli -> mcpserver.Config` already exists for
Transport/Host/Port; this repeats that pattern.

1. `internal/config/config.go` — add to `Server`:
   `DisableLocalhostProtection bool \`toml:"disable_localhost_protection"\``
2. `internal/config/toml.go` — no change needed: `[server]` decodes directly
   (no shadow struct for it), zero value `false` is the documented default.
3. `internal/mcpserver/server.go` — add `DisableLocalhostProtection bool` to
   the package-owned `Config` (package-owns-its-keys rule).
4. `internal/mcpserver/transport.go` — add
   `mcpgo.WithDisableLocalhostProtection(s.cfg.DisableLocalhostProtection)` to
   the `NewStreamableHTTPServer` options.
5. `internal/cli/run.go` — map the field in the `mcpserver.Config{...}` literal.

## Tests

- `internal/config/testdata/full.toml` — add the key under `[server]`; add
  `disable_localhost_protection` to `specKeys` in `toml_test.go`
  (full-coverage convention).
- `internal/mcpserver/transport_test.go` — two cases on a real listener,
  following the existing `New(cfg, logging, nil).Run(ctx)` + `portOf`/`waitFor`
  pattern:
  - default (`false`): `POST /mcp` with `req.Host = "mcp.example.com"` → 403.
  - `DisableLocalhostProtection: true`: same request (initialize body from the
    existing tests) → 200, which also pins that the request reaches the
    handler.

  The server binds `127.0.0.1`, so the listener address is loopback and the
  protection path is exercised — the exact proxy shape.

## Docs

- `README.md`: one line in the `[server]` block plus a sentence in
  "HTTP endpoints" on when to enable it (reverse proxy in front of a loopback
  bind).
- `config.toml.example`: commented line with the default, in `[server]`.

## What's left to the builder

- Exact test placement (extend `transport_test.go` vs new file) — either fits
  conventions; pick whichever keeps the diff smallest.
- Wording of the README/example comment lines.

## Verification

`go test ./...`, `go vet ./...`, `gofmt -l` on touched files. E2E untouched
(no cluster behavior involved).

Cost if wrong: low — one opt-out bool; default preserves today's posture.
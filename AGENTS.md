# AGENTS.md

## Documentation language

**Specs and plans are written in English only.** This covers everything under
`docs/superpowers/specs/`, `docs/superpowers/plans/`, and any other design, spec, or
plan document added later.

- Do not add new specs or plans in any other language.
- Do not translate English specs back into another language.
- Conversation with the maintainer may happen in any language; the artifacts stay English.

## Repository

Go port of `opensearch-mcp-server-py`. Module `github.com/kacuragi87/go-opensearch-mcp`,
Go 1.27. The Python implementation and reference projects live in `refs/` and are
read-only inputs.

Design document: `docs/superpowers/specs/2026-11-14-go-opensearch-mcp-core-design.md`.

## Working agreement

- The spec is the source of truth for contracts: tool names, schemas, output formats,
  config keys, env names, metrics. Code that diverges from the spec is a bug in one of
  the two; fix the spec first, then the code.
- Tests are local by default. Integration tests are gated on `IT_OPENSEARCH_URL` and
  skip when it is unset, so `make all` stays green without Docker.
- Keep package dependencies pointing downward: domains → `toolkit` → `config`,
  `opensearch`. No cycles.

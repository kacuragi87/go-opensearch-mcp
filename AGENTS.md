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

## Working agreement

- The spec is the source of truth for contracts: tool names, schemas, output formats,
  config keys, env names, metrics. Code that diverges from the spec is a bug in one of
  the two; fix the spec first, then the code.
- Tests are local by default. E2E tests are gated on Docker availability and
  skip when it is unset, so `go test ./...` stays green without Docker.
- Keep package dependencies pointing downward: domains (`internal/tools/*`) →
  `toolkit` (`internal/tools/format`) → `config`, `opensearch`
  (`internal/opensearch_client`). The aggregator (`internal/tools`) and
  `internal/config` may import domain packages for typed config blocks;
  `internal/mcpserver` may import `internal/tools` for `Register`. No cycles.

## Memory (comem)

- comem is the Cognitive Memory tool agents use in this repo
  ([gitverse.ru/llms/comem](https://gitverse.ru/llms/comem)); install it before
  working with the memory records.
- After each completed step (task implemented, reviewed, committed), record **one
  decision/point record per meaningful choice** into comem — not a raw run log. A record
  carries: the decision, the why, evidence (file:line, measured output) when a library or
  behavior claim was verified, and the cost if wrong. The next session must be able to
  reuse the previous step's details without re-deriving them.
- Raw test/mutation outputs are never stored; only the conclusions and the rulings.
- Maintain a single rolling **state pointer** record (current slice, commits, in-flight
  work, binding maintainer rulings); revise it instead of stacking copies.
- Maintainer rulings made in conversation (e.g. "no invented defensive checks for
  errors the maintainer controls") are binding and recorded the same way.

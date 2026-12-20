# Analytics Category Superset — Design (Slice A)

Date: 2026-12-21. Amends: `2026-12-20-tools-filtering-design.md` §4 (built-in categories).

## Intent

Python's `BUILTIN_CATEGORY_TOOLS` defines `analytics` as a superset of
`observability ∪ skills`, and a tool may belong to several categories. The
stamping resolves overlaps last-wins (a dict comprehension over the merged
category map), so PPLQueryTool's `_meta.category` is `"analytics"`, not
`"observability"`. The Go port stamped exactly one category per tool and left
`analytics` empty — so `enabled_categories=["analytics"]` silently returned
zero tools. Maintainer ruling (2026-12-20): tools are not limited to one
category; replicate the Python behaviour.

## Goals

1. `analytics` = observability ∪ skills (in Go: `{PPLQueryTool}`); membership
   may overlap across categories.
2. Stamping: `_meta.category` = the LAST category (in a defined order) that
   contains the tool — Python last-wins parity. PPLQueryTool → `"analytics"`.
3. Filters keep their membership-based mechanism unchanged: enabled/disabled
   categories and `allow_write_categories` accept `"analytics"` and resolve it
   to PPLQueryTool.
4. The coverage test pins the superset RELATIONSHIP, not one-category-per-tool.

## Non-goals

- Porting the skills tools (DataDistribution, LogPatternAnalysis,
  MetricChangeAnalysis) — backlog / separate slice.
- Python's YAML/env insertion order for user categories in stamping: Go's TOML
  map decoding has no insertion order; user categories are sorted
  alphabetically (determinism over file-order parity).

## Design

### Category map (`internal/tools/filter.go`)

```go
"observability": {"PPLQueryTool"},
"skills":        {}, // none of Python's skills tools ported
"analytics":     {"PPLQueryTool"}, // observability ∪ skills
```

The coverage test pins `analytics == observability ∪ skills` as a set
identity, so a future skills port keeps the relationship true automatically.

### Stamping (`internal/tools/register.go`, `internal/tools/toolspec.go`)

Remove the `Category` field from `ToolSpec`; the category map becomes the
single source of truth. The field duplicated the map and could drift from the
last-wins resolution (a spec saying `observability` while the map's last-wins
says `analytics` — two sources of truth for one fact).

At registration, resolve each tool's stamp:

- Order: built-in categories in Python's `BUILTIN_CATEGORY_TOOLS` order minus
  `memory` (not ported): `core_tools, search_relevance, agentic_memory,
  observability, skills, analytics`; then user-defined categories
  (`Config.Categories`) sorted alphabetically.
- Stamp = the last category in that order whose list contains the tool, using
  the same case-insensitive membership resolution as the filters.
- A tool in no category gets no stamp (unchanged behaviour).

User categories participate because Python's merged map does: a user category
can re-stamp its tools (e.g. `finops = [GetAllocationTool]` stamps
`"finops"`). `validate.go` already rejects user categories that shadow built-in
names, so there is no ordering ambiguity between a built-in and a same-named
user category.

### `validate.go`

No change — `builtinCategories()` already reserves all six names including
`analytics`.

### Tests

- Coverage test rewrite: 43 distinct tools, each appearing at least once;
  `analytics == observability ∪ skills` (set identity); PPLQueryTool appears
  exactly twice (observability, analytics); every other tool exactly once.
- Stamping: PPLQueryTool expects `"analytics"` (was `"observability"` in
  `register_test.go`); new test — a user category re-stamps its tools; new test
  — stamp resolution is deterministic across runs.
- Count tests (transport/cli/e2e, 43 with all categories enabled) unchanged —
  category membership does not change registration counts.

### Docs

- README: `analytics` is no longer empty; document the superset and the
  last-wins stamping rule.
- `filter.go` doc comment updated (the "analytics is empty because…" rationale
  dies with this change).
- A pointer note in the 2026-12-20 spec §4 marking it amended by this document.

## Risk

Small. One package (`internal/tools`); no config or wire-protocol changes
except the `_meta.category` VALUE for PPLQueryTool (`"observability"` →
`"analytics"`) — that value change is the parity intent, and clients grouping
tools by category will see PPLQueryTool under analytics.
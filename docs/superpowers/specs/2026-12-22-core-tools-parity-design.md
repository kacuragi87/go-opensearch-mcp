# Core-tools parity: implement the four generated core tools and align all categories with the Python reference

Date: 2026-12-22
Status: draft for maintainer approval
Supersedes: the category-content ruling recorded in 2026-12-20-tools-filtering-design.md (`core_tools` = Go functional grouping of 16)

## Intent

The Go port's `core_tools` category diverges from the Python reference in two ways:

1. Four tools that Python lists in `core_tools` were never ported: **ClusterHealthTool,
   CountTool, ExplainTool, MsearchTool**. In Python they are generated at startup by
   `src/tools/tool_generator.py` from the OpenSearch API specification (operation groups
   `msearch`, `explain`, `count`, `cluster.health`); the Go port has no equivalent.
2. The Go `core_tools` category is a functional grouping of 16 tools (indices 8 + cluster 7 +
   GenericOpenSearchApi) — a deliberate deviation ruled on 2026-12-20. Python's `core_tools`
   is a different list of 9 tools, and the 11 Go tools that Python leaves uncategorized
   (GetClusterState, GetNodes, CatNodes, GetNodesHotThreads, GetLongRunningTasks,
   GetQueryInsights, ListClusters, GetIndexInfo, GetIndexStats, GetSegments, GetAllocation)
   currently ride in Go's `core_tools`.

Maintainer ruling (2026-12-22, this session): implement the four missing tools and align ALL
built-in categories with Python's `BUILTIN_CATEGORY_TOOLS`, membership adjusted for tools that
were deliberately not ported ("с учетом отказа от реализации части тулов").

Intended consequence (part of parity, confirmed by the maintainer): the default-visible tool
set drops from 16 to 9 — exactly Python's default. The 11 uncategorized tools stay registered
and remain explicitly enable-able (`enabled_tools` / regex / user category), exactly as in
Python. Nothing is removed from the registry.

## Goals

- Implement ClusterHealthTool, CountTool, ExplainTool, MsearchTool pinned to the Python
  generator's contract (§Pinned contract).
- Realign `BuiltinCategoryTools` + `builtinCategoryOrder` with Python's seven categories
  (core_tools, memory, search_relevance, agentic_memory, observability, skills, analytics),
  membership = ported tools only.
- Update every test count, doc, and example that encodes the old shape (catalog 43 → 47;
  default visible 16 → 9). Known non-test sites: `internal/cli/run.go` (hardcoded
  `ConfigLoaded(..., 43, 0)` + comment), `internal/tools/doc.go`, comments in
  `internal/tools/register.go` and `internal/tools/filter.go` — grep for 43/16 to catch the rest.
- `go test ./...` green; `go vet` and `gofmt` clean.

## Non-goals

- Porting the runtime OpenAPI fetch/generator (the Go registry is static by design).
- Porting the memory tools (deferred — AWS dependency) or the skills tools (not ported).
- Serverless (AOSS) filtering — not ported to Go at all.

## Anti-goals

- Do not remove the 11 uncategorized tools from the registry.
- Do not "fix" the generator's GET-always endpoint selection — parity means reproducing it,
  quirks included.
- Do not edit the historical specs (2026-12-19/20/21); this doc supersedes the
  category-content ruling.

## Constraints

- The spec is the source of truth for contracts (repo AGENTS.md). The Python reference in
  `refs/` is read-only input.
- Package dependency direction: domains → toolkit → config/opensearch_client; the aggregator
  (`internal/tools`) owns the registry and the category tables.
- Tests local by default; e2e gated on Docker availability.
- Specs and plans in English only.

## Approaches

### The four tools: static pin vs runtime generation vs hand-written

- **A. Static pin (chosen).** Freeze the generator's observable output — endpoints, schemas,
  body handling, endpoint selection — into four conventional Go tools. Deterministic, offline,
  matches `buildRegistry`'s data-driven design. Cost: the pin goes stale if upstream changes
  the OpenAPI spec, while Python (which fetches at runtime) drifts with it. Accepted: the Go
  port has never fetched remote specs, and the pin records its source and date.
- **B. Port the runtime generator.** Fetch cluster.yaml/_core.yaml at startup and generate.
  Rejected: network dependency at startup, a non-deterministic tool set, and heavy machinery
  for four tools; the Go registry is deliberately static data.
- **C. Hand-written domain tools.** Fixed endpoints, typed parameters. Rejected: it loses the
  generator's observable contract (optional-index endpoint shapes, NDJSON body conversion,
  JSON-string validation) — i.e. diverges from the reference the maintainer wants pinned.

### Categories: mirror Python vs keep the functional grouping

- **A. Mirror Python (chosen — maintainer ruling).** `BuiltinCategoryTools` = Python's seven
  categories with membership = ported tools; `memory` and `skills` present but empty;
  `builtinCategoryOrder` = Python's full iteration order; the 11 Go-specific tools uncategorized.
- **B. Keep the 2026-12-20 functional grouping (16).** Rejected by the maintainer this session.

## Pinned contract (Python reference)

### Source of the four tools

`refs/opensearch-mcp-server-py/src/tools/tool_generator.py`: at startup the Python server
fetches `cluster.yaml` and `_core.yaml` from
`https://raw.githubusercontent.com/opensearch-project/opensearch-api-specification/refs/heads/main/spec/namespaces`
and generates one tool per operation group in `SUPPORTED_OPERATIONS = ['msearch', 'explain',
'count', 'cluster.health']` (`generate_tools_from_openapi`, ~line 302). The data below was
extracted from those files on 2026-12-22 (main branch) and is pinned statically.

### Endpoints (pinned from the spec, file order)

| Tool | Group | Endpoints (file order) | http_methods | requestBody | x-version-added |
|---|---|---|---|---|---|
| CountTool | count | `GET /_count`, `POST /_count`, `GET /{index}/_count`, `POST /{index}/_count` | GET, POST | yes (optional) | 1.0 |
| MsearchTool | msearch | `GET /_msearch`, `POST /_msearch`, `GET /{index}/_msearch`, `POST /{index}/_msearch` | GET, POST | yes (required) | 1.0 |
| ExplainTool | explain | `GET /{index}/_explain/{id}`, `POST /{index}/_explain/{id}` | GET, POST | yes (required) | 1.0 |
| ClusterHealthTool | cluster.health | `GET /_cluster/health`, `GET /_cluster/health/{index}` | GET | no | 1.0 |

Tool names derive as the generator does: group name parts title-cased, joined, `Tool` suffix
(`cluster.health` → `ClusterHealthTool`).

### Endpoint selection → always GET

`select_endpoint` (tool_generator.py ~174) stable-sorts the endpoints by the number of supplied
path parameters (descending) and returns the first whose path parameters are all supplied.
"Supplied" means non-empty: `valid_params` excludes `''`/`None`, so an empty `index` falls back
to the no-index endpoint — never `GET //_count`. Because `get:` precedes `post:` under every
path in the spec file and the sort preserves file order for ties, the GET variant always wins:

- CountTool: index given → `GET /{index}/_count`; else `GET /_count`.
- MsearchTool: index given → `GET /{index}/_msearch`; else `GET /_msearch`.
- ExplainTool: `GET /{index}/_explain/{id}` (index+id required; both endpoints identical).
- ClusterHealthTool: index given → `GET /_cluster/health/{index}`; else `GET /_cluster/health`.

The body rides along on the GET request: the generator passes `body` to `perform_request`
regardless of method. Go wrappers must therefore send the body with GET — they call `coreRaw`
directly and must NOT reuse `GenericAPIRaw`, which drops the body for GET/DELETE/HEAD (that
drop mirrors Python's *generic* tool, a different contract). The spec lists `requestBody` on
these GET endpoints, so the server accepts it; e2e verifies against a live cluster.

### Schemas (single-mode shape)

The generator adds `baseToolArgs` (connection fields) to every generated schema, stripped in
single mode; the Go port is single-cluster and its tools carry no connection fields (house
convention, unchanged). Path parameters come from the spec. Query parameters are absent: the
spec's parameters are `$ref` entries without an inline `name`, and `extract_parameters`
(~line 96) skips them — so the generated tools accept no query params.

- **CountTool**: `index` (string, optional), `body` (any, optional). Description (verbatim
  from the spec): "Returns number of documents matching a query." Body description:
  "Request body" (the generator's default — there is no `BODY_DESCRIPTIONS` entry for count).
- **MsearchTool**: `index` (string, optional), `body` (any, required). Description:
  "Allows to execute several search operations in one request." Body description:
  "Request body as NDJSON format: alternating lines of header and query objects ending with
  \n. Alternatively, pass a JSON array [header, query, header, query, ...] and the tool will
  convert it to NDJSON for you." (`BODY_DESCRIPTIONS['msearch']`).
- **ExplainTool**: `index` (string, required), `id` (string, required), `body` (any, required).
  Description: "Returns information about why a specific document matches (or doesn't match)
  a query." Body description: "Request body containing the query to explain."
  (`BODY_DESCRIPTIONS['explain']`).
- **ClusterHealthTool**: `index` (string, optional). Description: "Returns basic information
  about the health of the cluster."

Required flags: explain's `index`/`id` are required (path parameters present in all endpoints
of the group — `extract_parameters` ~line 117); `body` is required for explain and msearch
(hard-coded ~line 122); count's `body` is optional. Python's generated path-parameter
properties carry `title`+`type` only; Go adds minimal descriptions per house convention —
content-neutral, noted as a deviation. Required-field errors are Go house-style messages
(mcp-go does not enforce schema `required` at call time); pydantic's exact validation text is
not part of the wire contract.

### Body processing (`process_body`, ~line 130)

- **MsearchTool**: string body → try JSON parse; if the result is an array → NDJSON (each
  element on its own line, trailing `\n`); otherwise treat the string as NDJSON text, ensuring
  a trailing `\n`. Non-string array body → NDJSON. Object body → passed through unchanged.
  Go keeps elements byte-exact via the raw-envelope pattern instead of re-serializing —
  semantically identical NDJSON lines (Python's `json.dumps` spacing is not wire-relevant).
- **CountTool / ExplainTool**: string body → must be valid JSON; invalid → error
  `Invalid JSON in body parameter: <first 100 chars>...` (verbatim message shape);
  empty/whitespace-only string → no body. Object body → passed through byte-exact.

### Response and errors

Python returns `json.dumps(response)` (or the raw string for text responses). Go returns the
raw response bytes (house pattern, as `GenericOpenSearchApiTool`) — content-equivalent JSON;
whitespace may differ. Errors go through `format.ToolError` + `NewToolResultError` (house
equivalent of Python's `log_tool_error`).

### Registry metadata

- `min_version`: `1.0` for all four → Go `MinVersion: 1.0.0` plus the per-call
  `CheckVersion(1.0.0)` every Go handler carries. (Python's `1.0` and Go's `1.0.0` gate
  identically.)
- `http_methods`: all four include GET → they survive Python's write filter → Go
  `WriteOnly: false`, `BypassWrite: false`.
- Category: all four → `core_tools`.

### Category structure (Python `BUILTIN_CATEGORY_TOOLS`, tool_filter.py ~217)

Seven categories in iteration order: `core_tools` (9), `memory` (3), `search_relevance` (19),
`agentic_memory` (7), `observability` (1), `skills` (3), `analytics` (4 = observability ∪
skills). Python's default enabled set: `core_tools` only (`memory` is auto-enabled only when
memory tools are registered — never in Go). Python's own test fixture enables everything with
`OPENSEARCH_ENABLED_TOOLS_REGEX='.*'` (integration_tests/conftest.py ~524).

Uncategorized in Python (registered, invisible by default): the 11 tools listed in §Intent.

## Decisions

1. **Maintainer:** implement the four tools; align all categories with Python (this session).
   Supersedes the 2026-12-20 category-content ruling.
2. **Maintainer (implied by "accounting for the refusal to implement some tools"):**
   categories whose tools were not ported stay structurally present but empty.
3. **Builder — package placement:** ClusterHealthTool → `internal/tools/cluster` (cluster-domain
   read, beside GetClusterState); CountTool/ExplainTool/MsearchTool → `internal/tools/indices`
   (index/document-level reads, beside SearchIndexTool). Client wrappers: `ClusterHealthRaw`
   in `cluster_group.go`; `CountRaw`, `ExplainRaw`, `MsearchRaw` in `indices_group.go` — all via
   the existing `coreReq`/`coreRaw` pattern (body sent with GET).
4. **Builder — memory category:** add `memory` as an empty built-in category, place it in
   `builtinCategoryOrder` at Python's position (between core_tools and search_relevance), and
   add it to `validate.go`'s reserved names. Rationale: full structural parity; `skills`
   already sets the empty-built-in precedent; the reserved-name policy must be uniform. Most
   reversible decision in this doc — if the maintainer prefers memory absent (the previous
   ruling excluded it), drop the entry and the reservation; nothing else depends on it.
5. **Builder — path escaping:** `index`/`id` path segments go through `url.PathEscape` (the
   agenticmemory house ruling). Python's generator interpolates raw; escaping is invisible for
   ordinary index names and closes a path-injection hole. Noted deviation.
6. **Builder — full-catalog tests:** switch from "enable all categories" to
   `enabled_tools_regex = [".*"]` — Python's fixture approach — because the 11 uncategorized
   tools belong to no category. Category-based expectations recompute (default visible 9;
   all-categories 36; version-gate arithmetic per test config).
7. **Builder — no generic selection machinery:** the pinned endpoint lists collapse to
   per-tool conditionals (GET always wins, §Endpoint selection). A ported `select_endpoint`
   would be dead generality; the derivation is recorded in the wrappers' comments instead.

## Test strategy

- **Tool unit tests** (indices/cluster packages, httptest fake cluster): schema shape (names,
  required flags, descriptions); endpoint selection with/without index; body handling (msearch:
  JSON-array string → NDJSON, NDJSON string → trailing newline added, object → passthrough;
  count/explain: invalid JSON string → the pinned error message, empty string → no body);
  required-field errors; CheckVersion message on an old cluster.
- **Client wrapper tests:** method+path per shape, body present on GET, index/id escaping, no
  query string.
- **filter_test.go:** core_tools = the 9 Python tools; memory/skills empty; analytics =
  [PPLQueryTool]; the 11 tools stamp no category (`_meta` absent) and appear in no built-in
  category map — the distinct count across the category maps is 36 (9+19+7+1; PPLQueryTool sits
  in both observability and analytics and counts once), while the 47-tool catalog size is pinned
  by register_test.go; per-category counts.
- **register_test.go:** catalog 47; default filter → exactly the 9 core tools; write-filter
  arithmetic (47 − 16 write-only = 31; allow_write_categories → 47 − 5 = 42); full-catalog via
  regex.
- **minversion_table_test.go:** +4 tools at 1.0.0; the table-length check follows.
- **transport_test.go / run_test.go / e2e_test.go:** 43 → 47; configs per decision 6.
- **Version-gate tests:** recompute per actual test config — e.g. fake 2.19.0 with all
  categories: 9 core + PPLQuery = 10; with regex `.*`: 47 − 26 gated (19 search_relevance +
  7 agentic_memory) = 21.
- **e2e:** live-cluster coverage for the four tools (seed a document for explain/count;
  msearch with two NDJSON queries; cluster health). Risk: if the live cluster rejects a body
  on GET, that is Python-identical behavior — report to the maintainer, do not silently
  diverge.

## Docs

- README.md: package table (indices 11 reads, cluster 8 reads), catalog total 47, default
  visible set 9, built-in category list with memory/skills empty, note on the 11 uncategorized
  tools (registered, enable explicitly).
- config.toml.example: built-in category names comment (+memory).
- tests/README.md, tests/e2e/README.md: default visible 16 → 9; full-catalog config.
- This spec is committed; the 2026-12-20 filtering spec stays as history (its divergence note
  is superseded by this doc).

## Follow-up (after implementation)

- Revise memory 01a29320 (the filtering ruling): its core_tools-content clause is superseded.
- New ruling record + state-pointer revision (repo AGENTS.md memory protocol).

## Left to the builder

- Exact per-test arithmetic: the plan enumerates every count change.
- e2e seed details for explain (a known doc id) and msearch (two queries).
- Whether `builtinSkillsTools`/`builtinObservabilityTools` package vars keep their names or
  become inline literals.
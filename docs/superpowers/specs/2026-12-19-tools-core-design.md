# Core tools group (PPL + generic API) — design

## Intent

Add the fourth tool domain: the two "core" tools from the Python reference that
do not belong to indices, cluster or search — `PPLQueryTool` and
`GenericOpenSearchApiTool`. They land in a new package `internal/tools/core`,
and the category for them is the existing built-in `core_tools` (the name the
Go config already reserves in `internal/config/validate.go` and the Python
reference uses for these tools' peers in `BUILTIN_CATEGORY_TOOLS`).

The maintainer first suggested the group name "common"; on review he chose
`core` / `core_tools` to stay closest to the Python reference, which has no
`common` category.

## Goals

- Port `PPLQueryTool` (POST `/_plugins/_ppl`, min_version 2.0.0) and
  `GenericOpenSearchApiTool` (arbitrary path/method, min_version 1.0.0) with
  parity to the Python implementations in `refs/` for schemas, messages and
  endpoint behaviour. Error strings follow the repo-wide convention (bare
  `format.ToolError` messages), not Python's `log_tool_error` operation
  prefixes — the same choice every other domain makes.
- Follow the cluster/search slice shape exactly: client wrapper(s) in
  `internal/opensearch_client/core_group.go`, one file per tool in
  `internal/tools/core/`, `Register(s, c)` wired from `internal/tools/register.go`.
- Exported tool-name constants (`ToolNamePPLQuery`, `ToolNameGenericOpenSearchAPI`)
  used by all tests instead of literals (binding ruling, 2026-12-15).

## Non-goals

- Write policy (`allow_write`): deferred per the binding ruling — the tools
  register unconditionally like the other 34. The Python
  `GenericOpenSearchApiTool` blocks write methods at runtime when writes are
  disabled; the Go port does NOT implement that check in this slice (the CLI
  policy slice owns it, same as the search group's 19 write tools).
- No new TOML/config keys: neither tool has settings (parameters are call args).
- No category filtering yet: the filter policy is not wired for any group;
  `core_tools` is only referenced as the reserved category name.

## Approaches considered

1. **`internal/tools/core` package, category `core_tools`** — chosen. Matches
   the existing domain-package convention and the reference's category naming.
2. `internal/tools/common` package, new category `common` — rejected: diverges
   from the Python reference (no `common` category exists there) and adds a new
   reserved name to `validate.go` for no gain.

## Python contract (source of truth: refs/opensearch-mcp-server-py)

### PPLQueryTool (`src/tools/tools.py` ppl_query_tool, `src/opensearch/helper.py` ppl_query, `tool_params.py` PplQueryArgs)

- Schema: `query` (string, required), `format` (string, default `"jdbc"`).
- HTTP: POST `/_plugins/_ppl`, body `{"query": <query>}`; query param
  `format=<fmt>` is sent only when `format != "jdbc"` (helper sends `params`
  only when fmt differs from jdbc).
- min_version 2.0.0.
- Response: `format_json(result)` unless the result is already a string;
  message `PPL query results:\n<formatted>`.
- Formats `csv`/`raw` return text (Python's transport may surface the raw text
  through the error path — Go's `doRaw` returns the response bytes for any
  status the error mapping does not catch; parity is by endpoint behaviour,
  pinned by test, not by error-path emulation).

### GenericOpenSearchApiTool (`src/tools/generic_api_tool.py`)

- Schema: `path` (string, required, must start with `/`), `method` (string,
  default `GET`, one of GET/POST/PUT/DELETE/HEAD/PATCH, case-insensitive via
  upper), `query_params` (object, optional), `body` (any, optional — only sent
  for POST/PUT/PATCH), `headers` (object of strings, optional).
- min_version 1.0.0.
- Message: `OpenSearch API Response (<METHOD> <path>)` + ` with query params: <params>`
  when query_params present, then `:\n` + formatted response.

## Go shape (mirrors cluster slice)

- `internal/opensearch_client/core_group.go`:
  - `PPLQueryRaw(ctx, query, format string) ([]byte, error)` — POST
    `/_plugins/_ppl` with body `{"query":query}` and `?format=` when format
    differs from `jdbc`; raw bytes verbatim (the `doRaw`/`searchRaw` pattern,
    no SDK typed method exists for `/_plugins/_ppl`).
  - `GenericAPIRaw(ctx, method, path string, query url.Values, body []byte, headers map[string]string) ([]byte, error)`
    — arbitrary method/path via the same raw-request pattern.
  - Both error-mapped exactly like the cluster wrappers (status →
    `errorTypeForStatus`, deadline → `ErrTimeout`, else `ErrUpstream`).
- `internal/tools/core/`: `register.go` (Register, no cfg),
  `pplquery.go` (`ToolNamePPLQuery`, version gate 2.0.0, `format.ToolError`
  on errors), `genericapi.go` (`ToolNameGenericOpenSearchAPI`, version gate
  1.0.0, method/path validation as tool errors).
- `internal/tools/register.go`: `core.Register(s, c)` after `search.Register`.
- Tool count 34 → 36 in `internal/mcpserver/transport_test.go`,
  `internal/cli/run_test.go`, `tests/e2e/e2e_test.go` (both the comparison AND
  the Errorf message — cluster-slice lesson).

## Tests

- Client table test `core_group_test.go` (method/path/query/verbatim body per
  wrapper, cluster_group_test.go pattern) + error mapping test.
- Handler unit tests per tool (fake cluster client, cluster testhelpers pattern):
  schema defaults, version gate, message format, verbatim body.
- E2E wire tests in `tests/e2e/e2e_test.go` — the only live-cluster layer:
  the per-group gated integration tests (IT_OPENSEARCH_URL) were removed in
  favour of e2e, so this slice adds no integration_test.go.
- Count assertions updated in the three files.

## Decisions left to the builder

- Exact `format.ToolError` operation strings and message wording (Python
  parity: `PPL query results:`, `OpenSearch API Response (METHOD path)`).
  Validation errors are bare messages per the repo-wide convention, not
  Python's `Error validating request:` prefix.
- `GenericAPIRaw` query-param encoding via `url.Values.Encode` (percent-encoding
  is the established wire fact from the cluster slice). Numbers are decoded
  with `json.Number` so integers above 2^53 keep their literal form on the
  wire.
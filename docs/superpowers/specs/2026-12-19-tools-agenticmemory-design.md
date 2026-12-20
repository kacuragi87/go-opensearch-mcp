# Agentic memory tools group — design

## Intent

Add the fifth tool domain: the seven agentic-memory tools from the Python
reference's `AGENTIC_MEMORY_TOOLS_REGISTRY`
(`src/tools/agentic_memory/actions.py`): `CreateAgenticMemorySessionTool`,
`AddAgenticMemoriesTool`, `GetAgenticMemoryTool`, `UpdateAgenticMemoryTool`,
`DeleteAgenticMemoryByIDTool`, `DeleteAgenticMemoryByQueryTool`,
`SearchAgenticMemoryTool`. They talk to the ML Commons memory containers API
(`/_plugins/_ml/memory_containers/...`, min_version 3.3.0) — plain REST, no
AWS/boto3/semantic-enrichment dependency (unlike the deferred `memory` group
in README Known limitations). New package `internal/tools/agenticmemory`,
category `agentic_memory` (the Python reference's name in
`tool_filter.py BUILTIN_CATEGORY_TOOLS`).

The `OPENSEARCH_MEMORY_*` removed-prefix warning in `internal/config/env.go`
was written when the family had no Go counterpart; it is an open-ended
"unknown family" rule, not a prohibition. This slice makes
`OPENSEARCH_MEMORY_CONTAINER_ID` a real, applied key — the family rule stays
for every other `OPENSEARCH_MEMORY_*` name.

> **Superseded (2026-12-21):** the `OPENSEARCH_MEMORY_CONTAINER_ID` env
> binding is removed (`2026-12-21-config-and-version-gating-design.md`) —
> the TOML `[tools.agentic_memory] memory_container_id` key remains the
> only configuration path.

## Goals

- Port all seven tools with parity to the Python reference for schemas,
  messages, validation rules and endpoint behaviour.
- Port the `memory_container_id` injection contract: the call argument wins
  when provided; otherwise the configured value (TOML or env) fills it in;
  error naming the setting when neither exists.
- Follow the cluster/search/core slice shape: client wrappers in
  `internal/opensearch_client/agenticmemory_group.go`, one file per tool in
  `internal/tools/agenticmemory/`, `Register(s, c, cfg)` wired from
  `internal/tools/register.go` (cfg needed — the group has settings, unlike
  the other groups).
- Exported tool-name constants (`ToolNameCreateAgenticMemorySession` etc.)
  used by all tests instead of literals (binding ruling, 2026-12-15).

## Non-goals

- Write policy (`allow_write`): deferred per the standing ruling — the tools
  register unconditionally like the other 36.
- No category filtering wiring: same as every other group (the filter policy
  is not wired; `agentic_memory` is only the reserved category name).
- The AWS-backed `memory` group (SaveMemoryTool et al.) stays deferred —
  unchanged README Known limitations entry.

## Approaches considered

1. **Port the reference contract exactly: `memory_container_id` as an
   optional tool argument + config/env injection** — chosen. The reference
   documents this contract (README/MEMORY.md/USER_GUIDE.md); dropping it
   (option (a)) would break migrated manifests that rely on pre-filled
   container IDs, and inventing a new key name (option (b)) would fork the
   compatibility contract the spec mandates.
2. `memory_container_id` required-only, no injection — rejected: breaks the
   documented pre-fill contract and forces every call to carry the ID.
3. New config key outside `OPENSEARCH_MEMORY_` — rejected: diverges from the
   reference name; the removed-prefix family rule is open-ended by design, so
   promoting the real key needs no new name.

## Python contract (source of truth: refs/opensearch-mcp-server-py)

All seven tools: `memory_container_id` (injected from config when absent),
base path `/_plugins/_ml/memory_containers/<id>/memories`, min_version 3.3.0.
Body serialization excludes connection fields and routing fields
(`_memory_request_body`); messages are
`"<prefix>:\n" + json.dumps(result)` per action.

| Tool | HTTP | Path suffix | Message prefix |
|---|---|---|---|
| CreateAgenticMemorySessionTool | POST | `memories/sessions` | `Session created` |
| AddAgenticMemoriesTool | POST | `memories` | `Memories added` |
| GetAgenticMemoryTool | GET | `memories/<type>/<id>` | `Memory <id> (<type>)` |
| UpdateAgenticMemoryTool | PUT | `memories/<type>/<id>` | `Memory updated` |
| DeleteAgenticMemoryByIDTool | DELETE | `memories/<type>/<id>` | `Memory deleted` |
| DeleteAgenticMemoryByQueryTool | POST | `memories/<type>/_delete_by_query` | `Memories deleted by query` |
| SearchAgenticMemoryTool | GET | `memories/<type>/_search` | `Search results (<type>)` |

Type is `type` in the wire body (`alias='type'`), values: sessions, working,
long-term, history; Update restricts to sessions/working/long-term.

### Per-tool schema and validation (params.py)

- **CreateSession**: optional `session_id`, `summary`, `metadata`, `namespace`.
- **AddMemories**: `payload_type` (required: conversational|data),
  `messages` (required for conversational, prohibited for data),
  `structured_data` (required for data, prohibited for conversational),
  `binary_data` optional; `payload_type`'s two values already force at least
  one content field (the params.py "at least one content field" check is dead
  for a valid payload_type, as it is in Python); optional `namespace`,
  `metadata`, `tags`, `infer` (bool, default false — always sent in the body,
  because the reference's `model_dump(exclude_none=True)` emits the default).
- **Get/DeleteByID**: `type` (required, all four values), `id` (required).
- **Update**: `type` (required, three values — no history), `id` (required);
  field sets exclusive per type; working/long-term need ≥1 updatable field
  (working: messages, structured_data, binary_data, tags, metadata;
  long-term: memory, tags, metadata); sessions: no working/long-term fields.
- **DeleteByQuery**: `type` (required), `query` (required, query DSL object).
- **Search**: `type` (required), `query` (required), `sort` optional list.

## Go shape

### Client wrappers (`internal/opensearch_client/agenticmemory_group.go`)

Raw requests via the `doRaw`/searchReq pattern — no SDK typed methods exist
for `/_plugins/_ml/memory_containers`. One wrapper per endpoint group:

- `CreateAgenticMemorySessionRaw(ctx, containerID string, body []byte) ([]byte, error)`
  — POST `.../memories/sessions`
- `AddAgenticMemoriesRaw(ctx, containerID string, body []byte) ([]byte, error)`
  — POST `.../memories`
- `GetAgenticMemoryRaw(ctx, containerID, memoryType, id string) ([]byte, error)`
  — GET `.../memories/<type>/<id>`
- `UpdateAgenticMemoryRaw(ctx, containerID, memoryType, id string, body []byte) ([]byte, error)`
  — PUT `.../memories/<type>/<id>`
- `DeleteAgenticMemoryByIDRaw(ctx, containerID, memoryType, id string) ([]byte, error)`
  — DELETE `.../memories/<type>/<id>`
- `DeleteAgenticMemoryByQueryRaw(ctx, containerID, memoryType string, body []byte) ([]byte, error)`
  — POST `.../memories/<type>/_delete_by_query`
- `SearchAgenticMemoryRaw(ctx, containerID, memoryType string, body []byte) ([]byte, error)`
  — GET `.../memories/<type>/_search` (body carried on a GET like the
  reference's transport.perform_request)

Path escaping via `url.PathEscape` on every path segment (reference uses
`quote(..., safe='')`). Errors mapped exactly like the other groups
(status → `errorTypeForStatus`, deadline → `ErrTimeout`, else `ErrUpstream`).

### Tools (`internal/tools/agenticmemory/`)

- `config.go`: `Config{MemoryContainerID string `toml:"memory_container_id"`}` —
  package-owned block (package-owned-config rule); aggregator maps
  `tools.agentic_memory` → `cfg.AgenticMemory`, hands it to
  `Register(s, c, cfg.AgenticMemory)`.
- `register.go`: wires all seven tools; `Register(s *mcpgo.MCPServer,
  c *client.Client, cfg Config)`.
- One file per tool, handler shape as elsewhere: nil-client guard →
  CheckVersion 3.3.0 → resolve container ID (call arg wins, else cfg, else
  error naming the setting) → validate tool-specific args (tool errors, bare
  messages per repo convention) → wrapper → message + verbatim body.
- Shared: container-ID resolution, body assembly helpers (querybody.go
  raw-envelope pattern — `json.RawMessage` so big integers keep their form).
- Category name: `"agentic_memory"` is reserved in
  `internal/config/validate.go builtinCategories()` (fourth reserved name,
  next to core_tools/monitoring/observability). The literal is the house
  pattern — the three sibling names are literals in the same slice; no
  exported constant is added.

### Config (`internal/config`)

- Env: binding `{key: "OPENSEARCH_MEMORY_CONTAINER_ID", apply: ...}` in
  `envBindings()` (applied key, not removed). `removedPrefixKeys` must skip
  keys that have an explicit binding — today `alreadyWarned` only marks
  remove-bound keys, so an applied key inside the family would still get the
  family warning; skip any bound key (one-line change + test).
- TOML: `[tools.agentic_memory]` block via `tools.Config.AgenticMemory`;
  `full.toml` testdata + toml_test keys list updated.
- `env_test.go`: the ambient `OPENSEARCH_MEMORY_*` tests (unsetEnv /
  removedPrefixKeys assertions) must stay green — `OPENSEARCH_MEMORY_BACKEND`
  etc. still warn; `OPENSEARCH_MEMORY_CONTAINER_ID` now applies and must NOT
  warn (add a test proving the distinction).

### Registration and counts

- `internal/tools/register.go`: `agenticmemory.Register(s, c, cfg.AgenticMemory)`.
- Tool count 36 → 43 in `internal/mcpserver/transport_test.go`,
  `internal/cli/run_test.go`, `tests/e2e/e2e_test.go` (comparison AND Errorf
  message — cluster-slice lesson).

## Tests

- Client table test `agenticmemory_group_test.go` (method/path/verbatim body
  per wrapper, search_group_test.go pattern) + error mapping test.
- Handler unit tests per tool (fake cluster, testhelpers pattern): schema
  defaults, version gate, container-ID injection (arg wins / config fills /
  error when neither), per-tool validation branches, message format.
- Config tests: env binding applies, no family warning for the real key,
  family warning still fires for other `OPENSEARCH_MEMORY_*`; TOML decode of
  the block.
- E2E wire tests in `tests/e2e/agenticmemory_test.go` — the vanilla
  testcontainer has no ML Commons plugin, so the error form is accepted when
  it names the status (PPL/GetQueryInsights pattern; `containsStatus`).
- Count assertions updated in the three files.

## Decisions left to the builder

- Exact `format.ToolError` operation strings and message wording: Python
  parity (`Session created:`, `Memories added:`, `Memory <id> (<type>):`,
  `Memory updated:`, `Memory deleted:`, `Memories deleted by query:`,
  `Search results (<type>):`). Validation errors are bare messages.
- Container-ID error message wording (names the parameter and the config/env
  setting).
- Body field ordering / JSON encoding details (compact, like the reference's
  `json.dumps(result, separators=(',', ':'))` is for the *response*, not the
  request; the request body is whatever the handler assembles).
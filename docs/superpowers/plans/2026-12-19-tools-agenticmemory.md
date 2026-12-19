# Agentic memory tools group — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Port the seven agentic-memory tools (ML Commons memory containers API) with the reference's `memory_container_id` injection contract.

**Architecture:** New domain package `internal/tools/agenticmemory` (one file per tool), raw client wrappers in `internal/opensearch_client/agenticmemory_group.go` via the existing `coreReq`/`coreRaw`/`doRaw` pattern, typed config block `agenticmemory.Config` owned by the package, env binding `OPENSEARCH_MEMORY_CONTAINER_ID` promoted from the removed family to an applied key.

**Tech Stack:** Go 1.27, mcp-go v1.5.0, opensearch-go/v4 SDK (raw requests only — no typed methods exist for `/_plugins/_ml/memory_containers`).

**Spec:** `docs/superpowers/specs/2026-12-19-tools-agenticmemory-design.md`

## Global Constraints

- Tool names are contract: export `ToolNameXxx` constants, tests reference them, never literals (binding ruling 2026-12-15).
- min_version 3.3.0 for all seven tools (Python `AGENTIC_MEMORY_TOOLS_REGISTRY`).
- Error strings: bare `format.ToolError("", err)` / bare validation messages per repo-wide convention — no Python `log_tool_error` operation prefixes.
- Write policy (`allow_write`) DEFERRED — tools register unconditionally (standing ruling).
- No gated integration tests (`IT_OPENSEARCH_URL`); e2e wire tests only (standing ruling 2026-12-19).
- Count assertions live in TWO places per file (the `!=`/`Len` comparison AND the message) — cluster-slice lesson.
- gofmt-clean new files; pre-existing unformatted files untouched.
- Messages (Python parity): `Session created:\n`, `Memories added:\n`, `Memory <id> (<type>):\n`, `Memory updated:\n`, `Memory deleted:\n`, `Memories deleted by query:\n`, `Search results (<type>):\n` + verbatim response body.

## Review Focus

1. `memory_container_id` missing from BOTH the call argument and config → error naming the argument and the config/env settings (pinned in Task 2, `TestResolveContainerIDMissing`).
2. Call argument wins over config when both present (pinned in Task 2, `TestResolveContainerIDArgumentWins`).
3. `AddAgenticMemoriesTool` payload_type rules: messages required/prohibited pairing with structured_data (pinned in Task 3).
4. `UpdateAgenticMemoryTool`: `history` type rejected; per-type field exclusivity; ≥1 updatable field for working/long-term (pinned in Task 4).
5. Path segments with special characters (`/`, spaces) must be escaped in the wire path (pinned in Task 1).
6. `OPENSEARCH_MEMORY_CONTAINER_ID` applies without the family warning; other `OPENSEARCH_MEMORY_*` still warn (pinned in Task 6).

---

### Task 1: Client wrappers for the memory containers API

**Files:**
- Create: `internal/opensearch_client/agenticmemory_group.go`
- Create: `internal/opensearch_client/agenticmemory_group_test.go`

**Interfaces:**
- Consumes: existing `coreReq`, `coreRaw`, `doRaw` in `internal/opensearch_client/client.go` / `core_group.go` (same package — reuse, do not duplicate).
- Produces (Task 3-5 handlers call these):
  - `func (c *Client) CreateAgenticMemorySessionRaw(ctx context.Context, containerID string, body []byte) ([]byte, error)` — POST `/_plugins/_ml/memory_containers/<id>/memories/sessions`
  - `func (c *Client) AddAgenticMemoriesRaw(ctx context.Context, containerID string, body []byte) ([]byte, error)` — POST `.../<id>/memories`
  - `func (c *Client) GetAgenticMemoryRaw(ctx context.Context, containerID, memoryType, id string) ([]byte, error)` — GET `.../<id>/memories/<type>/<id>`
  - `func (c *Client) UpdateAgenticMemoryRaw(ctx context.Context, containerID, memoryType, id string, body []byte) ([]byte, error)` — PUT `.../<id>/memories/<type>/<id>`
  - `func (c *Client) DeleteAgenticMemoryByIDRaw(ctx context.Context, containerID, memoryType, id string) ([]byte, error)` — DELETE `.../<id>/memories/<type>/<id>`
  - `func (c *Client) DeleteAgenticMemoryByQueryRaw(ctx context.Context, containerID, memoryType string, body []byte) ([]byte, error)` — POST `.../<id>/memories/<type>/_delete_by_query`
  - `func (c *Client) SearchAgenticMemoryRaw(ctx context.Context, containerID, memoryType string, body []byte) ([]byte, error)` — GET `.../<id>/memories/<type>/_search` (body carried on the GET, like the reference's `transport.perform_request`)

Path building: `"/_plugins/_ml/memory_containers/" + url.PathEscape(containerID) + "/memories/..."` — every segment escaped (`url.PathEscape`, matching Python's `quote(..., safe='')`).

- [ ] **Step 1: Write the failing test**

`agenticmemory_group_test.go`: table test `TestAgenticMemoryWrappers` (search_group_test.go pattern) — one entry per wrapper asserting method, path, request body (for POST/PUT wrappers) and verbatim response. Include one entry with a container ID containing a space (`"my container"`) asserting the path is `/_plugins/_ml/memory_containers/my%20container/memories` (Review Focus 5). Fake server answers each registered path; bodies map keyed by full path.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/opensearch_client/ -run TestAgenticMemoryWrappers`
Expected: FAIL — undefined methods.

- [ ] **Step 3: Implement the seven wrappers**

Each wrapper: build `coreReq{path: ..., body: body}`, call `c.coreRaw(ctx, method, req)`. No new request type — `coreReq` already carries path/body/headers and sets Content-Type.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/opensearch_client/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/opensearch_client/agenticmemory_group.go internal/opensearch_client/agenticmemory_group_test.go
git commit -m "feat(opensearch_client): agentic memory group wrappers"
```

---

### Task 2: Package skeleton — Config, shared helpers, test helpers

**Files:**
- Create: `internal/tools/agenticmemory/config.go`
- Create: `internal/tools/agenticmemory/helpers.go`
- Create: `internal/tools/agenticmemory/testhelpers_test.go`
- Modify: `internal/tools/config.go` (add `AgenticMemory agenticmemory.Config \`toml:"agentic_memory"\`` field to `tools.Config`)

**Interfaces:**
- Consumes: nothing from Task 1 yet.
- Produces (Tasks 3-5 use these):
  - `type Config struct { MemoryContainerID string \`toml:"memory_container_id"\` }` in package `agenticmemory`.
  - `func resolveContainerID(tcr mcp.CallToolRequest, cfg Config) (string, error)` — argument wins when present and non-empty; else `cfg.MemoryContainerID` when non-empty; else error naming the argument and both settings: `memory_container_id is required: pass it as a tool argument or set tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID`.
  - `func rawField(tcr mcp.CallToolRequest, name string) (json.RawMessage, bool, error)` — extract one argument from the raw envelope (`GetRawArguments`), return its exact bytes; `(nil, false, nil)` when absent/null; decode error when malformed. Numbers keep their literal form (querybody/bodyBytes pattern — mcp-go decodes Arguments with plain json.Unmarshal, big integers become float64).
  - `func tools.Config` gains `AgenticMemory agenticmemory.Config` (import cycle check: `internal/tools` already imports `internal/tools/indices`; same direction).

- [ ] **Step 1: Write the failing tests**

`helpers_test.go` (same package as helpers):
- `TestResolveContainerIDArgumentWins` — argument `"c1"` + config `"cfg"` → `"c1"`.
- `TestResolveContainerIDFromConfig` — no argument + config `"cfg"` → `"cfg"`.
- `TestResolveContainerIDMissing` — neither → error containing `memory_container_id`, `tools.agentic_memory.memory_container_id` and `OPENSEARCH_MEMORY_CONTAINER_ID` (Review Focus 1).
- `TestRawField` — present object, absent, null, malformed JSON → exact bytes / false / error.

Copy `testhelpers_test.go` verbatim from `internal/tools/core/testhelpers_test.go` (package `agenticmemory`). Note: `call` helper signature must gain the cfg parameter the handlers need — adapt `call(t, handler, c, cfg, args)` where handler type is `func(context.Context, *client.Client, Config, mcp.CallToolRequest) (*mcp.CallToolResult, error)`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/agenticmemory/`
Expected: FAIL — undefined.

- [ ] **Step 3: Implement config.go, helpers.go, tools.Config field**

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/agenticmemory/ ./internal/tools/ ./internal/config/`
Expected: PASS (config still compiles with the new field).

- [ ] **Step 5: Commit**

```bash
git add internal/tools/agenticmemory/ internal/tools/config.go
git commit -m "feat(tools/agenticmemory): config block and shared helpers"
```

---

### Task 3: CreateAgenticMemorySessionTool + AddAgenticMemoriesTool

**Files:**
- Create: `internal/tools/agenticmemory/createsession.go`
- Create: `internal/tools/agenticmemory/addmemories.go`
- Create: `internal/tools/agenticmemory/createsession_test.go`
- Create: `internal/tools/agenticmemory/addmemories_test.go`

**Interfaces:**
- Consumes: Task 1 wrappers (`CreateAgenticMemorySessionRaw`, `AddAgenticMemoriesRaw`), Task 2 helpers (`resolveContainerID`, `rawField`, `Config`).
- Produces:
  - `const ToolNameCreateAgenticMemorySession = "CreateAgenticMemorySessionTool"`
  - `const ToolNameAddAgenticMemories = "AddAgenticMemoriesTool"`
  - handlers `toolCreateAgenticMemorySessionHandler`, `toolAddAgenticMemoriesHandler` with signature `func(context.Context, *client.Client, Config, mcp.CallToolRequest) (*mcp.CallToolResult, error)`.

Handler shape (all tools): nil-client guard (`"no cluster client"`) → `CheckVersion(ctx, client.Version{Major: 3, Minor: 3, Patch: 0})` → `resolveContainerID` → validate args → wrapper → message + verbatim body.

**CreateSession** — schema: optional `session_id`, `summary` (string), `metadata` (object), `namespace` (object). Body: only the fields present, assembled from raw envelope (`{"session_id":...,"summary":...,"metadata":...,"namespace":...}`). Message: `"Session created:\n" + body`.

**AddMemories** — schema: `payload_type` (string, required: `conversational`|`data`), `messages` (array), `structured_data` (object), `binary_data` (string), `namespace` (object), `metadata` (object), `tags` (object), `infer` (bool, default false). Validation (bare tool errors, Python params.py parity):
- `payload_type` must be `conversational` or `data` (else error naming valid values).
- conversational: `messages` required; `structured_data` prohibited.
- data: `structured_data` required; `messages` prohibited.
- at least one of messages/structured_data/binary_data present.
Body: only present fields. Message: `"Memories added:\n" + body`.

- [ ] **Step 1: Write the failing tests**

`createsession_test.go`:
- `TestCreateAgenticMemorySessionTool` — full args, assert message prefix + verbatim body + `POST /_plugins/_ml/memory_containers/c1/memories/sessions` + body contains only sent fields.
- `TestCreateAgenticMemorySessionToolVersionGate` — cluster 2.19.0 → error containing `below the required 3.3.0`.
- `TestCreateAgenticMemorySessionToolNilClient` — `"no cluster client"`.
- `TestCreateAgenticMemorySessionToolContainerIDFromConfig` — cfg fills the ID, path carries it.

`addmemories_test.go`:
- `TestAddAgenticMemoriesToolConversational` — messages + payload_type → request path `.../memories`, body carries messages.
- `TestAddAgenticMemoriesToolData` — structured_data.
- `TestAddAgenticMemoriesToolValidation` — table: missing messages for conversational; structured_data with conversational; missing structured_data for data; messages with data; bad payload_type — each asserts isError + message naming the rule. (The "at least one content field" rule is unreachable for a valid payload_type — the enum makes a third payload_type impossible — and is not tested, matching Python's dead check.)
- `TestAddAgenticMemoriesToolSendsInferFalse` — infer omitted → body carries
  `"infer":false` (the reference's `model_dump(exclude_none=True)` emits the
  field's default `False`, so Python always sends infer; the Go port matches).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/agenticmemory/ -run 'AgenticMemor'`
Expected: FAIL — undefined.

- [ ] **Step 3: Implement the two tool files**

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/agenticmemory/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/agenticmemory/
git commit -m "feat(tools/agenticmemory): CreateSession + AddMemories tools"
```

---

### Task 4: GetAgenticMemoryTool + UpdateAgenticMemoryTool

**Files:**
- Create: `internal/tools/agenticmemory/getmemory.go`
- Create: `internal/tools/agenticmemory/updatememory.go`
- Create: `internal/tools/agenticmemory/getmemory_test.go`
- Create: `internal/tools/agenticmemory/updatememory_test.go`

**Interfaces:**
- Consumes: Task 1 wrappers (`GetAgenticMemoryRaw`, `UpdateAgenticMemoryRaw`), Task 2 helpers.
- Produces:
  - `const ToolNameGetAgenticMemory = "GetAgenticMemoryTool"`
  - `const ToolNameUpdateAgenticMemory = "UpdateAgenticMemoryTool"`
  - shared validator for memory types: `validMemoryTypes` (all four: sessions, working, long-term, history) and `validUpdateMemoryTypes` (three: no history) — used by Tasks 4 and 5.

**Get** — schema: `type` (string, required, one of the four), `id` (string, required). Path `.../memories/<type>/<id>` (escaped segments). Message: `fmt.Sprintf("Memory %s (%s):\n", id, memoryType) + body`.

**Update** — schema: `type` (required, three values — `history` rejected with a message naming it), `id` (required); fields: `summary`, `metadata`, `agents`, `additional_info` (session-only), `messages`, `structured_data`, `binary_data`, `tags` (working), `memory` (long-term). Validation (bare tool errors, params.py parity):
- sessions: working-only fields (`messages`, `structured_data`, `binary_data`) and long-term-only (`memory`) prohibited.
- working: session-only (`summary`, `agents`, `additional_info`) and `memory` prohibited; ≥1 of messages/structured_data/binary_data/tags/metadata required.
- long-term: session-only and working-only prohibited; ≥1 of memory/tags/metadata required.
Body: only present fields. Message: `"Memory updated:\n" + body`.

- [ ] **Step 1: Write the failing tests**

`getmemory_test.go`: happy path (message `Memory x1 (working):` + body, GET path escaped); version gate; bad type value error.

`updatememory_test.go`:
- `TestUpdateAgenticMemoryToolSessions` — summary/metadata/agents/additional_info allowed.
- `TestUpdateAgenticMemoryToolWorking` — tags/metadata/messages allowed; ≥1 field required (empty update → error).
- `TestUpdateAgenticMemoryToolLongTerm` — memory/tags/metadata allowed.
- `TestUpdateAgenticMemoryToolHistoryRejected` — type=history → error naming history.
- `TestUpdateAgenticMemoryToolFieldExclusivity` — table: messages with sessions; summary with working; memory with sessions; etc. — each isError + names the field.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/agenticmemory/ -run 'GetAgenticMemory|UpdateAgenticMemory'`
Expected: FAIL — undefined.

- [ ] **Step 3: Implement the two tool files**

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/agenticmemory/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/agenticmemory/
git commit -m "feat(tools/agenticmemory): Get + Update memory tools"
```

---

### Task 5: DeleteByID + DeleteByQuery + Search tools

**Files:**
- Create: `internal/tools/agenticmemory/deletebyid.go`
- Create: `internal/tools/agenticmemory/deletebyquery.go`
- Create: `internal/tools/agenticmemory/searchmemory.go`
- Create: `internal/tools/agenticmemory/deletebyid_test.go`
- Create: `internal/tools/agenticmemory/deletebyquery_test.go`
- Create: `internal/tools/agenticmemory/searchmemory_test.go`

**Interfaces:**
- Consumes: Task 1 wrappers (`DeleteAgenticMemoryByIDRaw`, `DeleteAgenticMemoryByQueryRaw`, `SearchAgenticMemoryRaw`), Task 2 helpers, Task 4 `validMemoryTypes`.
- Produces:
  - `const ToolNameDeleteAgenticMemoryByID = "DeleteAgenticMemoryByIDTool"`
  - `const ToolNameDeleteAgenticMemoryByQuery = "DeleteAgenticMemoryByQueryTool"`
  - `const ToolNameSearchAgenticMemory = "SearchAgenticMemoryTool"`

**DeleteByID** — schema: `type` (all four), `id` (required). DELETE `.../memories/<type>/<id>`. Message: `"Memory deleted:\n" + body`.

**DeleteByQuery** — schema: `type` (all four), `query` (object, required). POST `.../memories/<type>/_delete_by_query`, body `{"query": <query>}`. Message: `"Memories deleted by query:\n" + body`.

**Search** — schema: `type` (all four), `query` (object, required), `sort` (array, optional). GET `.../memories/<type>/_search`, body `{"query": <query>}` + `sort` when present. Message: `fmt.Sprintf("Search results (%s):\n", memoryType) + body`.

- [ ] **Step 1: Write the failing tests**

One test file per tool: happy path (message prefix + verbatim body + method/path/body assertions via `lastRequest`), version gate on one, missing-required-arg error (`query`/`id`/`type`), bad type value error. Search: `sort` present → body carries it; absent → body has no `sort` key.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/tools/agenticmemory/ -run 'Delete|SearchAgentic'`
Expected: FAIL — undefined.

- [ ] **Step 3: Implement the three tool files**

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/tools/agenticmemory/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/agenticmemory/
git commit -m "feat(tools/agenticmemory): Delete by ID/query + Search tools"
```

---

### Task 6: Config wiring — env key, TOML block, reserved category

**Files:**
- Modify: `internal/config/env.go` (binding + `removedPrefixKeys` skip)
- Modify: `internal/config/env_test.go`
- Modify: `internal/config/validate.go` (`builtinCategories()` gains `"agentic_memory"`)
- Modify: `internal/config/validate_test.go` (reserved-name case for agentic_memory)
- Modify: `internal/config/testdata/full.toml` (`[tools.agentic_memory]` block with `memory_container_id`)
- Modify: `internal/config/toml_test.go` (decode assertion for the block)

**Interfaces:**
- Consumes: `tools.Config.AgenticMemory` (Task 2).
- Produces: working config path end to end: TOML `[tools.agentic_memory] memory_container_id = "x"` and env `OPENSEARCH_MEMORY_CONTAINER_ID=x` both land in `cfg.Tools.AgenticMemory.MemoryContainerID`; the env key produces NO removed-family warning while other `OPENSEARCH_MEMORY_*` still do (Review Focus 6).

- [ ] **Step 1: Write the failing tests**

`env_test.go`:
- `TestApplyEnvMemoryContainerIDApplied` — `OPENSEARCH_MEMORY_CONTAINER_ID=abc` → `cfg.Tools.AgenticMemory.MemoryContainerID == "abc"`, zero warnings (the key is bound, so the prefix family must not warn — Review Focus 6).
- Extend `TestApplyEnvRemovedMemoryPrefixWarns`-style coverage: `OPENSEARCH_MEMORY_BACKEND` still warns via the real-environment path (existing test stays green).

`validate_test.go`: `tools.categories.agentic_memory` → reserved-name error.

`toml_test.go`: `full.toml` block decodes into `cfg.Tools.AgenticMemory.MemoryContainerID`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/`
Expected: FAIL.

- [ ] **Step 3: Implement**

- `envBindings()`: add `{key: "OPENSEARCH_MEMORY_CONTAINER_ID", apply: func(c *Config, raw string) error { c.Tools.AgenticMemory.MemoryContainerID = raw; return nil }}` — placed with the applied keys, NOT in the removed block; update the `envRemovedPrefix` comment to say the family rule stays for unbound keys.
- `applyAll`: mark bound keys in `warned` before the prefix scan so `removedPrefixKeys` skips them (the table loop already visits them; add the key name to `warned` when a binding exists — one-line change; keep `OPENSEARCH_MEMORY_BACKEND` etc. warning).
- `validate.go`: `builtinCategories()` returns `[]string{"core_tools", "monitoring", "observability", "agentic_memory"}`.
- `full.toml`: add the block; `toml_test.go`: assert.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/`
Expected: PASS (all pre-existing env/removed-family tests stay green).

- [ ] **Step 5: Commit**

```bash
git add internal/config/
git commit -m "feat(config): OPENSEARCH_MEMORY_CONTAINER_ID applied key + agentic_memory reserved category"
```

---

### Task 7: Register wiring + tool count 36 → 43

**Files:**
- Create: `internal/tools/agenticmemory/register.go`
- Modify: `internal/tools/register.go` (`agenticmemory.Register(s, c, cfg.AgenticMemory)`)
- Modify: `internal/mcpserver/transport_test.go` (count 36 → 43, comparison AND message)
- Modify: `internal/cli/run_test.go` (count 36 → 43, both places)
- Modify: `tests/e2e/e2e_test.go` (count 36 → 43, both places + comment)

**Interfaces:**
- Consumes: Tasks 3-5 handlers, Task 2 Config.
- Produces: `func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config)` wiring all seven tools (indices pattern — cfg carried because the group has settings).

- [ ] **Step 1: Update the count assertions first (they go RED)**

Change 36 → 43 in the three files (both the comparison AND the message in each).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/mcpserver/ ./internal/cli/`
Expected: FAIL — 36 tools, want 43.

- [ ] **Step 3: Implement register.go + aggregator wiring**

`register.go`: package doc comment; `Register` adds all seven tools via `s.AddTool(toolXxx(), func(...) { return toolXxxHandler(ctx, c, cfg, tcr) })`. `internal/tools/register.go`: import + `agenticmemory.Register(s, c, cfg.AgenticMemory)` after `core.Register`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/mcpserver/ ./internal/cli/ ./internal/tools/...`
Expected: PASS, 43 tools.

- [ ] **Step 5: Commit**

```bash
git add internal/tools/ internal/mcpserver/transport_test.go internal/cli/run_test.go tests/e2e/e2e_test.go
git commit -m "feat: register agentic memory group (count 36→43)"
```

---

### Task 8: E2E wire tests + docs

**Files:**
- Create: `tests/e2e/agenticmemory_test.go`
- Modify: `tests/e2e/README.md` (coverage note: agentic memory tools need the ML Commons plugin, absent on the vanilla stand — error-form tests)
- Modify: `README.md` (tool groups table: add agentic memory row, 7 tools, total 43)

**Interfaces:**
- Consumes: Task 7 registration; `containsStatus` helper in `tests/e2e/core_test.go`.
- Produces: live-wire contract tests.

- [ ] **Step 1: Write the e2e tests**

`agenticmemory_test.go` — two representative tools (core-slice pattern):
- `TestCreateAgenticMemorySessionTool` — call with `memory_container_id: "e2e-container"`; the vanilla container has no ML Commons plugin → accept the error form when it names a status (`containsStatus`); non-error form must carry the `Session created:\n` prefix.
- `TestSearchAgenticMemoryTool` — same error-form acceptance with `Search results (working):` prefix check.

- [ ] **Step 2: Run e2e to verify**

Run: `go test ./tests/e2e/ -run AgenticMemory -v` (requires Docker; skips otherwise)
Expected: PASS (error form on this stand).

- [ ] **Step 3: Update both READMEs**

- [ ] **Step 4: Full verification**

Run: `go test ./... && go vet ./... && gofmt -l internal/tools/agenticmemory internal/opensearch_client/agenticmemory_group.go`
Expected: green; gofmt lists nothing new.

- [ ] **Step 5: Commit**

```bash
git add tests/e2e/ README.md
git commit -m "test(e2e): agentic memory wire tests + docs"
```
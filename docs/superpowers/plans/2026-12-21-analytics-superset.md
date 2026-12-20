# Analytics Category Superset Implementation Plan (Slice A)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the Go port Python's multi-category membership and last-wins `_meta.category` stamping: `analytics` = observability ∪ skills, PPLQueryTool stamped `"analytics"`, user categories able to re-stamp tools.

**Architecture:** The category map (`BuiltinCategoryTools`) becomes the single source of truth: `ToolSpec.Category` is deleted, a new `CategoryStamp(name, cfg)` resolver implements Python's last-wins dict-comprehension order (built-in order, then user categories alphabetically), and `Register` stamps via the resolver.

**Tech Stack:** Go 1.27, mcp-go v1.5.0

**Spec:** `docs/superpowers/specs/2026-12-21-analytics-superset-design.md`

## Global Constraints

- Go 1.27, module `github.com/kacuragi87/go-opensearch-mcp`; full suite `go test ./...` must stay green at every commit (e2e skips without Docker; Docker IS available here).
- Specs, plans, and docs stay English (AGENTS.md).
- Dependency rule: domains (`internal/tools/*`) never import `internal/tools`; no cycles (AGENTS.md).
- Python reference (read-only): `refs/opensearch-mcp-server-py`. Stamping parity source: `src/tools/tool_filter.py` — `BUILTIN_CATEGORY_TOOLS` literal order (core_tools, memory, search_relevance, agentic_memory, observability, skills, analytics) and the `tool_to_category` comprehension in `get_tools` (~line 562: `{dn.lower(): cat for cat, dns in category_to_tools.items() for dn in dns}` — last-wins over the merged map, built-ins first, user categories appended).
- Go module cache: `~/go/pkg/mod` — do NOT search the filesystem for libraries.
- NEVER touch `git stash` — `stash@{0}` belongs to the maintainer.
- Pre-existing gofmt drift (~9 files: 4 cluster, 4 indices, config/toml.go) — do not touch.
- Counts pinned by the slice: catalog 43, default visible 16 — UNCHANGED by this slice.
- Implementer subagents do NOT write to comem — the controller records memory.
- User categories cannot shadow built-in names (validate.go rejects them); stamping relies on that invariant.

## Review Focus

1. **Stamping-order determinism**: Go map iteration is random; `CategoryStamp` must resolve through an ordered built-in slice + alphabetically sorted user names, never map range order. Test: user-category alphabetical collision ("alpha"/"zeta" both containing a tool → "zeta"), plus the suite run under `-count=2`. Owned by Task 1.
2. **User category re-stamps built-in tools**: `finops = [GetAllocationTool]` stamps `"finops"`, beating the built-in `core_tools`. Test: Task 1 stamping table.
3. **End-to-end stamp through the real Register**: PPLQueryTool's `_meta.category` == `"analytics"` after wiring. Test: Task 2 `TestRegistryCategoryStamping` update.
4. **Superset identity**: `analytics == observability ∪ skills` as a set identity (not just a count), so a future skills port cannot silently drift. Test: Task 1 coverage rewrite.
5. **Case-insensitive membership consistency**: stamping matches tool names case-insensitively like the filters (`"catnodestool"` in a user category stamps `"CatNodesTool"`). Test: Task 1 stamping table.

---

### Task 1: Analytics superset map + CategoryStamp resolver

**Files:**
- Modify: `internal/tools/filter.go` (doc comment at :9-16, map entries at :39-41, new `builtinCategoryOrder` + `CategoryStamp`)
- Test: `internal/tools/filter_test.go` (coverage rewrite at :249-312; new stamping tests)

**Interfaces:**
- Consumes: nothing (foundation task)
- Produces: `tools.CategoryStamp(name string, cfg Config) string` (exported — external test package); `BuiltinCategoryTools["analytics"]` == `{"PPLQueryTool"}` derived from observability ∪ skills

- [ ] **Step 1: Rewrite the failing coverage test** (`TestCategoryMapsCoverAllTools` in `internal/tools/filter_test.go`)

New assertions (keeping the existing 43-domain-constant cross-check list):
- every one of the 43 domain `ToolName` constants appears in AT LEAST ONE built-in category; distinct total == 43;
- `PPLQueryTool` appears EXACTLY TWICE (observability + analytics); every other tool EXACTLY ONCE;
- set identity: `BuiltinCategoryTools["analytics"]` == `BuiltinCategoryTools["observability"] ∪ BuiltinCategoryTools["skills"]` (compare as lowercased sets, order-insensitive).

- [ ] **Step 2: Write the failing `CategoryStamp` tests** (new `TestCategoryStamp*` in `internal/tools/filter_test.go`)

Table-driven, package `tools_test`. Cases (name → expected stamp, with cfg):
- `("PPLQueryTool", "analytics", Config{})` — last-wins over observability (the parity crux);
- `("ListIndexTool", "core_tools", Config{})`;
- `("GetQuerySetTool", "search_relevance", Config{})`;
- `("CreateAgenticMemorySessionTool", "agentic_memory", Config{})`;
- `("GenericOpenSearchApiTool", "core_tools", Config{})`;
- user re-stamp: cfg with `Categories{"finops": {Tools: []string{"GetAllocationTool"}}}` → `("GetAllocationTool", "finops")`;
- user beats built-ins generally: cfg `Categories{"misc": {Tools: []string{"PPLQueryTool"}}}` → `("PPLQueryTool", "misc")` (user categories resolve AFTER built-ins);
- alphabetical determinism: cfg `Categories{"zeta": {Tools: []string{"CatNodesTool"}}, "alpha": {Tools: []string{"CatNodesTool"}}}` → `("CatNodesTool", "zeta")`;
- case-insensitive membership: cfg `Categories{"misc": {Tools: []string{"catnodestool"}}}` → `("CatNodesTool", "misc")`;
- unknown tool: `("NonexistentTool", "", Config{})` — no panic, no warn requirement (Python `.get(dn, '')`).

Plus a determinism run: resolve stamps for several tools inside a loop of ≥5 iterations over freshly constructed cfgs (map-iteration randomness would flake a wrong implementation).

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./internal/tools -run "TestCategoryMapsCoverAllTools|TestCategoryStamp" -v`
Expected: coverage FAIL (analytics still empty; PPLQueryTool once), stamping FAIL (`undefined: tools.CategoryStamp`).

- [ ] **Step 4: Implement in `internal/tools/filter.go`**

- Replace the literal `"observability": {"PPLQueryTool"}` / `"skills": {}` / `"analytics": {}` entries with named slices so the superset is structural (Python's `_OBSERVABILITY_TOOLS + _SKILLS_TOOLS`):

```go
var builtinObservabilityTools = []string{"PPLQueryTool"}
var builtinSkillsTools = []string{} // none of Python's skills tools ported

var BuiltinCategoryTools = map[string][]string{
    // ... core_tools, search_relevance, agentic_memory unchanged ...
    "observability": builtinObservabilityTools,
    "skills":        builtinSkillsTools,
    "analytics":     append(append([]string{}, builtinObservabilityTools...), builtinSkillsTools...),
}
```

- Add the stamping order + resolver (exact values pinned by the spec):

```go
// builtinCategoryOrder is Python's BUILTIN_CATEGORY_TOOLS iteration order
// minus memory (not ported). Stamping is last-wins over this order, then
// user categories alphabetically — Go maps have no insertion order, and
// Python's merged dict appends user categories after built-ins.
var builtinCategoryOrder = []string{
    "core_tools", "search_relevance", "agentic_memory", "observability", "skills", "analytics",
}

// CategoryStamp resolves the _meta.category for a tool name: the LAST
// category whose membership contains it (Python's last-wins tool_to_category
// comprehension). Built-in categories in builtinCategoryOrder, then user
// categories sorted alphabetically. Membership is case-insensitive on tool
// names, consistent with the filters. "" when no category contains the name.
func CategoryStamp(name string, cfg Config) string {
    // body: iterate builtinCategoryOrder checking BuiltinCategoryTools
    // membership (EqualFold), remembering the last hit; then collect
    // cfg.Categories keys, sort.Strings, iterate checking
    // cfg.Categories[k].Tools membership, last hit wins.
}
```

- Update the `BuiltinCategoryTools` doc comment: DELETE the "'analytics' is empty because … exactly one category" rationale (lines 12-15); state that membership may overlap, analytics is the observability ∪ skills superset, and stamping resolves last-wins via CategoryStamp. Keep the "Exported so the external test package can verify coverage" sentence.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/tools -v -count=2`
Expected: PASS (stamping + coverage + all existing filter tests; nothing consumes CategoryStamp yet, nothing else changes).

Run: `go test ./... `
Expected: green (populating analytics changes no count: the enabled-category sets in tests are unchanged).

- [ ] **Step 6: Commit**

```bash
git add internal/tools/filter.go internal/tools/filter_test.go
git commit -m "feat: analytics superset (observability ∪ skills) + last-wins CategoryStamp"
```

---

### Task 2: Wire stamping through Register, delete ToolSpec.Category, docs

**Files:**
- Modify: `internal/tools/register.go` (stamping at :25-33; `Category:` removed from all 43 entries at :60-111; doc comments :14-21, :38-43)
- Modify: `internal/tools/toolspec.go` (delete `Category` field :14; doc comment :8-11)
- Modify: `internal/tools/doc.go` (wording: registry no longer carries per-tool category)
- Modify: `internal/tools/register_test.go` (:109 expectation flip)
- Modify: `README.md` (:8-9 "four populated categories" + stamping sentence; :23-28 category list "analytics … empty")
- Modify: `docs/superpowers/specs/2026-12-20-tools-filtering-design.md` (§4 amendment pointer)

**Interfaces:**
- Consumes: Task 1's `CategoryStamp(name, cfg)` and populated analytics
- Produces: nothing further (docs only after this)

- [ ] **Step 1: Flip the failing stamping expectation** (`internal/tools/register_test.go:109`)

In `TestRegistryCategoryStamping`'s expectation map: `core.ToolNamePPLQuery: "observability"` → `core.ToolNamePPLQuery: "analytics"`. Update the test's doc comment to note PPLQueryTool is stamped by the analytics superset (last-wins).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/tools -run TestRegistryCategoryStamping -v`
Expected: FAIL — `PPLQueryTool _meta.category = observability; want "analytics"`.

- [ ] **Step 3: Wire Register + delete the field**

- `internal/tools/register.go` Register loop (:23-35): replace `if spec.Category != ""` / `= spec.Category` with:

```go
if category := CategoryStamp(spec.Name, cfg); category != "" {
    // nil-safe Meta/AdditionalFields init, then:
    tool.Meta.AdditionalFields["category"] = category
}
```

- Delete `Category string` from `ToolSpec` (`toolspec.go:14`); update its doc comment ("name/write metadata" — category resolves from the map at stamp time).
- Delete `Category: "..."` from all 43 `buildRegistry` entries (`register.go:60-111`); keep the group comments (they document the catalog layout) but fix the buildRegistry doc comment (:38-43): remove "The category strings match BuiltinCategoryTools exactly" — categories live in the map now; WriteOnly/BypassWrite mirror Python's http_methods classification (unchanged).
- Update the Register doc comment (:14-21): "each survivor gets its category stamped" stays true, now via CategoryStamp's last-wins resolution.
- `internal/tools/doc.go` (:2-4): adjust so it no longer implies the registry declares categories per tool.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/tools/... -v` then `go test ./... `
Expected: ALL green — stamping test passes (PPLQueryTool → analytics), count tests unchanged (43/16), no compile references to `spec.Category` remain (`grep -rn "Category:" internal/tools/register.go` → empty).

- [ ] **Step 5: Docs**

- `README.md`: rewrite the category prose — five populated built-in categories (core_tools 16, search_relevance 19, agentic_memory 7, observability 1, analytics 1) with `skills` empty; state analytics = observability ∪ skills and that a tool in several categories is stamped with the LAST one in resolution order (built-ins in Python order, then user categories alphabetically) — PPLQueryTool is stamped `analytics` while remaining a member of observability for filtering. Keep the default-visible-16 and allow_write prose untouched.
- `docs/superpowers/specs/2026-12-20-tools-filtering-design.md` §4: add one line at the section top: amended 2026-12-21 by `2026-12-21-analytics-superset-design.md` (analytics = observability ∪ skills; last-wins stamping; ToolSpec.Category removed). Do not rewrite the old section — it is a dated record.

- [ ] **Step 6: Commit**

```bash
git add internal/tools/register.go internal/tools/toolspec.go internal/tools/doc.go internal/tools/register_test.go README.md docs/superpowers/specs/2026-12-20-tools-filtering-design.md
git commit -m "feat: last-wins category stamping via CategoryStamp; drop ToolSpec.Category

PPLQueryTool is stamped analytics (superset parity); user categories
re-stamp; README + old-spec amendment note updated."
```

---

## Self-Review

**1. Spec coverage:** Goals 1 (analytics membership) → Task 1 Step 4; Goal 2 (last-wins stamping) → Task 1 resolver + Task 2 wiring; Goal 3 (filters unchanged) → no filter code touched, count tests pin it (Task 1 Step 5); Goal 4 (coverage test pins relationship) → Task 1 Step 1. Non-goals respected (no skills port; alphabetical user order documented). Design sections: map → Task 1; stamping → Tasks 1-2; validate.go no-change → no step touches it; tests → Tasks 1-2; docs → Task 2 Step 5.

**2. Step scan:** Every step is one action with a checkable result; `CategoryStamp`'s body is left to the implementer (the outline + test table determine it); the 43-entry `Category:` deletion is mechanical (grep check in Task 2 Step 4).

**3. Type consistency:** `CategoryStamp(name string, cfg Config) string` — Task 1 produces, Task 2 consumes identically. `BuiltinCategoryTools` stays `map[string][]string`. `ToolSpec` loses exactly one field; no test literals set `Category:` (verified by grep at HEAD).

**4. Review Focus coverage:** 1→Task 1 Step 2 (alphabetical collision + `-count=2`); 2→Task 1 Step 2 (finops + misc cases); 3→Task 2 Steps 1-2; 4→Task 1 Step 1 (set identity); 5→Task 1 Step 2 (case-insensitive case).

**5. Proportion:** ~2 tasks for a one-package behavior change; plan ≈ spec size. Right-sized.

## Execution Handoff

Execution method preserved from the filtering slice (maintainer ruling): **subagent-driven**, strictly sequential, controller never implements, model parameter omitted. Work happens in a fresh worktree/branch (`analytics-superset`) off master.
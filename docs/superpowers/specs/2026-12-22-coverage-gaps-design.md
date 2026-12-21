# Coverage gaps in format and core — design

Date: 2026-12-22. Status: awaiting maintainer approval.

## Intent and why

Close the real coverage gaps found before wiring the mutation-testing CI gate:
`format` sits at 61.5% (`ToolError` 0%, `CatCell` 60%) and `core` at 66.9%
(`bodyBytes` 35%, `headersMap` 29%, `queryParams` 61%). The `cli` package's
17% is a testing-harness artifact (exec'd child process), not a gap, and is
out of scope.

## Goals

1. `format.ToolError` covered: all three branches (nil err, empty operation,
   with operation).
2. `format.CatCell` covered: bool branches (True/False) and the default branch
   (non-scalar → missing).
3. `core` reachable branches covered through the existing `call()` harness, in
   the behaviour style of `genericapi_test.go`:
   - `bodyBytes`: body as a JSON string (sent verbatim), body null (no body).
   - `headersMap`: headers not an object (error), header value not a string
     (error), valid headers sent on the wire.
   - `queryParams`: query_params not an object on the raw path (error).

## Non-goals

- Non-raw branches of `bodyBytes`/`queryParams` (`GetArguments()` path): not
  reachable through `call()` (it always fills RawArguments) and not production
  paths. Left uncovered by choice.
- Unreachable error branches (json.Unmarshal of already-valid JSON).
- `cli` coverage: harness artifact, out of scope.
- The mutation-testing gate itself: a separate slice after this one.

## Approaches considered

1. **Behaviour tests through `call()` (chosen)**: matches the existing
   `genericapi_test.go` style — every test drives the handler with args and
   asserts the wire request or the error message. Chosen because the project
   tests behaviour, not implementation details, and every branch listed above
   is reachable this way.
2. **Direct unit tests on `bodyBytes`/`headersMap`/`queryParams`**: would reach
   the non-raw branches too, but tests implementation details the production
   wire never exercises. Rejected.

## Target design

### `internal/tools/format/format_test.go`

- `TestToolError`: table-driven — `(op, err)` → expected string. Cases:
  nil err → `""`; empty op → `"Error: <msg>"`; op set → `"Error <op>: <msg>"`.
- `TestCatCell`: extend the existing cases slice with `bool true` → `"True"`,
  `bool false` → `"False"`, and a default case (e.g. `[]string{"x"}`) →
  missing.

### `internal/tools/core/genericapi_test.go`

- `TestGenericOpenSearchAPIBodyAsString`: `body: "raw text"` → last request
  body is `raw text` verbatim.
- `TestGenericOpenSearchAPIBodyNull`: `body: nil` → last request body empty.
- `TestGenericOpenSearchAPIHeadersInvalid`: `headers: "not-an-object"` → tool
  error containing `headers must be an object`.
- `TestGenericOpenSearchAPIHeadersNonString`: `headers: {"X": 1}` → tool error
  containing `must be a string`.
- `TestGenericOpenSearchAPIHeadersSent`: valid `headers: {"X-Test": "1"}` →
  request carries the header. Requires extending `recordedRequest` in
  `testhelpers_test.go` with a `Headers http.Header` field (the fake cluster
  records Method/Path/Query/Body today).
- `TestGenericOpenSearchAPIQueryParamsNotObject`: `query_params: "not-an-object"`
  → tool error (the raw path's Unmarshal-into-map failure).

## Decisions (maintainer, in conversation)

- Cover coverage first, mutation gate after.
- Only branches reachable through `call()`; non-raw defensive branches stay
  uncovered.

## Left to the builder

- Exact assertion style for the headers-sent test (extend `recordedRequest`
  vs. a bespoke handler).
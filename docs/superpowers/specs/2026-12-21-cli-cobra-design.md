# CLI: Replace stdlib flag with Cobra — Design (small slice)

Date: 2026-12-21. Status: awaiting maintainer approval.

Supersedes: webserver-design's "no cobra" ruling (2026-11-23) for the flag layer —
maintainer ruling of 2026-12-21: the hand-rolled flag surface moves to cobra.
An amendment pointer goes into `2026-11-23-webserver-design.md` (one line, body
untouched); the config layer itself is NOT touched.

## Intent

`internal/cli/run.go` hand-rolls the flag surface today: `registerFlags`,
`changedFlags`, `printUsage`, plus manual `-h`/`ErrHelp` handling and a manual
`--version` short-circuit — ~70 lines of plumbing for two flags. The maintainer
rules: replace it with cobra. Cobra then owns help (`-h/--help`, stdout, exit 0),
version (`--version` and `-v`, stdout, exit 0, short-circuit before config load),
and unknown-flag rejection. Our surface stays exactly two config-related flags:
`--config` (+ cobra's automatic `-h`). Config PARSING is untouched — see
Non-goals.

## Goals

1. `Run(ctx, args) int` keeps its signature and the exit-code contract: 0 normal
   run / help / version, 1 runtime failure, 2 usage or configuration error.
   Exit codes stay OURS — cobra does not manage process exit.
2. Error text ownership unchanged: the package prints its own single error line
   (`mcp-opensearch: <err>`) — cobra's usage/error printing is silenced
   (`SilenceUsage`, `SilenceErrors`), one owner of error text.
3. `--version` prints exactly `mcp-opensearch <buildinfo.Version> (<go version>)`
   via `SetVersionTemplate` — the child-process pin keeps passing. `-v` remains
   valid (cobra's default shorthand — maintainer ruling: keep cobra semantics,
   do not restrict).
4. `--version` short-circuits BEFORE config load, even when `--config` names a
   missing or malformed file (pin `TestVersionWinsOverConfig`, empty stderr).
   Verified against cobra v1.10.2 sources (`command.go:934-952`): the help flag
   returns `flag.ErrHelp` and the version flag prints its template BEFORE
   `RunE` runs — the short-circuit is structural; no manual `changedFlags` map
   survives.
5. Unknown flag / stray argument → exit 2 (`Args: cobra.NoArgs` + pflag's
   "unknown flag" error). Text changes from stdlib's `flag provided but not
   defined` to pflag's `unknown flag: --<name>` — pins re-pinned on the new
   text (contract, not regression).
6. Help output: cobra's default usage (stdout, exit 0). Pins
   `TestHelpPrintsUsageAndExitsZero` re-pinned: still asserts `-config`/`--config`
   and `-version`/`--version` named and that removed flags (`transport`, `mode`)
   do not leak.

## Non-goals

- **No viper.** Config parsing stays exactly as today: `config.Load(path)` /
  `config.Defaults()` on `pelletier/go-toml/v2` with `DisallowUnknownFields()`
  (unknown keys rejected at decode). Viper parses TOML into `map[string]any` and
  binds by hand — it would lose unknown-key rejection and type safety, and drag
  in afero/cast/jwalterweatherman. Maintainer agreed: "парсинг конфига менять на
  viper не имеет смысла".
- No new flags, no subcommands, no completion commands beyond cobra's default
  help/version. No `--url` etc. — TOML remains the only configuration path
  (spec B+C goal 2 stands).
- No changes to config loading, validation, logging, client, probe, or server.
- The webserver spec's `Run(ctx, args) int` shape and child-process test style
  stay.

## Design

**Approaches considered:**

- **A. Full root command, cobra owns the surface (chosen).** Root `*cobra.Command`
  with `--config` string flag, `Version` + `SetVersionTemplate`, `Args:
  cobra.NoArgs`, `SilenceUsage/SilenceErrors`; `RunE` maps errors to exit codes.
  Trades: cobra+pflag dependency (already in module cache, v1.10.2); ~100 lines
  of run.go rewritten; two pins re-pinned. This is what "фреймворк забирает
  surface на себя" means.
- **B. Cobra only for help/usage, flags still hand-rolled.** Rejected: half the
  plumbing stays hand-rolled, two owners of the surface — not the request.
- **C. Stay on stdlib flag.** Rejected by the maintainer's request.

**Structure (single commit or two):**

- `go.mod`: add `github.com/spf13/cobra` (v1.10.2, in cache) + `github.com/spf13/pflag`
  (transitive). `go mod tidy`.
- `internal/cli/run.go`: build the root command in `Run`; `RunE` body = the
  current post-parse flow (loadConfig → logger → Validate → client.New → probe →
  ConfigLoaded → mcpserver.New). `loadConfig` reads `--config` from the command's
  flags (`cmd.Flags().GetString("config")`). Exit-code mapping in `Run`:
  - `flag.ErrHelp` / help request → 0 (cobra prints usage itself, stdout)
  - version flag → 0 (cobra prints the templated version, stdout)
  - unknown flag / stray arg / config error → 2
  - client/serve failure → 1 (unchanged)
- `internal/cli/run_test.go`: re-pin `TestRemovedFlagsRejected` (new unknown-flag
  text), `TestHelpPrintsUsageAndExitsZero` (cobra usage format), `TestFlagSurface`
  (unchanged semantics). Add `-v` parse pin. Everything else untouched — the
  child-process harness already proves behavior through the real binary.
- Docs: README flags prose — `-h`/`--help` and `-v`/`--version` phrasing updated
  to cobra semantics; `--version wins over config` sentence stays true.
- Amendment pointer in `docs/superpowers/specs/2026-11-23-webserver-design.md`
  (one line at the CLI section: flag layer moved to cobra per 2026-12-21
  ruling; `Run(ctx, args) int` and child-process tests unchanged).

**What's left to the builder:** exact cobra wiring details (version template
string, where `Args`/`Silence*` go, error-mapping shape), whether the commit is
one or two (deps+impl vs tests+docs), and any pin-text verification against
cobra v1.10.2 behavior at implementation time.

## Size

Small change: one package's flag layer, ~150 lines changed, 3 test pins touched,
one spec pointer. One commit is plausible; two (deps+impl, tests+docs) equally
fine — builder's call.
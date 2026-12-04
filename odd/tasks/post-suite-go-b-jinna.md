# Encargo 14 B — three real defects from the jinna-mcp-recipe (OpenProject) run

Change B of encargo 14. All three were found in real use, not in review.

## Specs

- S1. A recipe environment variable declared optional SHALL NOT produce a doctor WARN when it has no value, and SHALL NOT be demanded by `configure-recipes`. The rule SHALL be general for any optional recipe variable, not specific to `OPENPROJECT_AUTH`.
- S2. The schema SHALL express optionality explicitly, so the fix is data plus one authoritative predicate rather than a hardcoded name. `OPENPROJECT_AUTH` is optional with default `basic` today only in prose (`SKILL.md`, `init.md`, `design.md`, `odd/specs/jinna-mcp-recipe`).
- S3. `doctor`'s MCP check SHALL count MCP servers contributed by enabled recipes, so a project whose only MCP comes from a recipe does not report `WARN mcp no [mcp.*] entries declared`, and the per-agent MCP config check runs in that case too.
- S4. `ai-specs.env` holds secrets: every write path SHALL leave it at `0600`, including re-writing a file that already exists with looser permissions.
- S5. `doctor` SHALL warn when an existing `ai-specs.env` is looser than `0600`, naming the exact fix (`chmod 600`), and SHALL NOT change the file itself.
- S6. Every behaviour above SHALL have a RED test first, at the process boundary where the defect is observable, and the rule SHALL be pinned by at least one test per rule so it cannot regress.
- S7. `catalog/` changes are expected (`jinna-mcp-recipe/recipe.toml`), so `bin/SHA256SUMS` SHALL be regenerated in the same PR with go1.24.13.
- S8. `go test ./cmd/... ./internal/...`, `gofmt -l`, `go vet`, `go -C catalog/recipes/worktree-flow/gate test ./...` and `./tests/run.sh` SHALL be green with real exit codes.
- S9. No dependency SHALL be added; `tests/evals/` SHALL NOT change.

## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S1, S2, S7 | schema optionality + one shared predicate + both call sites + jinna recipe + docs + sums | pending |
| T2 | S3 | doctor counts recipe-contributed MCP, and the per-agent check follows | pending |
| T3 | S4, S5 | write paths tighten to 0600; doctor warns on loose modes and never mutates | pending |
| T4 | S6, S8, S9 | parent: RED evidence reviewed, archive, full suite, gate, PR, merge | pending |

## What the measurement found (the fix is not where the report guessed)

- **There is no optional flag at all.** `schema.McpPreset` is `{ID, Config map[string]any}` (`internal/schema/recipe.go:117`), and `docs/recipe-schema.md:78-90` documents only `env`/`env_allowed`. `OPENPROJECT_AUTH`'s default lives in a Go map (`envExampleDefaults`, `internal/sync/envscaffold.go`), used for the example file and the prompt preselect.
- **The rule is duplicated.** `internal/doctor/checks_env.go:156,261` and `internal/sync/envscaffold.go:216,343,374` each decide "every referenced `$VAR` is required" and label it `required by <preset> (<recipe>)`. Fixing one copy leaves the other warning. One authoritative predicate is required (AGENTS.md: one grader per behaviour).
- **The WARN** is `internal/doctor/checks_env.go:323-340` (`harness-env`), and the OK branch at `:344` counts optional vars too.
- **The MCP check** is `internal/doctor/checks_agents.go:18-35`; `mcpServerCount` reads only the manifest's `[mcp]` table, and the per-agent file check at `:~108-116` is skipped when the count is zero. Doctor already has a catalog reader (`internal/doctor/depcheck.go:55`).
- **Correction to the premise on permissions:** creation already uses `0600` (`internal/sync/envscaffold.go:781` → `writeTextFileMode`), and `TestWriteHarnessEnvIsOwnerOnly` pins it. `os.WriteFile` never chmods an existing file, so the gap is (a) writes leave a pre-existing looser mode alone and (b) doctor has no mode check at all.

## Verification

| Spec | Check |
|------|-------|
| S1 | a doctor run over a project whose recipe declares an optional var with no value prints no `missing/empty` WARN; `configure-recipes` does not ask for it |
| S2 | the same holds for a second, unrelated optional var in a fixture, proving it is general |
| S3 | a recipe-only project reports no `mcp` WARN and does run the per-agent MCP check |
| S4 | after each write path, `stat` shows `0600`, including a file seeded `0644` |
| S5 | doctor warns with `chmod 600` and the file's mode is unchanged afterwards |
| S6 | RED evidence for each rule, recorded per task |
| S7 | `scripts/verify-cli-sums.sh <generated> bin/SHA256SUMS` reports every entry matching |
| S8 | `./tests/run.sh` green; `go test`, `gofmt -l`, `go vet`, gate module |

## Log

L1 (verbatim): «Nuevo encargo, autorizado por Robert: lee .git/encargos/14-post-suite-go.md y ejecútalo
completo (dos changes en secuencia, A y luego B, con merge autorizado si cumplen los criterios). Marcador
final: LISTO post-suite-go.»

L2 (evidence): the measurement contradicted two premises — there is no optional flag in the schema, and
`ai-specs.env` is already created `0600`. The plan fixes the real gaps (generality, existing-file mode,
the missing doctor check) instead of the reported symptom.

# v1.0.0 · Block 2 — Declarative `[[provides.user_files]]` (Retire `overrides/`)

- **Branch:** `feat/v1-b2-recipe-user-files` (base: `origin/epic/v1.0.0`)
- **Trello:** https://trello.com/c/XoDQaKMc (`XoDQaKMc`)
- **Epic:** https://trello.com/c/hRdTEAxI (`hRdTEAxI`)
- **Mode:** `odd`

## Specs

- **S1 — Declarative `[[provides.user_files]]` schema:** Add `UserFileRef` (`source`, `target`, optional `when_config`, optional `description`) and `UserFilesFor` in `internal/schema/recipe.go`. Enforce content-only extensions (`.md`, `.txt`, `.yml`, `.yaml`, `.json`, `.toml`, case-insensitive), relative paths with no `..` or backslash or symlink escape, strict containment inside `ai-specs/recipes/<recipe-id>/`, and forbidden segments (`overrides`, `hooks`, `bin`, `.git`) in both schema validation and sync materialization.
- **S2 — Materialization, cleanup & automatic migration:** Materialize active `[[provides.user_files]]` with mode `0644` and `kind = "user-file"` lock provenance. Preserve user-modified and divergent untracked files silently, refresh unmodified stale files, and backfill byte-identical untracked files. On provider switch (`when_config` no longer matches) or recipe disable, remove unmodified targets cleanly (dropping lock records and pruning empty parents) while preserving user-modified files with a non-fatal notice. Automatically migrate legacy `ai-specs/recipes/<id>/overrides/templates/*` to `ai-specs/recipes/<id>/templates/*` without overwriting conflicts, and skip retired recipe dir IDs owned by `config.MigrateRetiredRecipeOverrides` (which now moves `trello-mcp-workflow/overrides/templates/*` directly to `tracker-flow/templates/*` with `kind = "user-file"`).
- **S3 — CLI inspection & reset:** Add `ai-specs recipe files [<recipe-id>] [--root <dir>]` and `ai-specs recipe files --reset <recipe-id> [--file <rel>] [--root <dir>]`, backing up modified or untracked divergent files to the immutable project cache before restoring catalog defaults and printing the backup path.
- **S4 — Doctor, `.gitignore`, B1 polish & `tracker-flow` catalog:** Add `doctor` check reporting cleanly on `user_files` (0 ERROR / 0 WARN for `current` or `modified`) and warning on leftover `ai-specs/recipes/<id>/overrides/`. Migrate `catalog/recipes/tracker-flow` (6 `card-*.md` entries, `SKILL.md`, `README.md`). Fix `internal/sync/vaultfsmcp.go:121` to back up `vault-fs-mcp.sh` when `Sha256OfFile` returns an error. Refresh root `.gitignore` managed block from embedded `templates/gitignore-root.tmpl` (matching `init`) and update `.gitignore` to include `.agents/plugins/ai-specs/`.

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`):
  - `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`): PASS
  - `scripts/build-cli.sh` + `scripts/verify-cli-sums.sh`: PASS (4/4 targets match `bin/SHA256SUMS`)
  - Unit tests (`internal/schema`, `internal/config`, `internal/sync`, `internal/doctor`, `internal/cli`, and all remaining root packages including `internal/blackbox` and all 70 parity golden pairs): PASS
  - `./tests/evals/run.sh`: Ran 58 tests in 5.530s — OK (skipped=30)
  - Note: `TestCleanupProvesHostSquashMergeFromLocalState` in `catalog/recipes/worktree-flow/gate/runner` (untouched by B2) failed under Debian bookworm `git 2.39.5` in Docker and passed on host macOS `git 2.54.0`.
- Isolated `mktemp -d` E2E test with freshly compiled `dist/ai-specs-linux-arm64`:
  - Migrated custom `overrides/templates/card-feature.md` verbatim to `templates/card-feature.md`, removed `overrides/`, refreshed stale `.gitignore` managed block to include `.agents/plugins/ai-specs/`.
  - `ai-specs recipe files tracker-flow` reported `card-feature.md` as `modified` and other 5 as `current`.
  - `ai-specs recipe files --reset tracker-flow --file card-feature.md` backed up custom bytes to project cache and restored catalog default.
  - `ai-specs doctor` reported `OK user-files 6 active user file(s) (6 current, 0 modified)` with 0 ERROR / 0 WARN for `user-files`/`legacy-override`/`stale-override`.

## Checo R1 Fixes

- Updated `ai-specs/.gitignore` (`renderAiSpecsGitignoreBody` in `internal/sync/gitignore.go` and `internal/cli/init.go`) to ignore only `recipes/*/hooks/`, `recipes/*/bin/`, and `recipes/*/README.md` so all user files under `ai-specs/recipes/<id>/` stay tracked by Git; updated 47 golden/fixture files and added `TestUserFilesNotIgnoredAfterSync` using `git check-ignore`.
- Applied `strings.TrimSpace` and case-insensitive `ForbiddenUserFileSegments` checks in `internal/schema/recipe.go`.
- Updated `BackupUserFile` (`internal/sync/userfiles.go` + `backupFileWithExt` in `internal/sync/orphans.go`) to preserve the original file extension instead of `.sh`.
- Persisted `lock.WriteLock` before removing byte-identical legacy files in `MigrateLegacyRecipeOverridesTemplates`.
- Made `ListUserFiles` tolerate missing catalog recipes (when `recipeID == ""`) and missing runtime-required config keys via `bestEffortRecipeConfig`.
- Regenerated and verified `bin/SHA256SUMS` (4/4 targets) in Docker `golang:1.24.13-bookworm`.

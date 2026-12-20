# worktree-flow: zero-dirty `post-checkout` bootstrap & canonical env inheritance

- **Branch:** `feat/worktree-bootstrap-env-inheritance` (base: `origin/development`, `f9a5e547`)
- **Trello:** https://trello.com/c/XwTr8ySt (`XwTr8ySt`)
- **Mode:** `odd`

## Specs

- **S1 — Linked-worktree & `primaryRoot` detection:** `sync.DetectWorktree` resolves `--git-dir` and `--git-common-dir` via `git rev-parse --path-format=absolute` (with fallback for older Git) and `filepath.EvalSymlinks` for macOS `/var` → `/private/var` safety. Distinguishes linked (`gitDir != gitCommonDir && filepath.Base(gitCommonDir) == ".git"`), nested (strictly inside `primaryRoot`), and external linked worktrees.
- **S2 — Recipe config & runtime snapshot:** Added `[config.sync_on_create]` (`bool`, default `true`) and `[config.inherit_env]` (`string`, default `"ai-specs.env"`, strictly allowlisted to `ai-specs.env`, `.env`, `"none"`, or `""`) to `catalog/recipes/worktree-flow/recipe.toml`, validated via RE2 and `ParseInheritEnv`. Persisted both into `projectcache.RuntimeSnapshot` (optional on read for backwards compatibility; value fields so struct equality works cleanly).
- **S3 — Zero-dirty offline bootstrap + `post-checkout` hook:** Implemented `ai-specs sync --worktree-bootstrap [--root <dir>]`: clean no-op (`exit 0`) when not linked, manifest absent, or `sync_on_create = false`; offline/cache-only (no `git clone`/`git fetch`, copies already-cached dep skills from `primaryRoot` when present, flattens `.bundled/` cache without lock writes); never writes tracked files (`AGENTS.md`, `ai-specs/.ai-specs.lock`, `.gitignore`, `ai-specs.env.example`, `ai-specs/ai-specs.toml`, `[[provides.user_files]]`); gates agent outputs and env symlinks behind `git check-ignore -q`. Updated `worktreePostCheckoutHook()` and `catalog/recipes/worktree-flow/templates/post-checkout.sh` to invoke bootstrap fail-open when `$1 = 0000...0000` and `sync --help` advertises `--worktree-bootstrap`, keeping `worktree-cleanup --if-integration` intact for branch switches.
- **S4 — Non-copying env inheritance & doctor provenance:** Never copies `ai-specs.env` or `.env`. Nested linked worktrees do not get `.envrc` unless a local `.env`, local regular `ai-specs.env`, or existing `.envrc` already exists. External linked worktrees symlink allowlisted `inherit_env` files only when absent locally, present in `primaryRoot`, and gitignored, never overwriting local files; `.envrc` is written only when gitignored. `LoadHarnessEnv` overlays local `<worktree>/ai-specs.env` over `<primaryRoot>/ai-specs.env` (`process env > local > primary > global credentials`). `doctor` reports inherited/symlinked provenance cleanly with real primary path for loose-perm fixes.
- **S5 — Docs & goldens:** Updated `worktree-new.md`, `SKILL.md` (11,684 bytes < 24,000), `README.md`, `internal/schema/testdata/schema_golden.json`, the 4 affected parity goldens under `tests/parity/goldens/`, and `bin/SHA256SUMS` (built with canonical `go1.24.13`, 4/4 match).

## Dogfooding Audit

- Ran `ai-specs sync` (v1.0.0) in this external worktree at start: generated `.agents/plugins/ai-specs/` and agent files, created `.envrc`, left `ai-specs.env` absent, and dirtied `ai-specs/.ai-specs.lock`, `ai-specs/.gitignore`, and `tracker-flow`/`vcs-flow` migration files (reverted before committing our change).
- Ran `ai-specs changes target --root .` → `target: origin/development (inferred from origin/development)`.
- Ran `ai-specs changes tracker --root . --link XwTr8ySt --url https://trello.com/c/XwTr8ySt` → `recorded: link`.
- Trello MCP tools were **not** exposed in this worker runtime (only `playwright_5bc5db97`, `publicador-marketplace`, `rea_0067b864`), so moving `XwTr8ySt` (`Ready` → `In Progress` → `Review`) via `tracker-flow` could not be performed here (no auth workaround attempted).

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`, `dist/` absent for tests):
  - `go vet ./...` (root + `catalog/recipes/worktree-flow/gate`): PASS
  - `go test -count=1 ./cmd/... ./internal/...`: all packages pass (initial run caught missing `.bundled/` cache in bootstrap, test `PATH`/`.gitignore` fixture issues, and 4 parity goldens for `worktree-new.md`/lock; fixed and re-verified green including all 70 parity pairs and 6 `TestWorktreeBootstrap*` E2E tests)
  - `./tests/evals/run.sh`: `Ran 60 tests in 0.894s — OK (skipped=31)`
  - `scripts/build-cli.sh dist && scripts/verify-cli-sums.sh`: `ok — 4 digest entries match the committed trust root` (`dist/` removed before commit)
- Isolated `mktemp -d` macOS `darwin/arm64` E2E (under `/var/...` → `/private/var/...`):
  - Nested `.worktrees/nested-demo`: `git status --porcelain` empty, `.envrc` absent, `.agents/plugins/ai-specs/`, `.claude/skills`, `.claude/commands`, `.mcp.json`, `CLAUDE.md` materialized; `doctor` 24 OK, 1 INFO, 1 WARN (`brief-provenance` untracked fixture), 0 ERROR; `agy plugin validate --strict --json` 0 errors, 0 warnings.
  - External `external-demo`: `git status --porcelain` empty, `.envrc` present (gitignored), `ai-specs.env -> primary/ai-specs.env`, `.env -> primary/.env`; `doctor` 24 OK, 1 INFO, 1 WARN (`brief-provenance` untracked fixture), 0 ERROR; `agy plugin validate --strict --json` 0 errors, 0 warnings.

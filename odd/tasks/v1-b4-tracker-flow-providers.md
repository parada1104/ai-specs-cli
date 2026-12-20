# v1.0.0 · Block 4 — `tracker-flow` Provider-Native Templates, Jinna Fold & Jira

- **Branch:** `feat/v1-b4-tracker-flow-providers` (base: `origin/epic/v1.0.0`)
- **Trello:** https://trello.com/c/LkO27Tjn (`LkO27Tjn`)
- **Epic:** https://trello.com/c/hRdTEAxI (`hRdTEAxI`)
- **Mode:** `odd`

## Specs

- **S1 — Provider-native templates via `[[provides.user_files]]`:** Add `catalog/recipes/tracker-flow/templates/{trello-card,linear-issue,jinna-work-package,jira-issue}.md`, declared with `when_config` gating (`trello` → `card-template.md`, `linear` → `issue-template.md`, `jinna` → `work-package-template.md`, `jira` → `issue-template.md` sharing target with `linear` via disjoint `when_config`). Preserve legacy `templates/card-*.md` and `overrides/templates/` migration compatibility. Add optional `[config.item_template]` validated in `internal/doctor/checks_vcs_template.go` (`checkTrackerItemTemplate` reusing `validateRecipeTemplatePath`).
- **S2 — Fold `jinna-mcp-recipe` into `tracker-flow` with automatic migration:** Move the `jinna` HTTP OAuth MCP preset (`${OPENPROJECT_BASE_URL}/mcp`, `timeout = 30000`, `oauth` block) and OpenProject runtime boundaries into `tracker-flow` under `when_config = { provider = "jinna" }`. Retire `catalog/recipes/jinna-mcp-recipe/`. Add `config.MigrateJinnaMCPRecipe` wired into `ai-specs sync` to fold `[recipes.jinna-mcp-recipe]` into `[recipes.tracker-flow]` (preserving existing keys and implicit `board_id`/`team_key`/`project_key` bindings, dropping retired `mode`, rewriting bindings), register `"jinna-mcp-recipe"` in `retiredRecipeDirIDs` for stale artifact cleanup, and emit a `WARN` in `ai-specs doctor` on unmigrated `[recipes.jinna-mcp-recipe]`.
- **S3 — Add `provider = "jira"` (Atlassian Remote MCP v2) & Bitbucket+Jira coexistence:** Add `jira` to `tracker-flow` (`enum`, `validation.regex`, `project_key`, `jira_{default,review,done}_status`, `[config.reconcile_providers.jira]`, `[[provides.mcp]]` `id = "jira"` pointing to `https://mcp.atlassian.com/v2/mcp`, `timeout = 30000`, zero static secrets). Keep `vcs-flow`'s `id = "bitbucket"` untouched so both recipes coexist with distinct server IDs and zero collision errors across all 7 runtimes (plus identical-value dedup guard `mcpValuesEqual` in `internal/sync/buildrecipemcp.go`). Wire `"jira"` into `tracker_item_noun.go`, `bindings.go`, `agentsrender.go`, and `adapters/jira.md`.
- **S4 — Docs, skill, adapters, commands & B3 cleanup:** Update `SKILL.md` (20,390 bytes, well under 24,000-byte Antigravity limit), all 4 adapters (`trello.md`, `linear.md`, `jinna.md`, `jira.md`), `commands/tracker-workflow.md`, `init.md`, `README.md`, `docs/README.md`, `docs/recipes-catalog.md`, and `[provides.brief]`. Simplify `internal/sync/userfiles.go` `!active && recSource != uf.Source`.

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`):
  - `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`): PASS
  - `go test -count=1 ./internal/schema ./internal/config ./internal/sync ./internal/doctor ./internal/cli`: PASS (schema golden regenerated: 17 clean recipes, 92 fixtures; `internal/cli/testdata/recipe_list_golden.json` updated)
  - `internal/blackbox`: PASS (`TestTrackerFlow*`, `TestJinna*`, `TestParityCorpusAgainstFrozenGoldens` 70/70, `TestEntrypointParityLifecycle`, `TestRecipesCatalog*`, `TestCapabilityBaseline*`, `TestVcsFlow*`)
  - `scripts/build-cli.sh` + `scripts/verify-cli-sums.sh`: PASS (4/4 targets match updated `bin/SHA256SUMS`; `dist/` not committed)
- `./tests/evals/run.sh`: Ran 58 tests in 9.805s — OK (skipped=28)
- Isolated `mktemp -d` E2E with compiled `darwin/arm64` binary: PASS (trello template + `git check-ignore`, `trello`→`linear` prune, `linear`→`jira`→`jinna` preserving edited `issue-template.md`, `recipe files` + `--reset` `.md` backup, `jinna-mcp-recipe` doctor WARN + sync migration + stale dir removal, `bitbucket`+`jira` coexistence across all 7 runtimes including `antigravity`).
- `catalog/recipes/tracker-flow/skills/tracker-flow/SKILL.md`: 20,390 bytes (< 24,000 byte limit).

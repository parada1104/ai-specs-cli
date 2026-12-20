# v1-b6-goldens-docs-v1

- **Card:** https://trello.com/c/jqHDMrha
- **Epic:** https://trello.com/c/hRdTEAxI
- **Branch:** `feat/v1-b6-goldens-docs-v1` (base: `origin/epic/v1.0.0` at `f0f73e54`)
- **PR target:** `epic/v1.0.0`

## Delivered

1. **B5 polish follow-ups**
   - `catalog/recipes/vault-canonical-store/README.md`: replaced residual `"the wrapper"` references with `` `ai-specs mcp vault-fs` ``.
   - `internal/cli/changestracker.go`: reused already-loaded `delivRec` from line 610 instead of calling `ledger.ReadDelivery` twice.
   - `internal/sync/syncagent.go` & `internal/sync/commandsprune.go`: switched divergent command backups to `BackupUserFile` (preserving `.md` extension via `backupFileWithExt`) and updated `internal/sync/commands_symlink_test.go` + `assertBackupWithExt`.
2. **Additional release-gate bugs caught during verification**
   - `internal/blackbox/parity_runner_test.go`: widened `parityBareVersion` from `^0\.\d+\.\d+$` to `^\d+\.\d+\.\d+$` so `surface-verbs` passes on `1.0.0`.
   - `internal/cli/recipe.go`: updated `configureGrounding` to filter `recipe.MCP` with `recipe.McpPresetsFor(cfgValues)` so `OPENPROJECT_*` env vars from folded `jinna` do not leak when `provider = "trello"`.
3. **`tests/evals/` goldens for `v1.0.0` + targeted live smoke**
   - Retired standalone `jinna-mcp-recipe` eval harness files (`eval_jinna_mcp_recipe_live.py`, `run-live-jinna.sh`, `scenarios/jinna-mcp-recipe/`).
   - Updated `eval_tracker_flow_live.py` (removed standalone `jinna-mcp-recipe`, added `jira`), `eval_vcs_pr_flow_live.py`, `eval_plan_build_flow_live.py`, `eval_assisted_configure_live.py`, `eval_harness_smoke.py`, `run-live-tracker.sh`, and `tests/evals/README.md` (58 scenarios across 8 recipes + `assisted-configure`).
   - Updated `tracker-flow/jinna/ac_jinna_work_package_no_replay` and added 5 new `v1.0.0` scenarios: `vcs-flow/github/ac_pr_template_precedence`, `tracker-flow/jira/ac_jira_atlassian_mcp_and_template`, `tracker-flow/trello/ac_card_template_precedence`, `plan-build-flow/ac_split_skill_references`, and `assisted-configure/ac_v1_user_files_commands_antigravity`.
   - Offline `./tests/evals/run.sh` in Docker: `60 tests, OK (skipped=31)`.
   - Targeted live smoke (`pi` + `openai/gpt-6.1-terra`, `EVALS_TRIALS=1`): 6/6 passed (`$0.19064` total).
4. **Docs consolidation & `0.x → 1.0.0` migration guide**
   - Added `docs/migration-0x-to-1.0.md` linked prominently from `README.md` and `docs/README.md`.
   - Updated `README.md`, `docs/README.md`, `docs/runtime-hooks.md`, `docs/recipe-schema.md`, `docs/recipes-catalog.md`, and `bundled-skills/harness-recipes/SKILL.md` for all agents (incl. `antigravity`), 8 canonical recipes, `[[provides.user_files]]`, `ai-specs recipe files [--reset]`, and `pr_template`.
5. **`v1.0.0` release prep**
   - Bumped `VERSION` from `0.50.0` to `1.0.0`.
   - Added `## [1.0.0] - 2026-12-20` section to `CHANGELOG.md`.
   - Updated CLI version goldens in `internal/cli/testdata/` (`recipe_configure_golden.json`, `skills_add_golden.json`, `smoke_legacy.golden.json`).
   - Regenerated and verified `bin/SHA256SUMS` in Docker `golang:1.24.13-bookworm` (`4/4` targets matching via `scripts/verify-cli-sums.sh`); removed `dist/`.
   - Validated freshly synced Antigravity bundle with `agy plugin validate --strict --json`: exit `0`, 0 errors, 0 warnings (`hooks: 5`, `mcpServers: 1`, `skills: 12`).

## Verification

- `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`) in Docker `golang:1.24.13-bookworm`: `VET_OK`
- `go test -count=1 ./internal/schema ./internal/config ./internal/sync ./internal/doctor ./internal/cli ./internal/blackbox` in Docker: all green (after fixing `parityBareVersion` and `configureGrounding`)
- `scripts/build-cli.sh dist && scripts/verify-cli-sums.sh` in Docker: `4/4` matching, `dist/` removed
- `./tests/evals/run.sh` in Docker: `Ran 60 tests — OK (skipped=31)`
- Targeted live smoke (`pi` + `openai/gpt-6.1-terra`, `EVALS_TRIALS=1`): 6/6 PASS (`$0.19064`)
- `agy plugin validate --strict --json`: exit `0`, 0 errors, 0 warnings (1 informational logo `note`)

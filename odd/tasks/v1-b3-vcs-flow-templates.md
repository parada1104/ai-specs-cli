# v1.0.0 · Block 3 — `vcs-flow` Provider-Native PR/MR Templates

- **Branch:** `feat/v1-b3-vcs-flow-templates` (base: `origin/epic/v1.0.0`)
- **Trello:** https://trello.com/c/FWPuu4ac (`FWPuu4ac`)
- **Epic:** https://trello.com/c/hRdTEAxI (`hRdTEAxI`)
- **Mode:** `odd`

## Specs

- **S1 — Provider-native PR/MR templates via `[[provides.user_files]]`:** Add `catalog/recipes/vcs-flow/templates/{github-pr,gitlab-mr,bitbucket-pr}.md` tailored to each host's terminology and workflow (`Pull Request` / `Closes #`, `Merge Request` / `Refs #`, Bitbucket `closeSourceBranch: false` + `ai-specs worktree-cleanup`), declared under `[[provides.user_files]]` with `when_config` gating. Allow duplicate `target` paths across `[[provides.user_files]]` entries in `internal/schema/recipe.go` when their `when_config` predicates are strictly disjoint (so GitHub and Bitbucket share `ai-specs/recipes/vcs-flow/pr-template.md`), and report `missing` for inactive entries in `ListUserFiles` whose lock provenance points to a different `source`.
- **S2 — Optional `pr_template` config key & doctor validation:** Add `[config.pr_template]` to `catalog/recipes/vcs-flow/recipe.toml` documenting the 3-step resolution precedence (explicit `pr_template` → materialized `ai-specs/recipes/vcs-flow/{pr,mr}-template.md` → bundled default). Add `internal/doctor/checks_vcs_template.go` (`checkVCSPrTemplate`, emitting nothing when unset/empty/disabled, `OK` for an existing regular file strictly inside the project root, and `WARN` for missing, non-regular, or escaping relative/absolute/symlink paths).
- **S3 — Skill, adapters, `/pr-create`, brief rule & README:** Update `vcs-merge-workflow/SKILL.md` with **PR/MR Template Resolution** and evidence-honesty rules, update all three adapters (`github.md`, `gitlab.md`, `bitbucket.md`), update `/pr-create`, add the brief workflow rule to `recipe.toml`, and document `pr_template` and `ai-specs recipe files vcs-flow` / `--reset` in `README.md`.

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`):
  - `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`): PASS
  - `scripts/build-cli.sh` + `scripts/verify-cli-sums.sh`: PASS (4/4 targets match regenerated `bin/SHA256SUMS`)
  - `./tests/run.sh`:
    - `vault-fs-mcp`: PASS
    - `go-root-module`: PASS after updating `internal/schema/testdata/schema_golden.json`, `internal/blackbox/init_tui_vcsflow_test.go`, `internal/blackbox/recipe_add_tty_test.go`, and `internal/cli/refresh_bundled_test.go` (`" 0 files"` instead of `"0 files"`, which matched `catalog 60 files`). Focused re-runs passed: `TestRunRefreshBundledStubReportsProvenance`, `TestConfigureRecipesVcsFlowGitlabPickNeverAsksAboutGh`, and all `TestVcsFlow*` tests (including new unit + blackbox tests).
    - `go-gate-module`: `TestCleanupProvesHostSquashMergeFromLocalState` (untouched by B3) failed on Debian bookworm `git 2.39.5` and passed on host macOS `git 2.54.0`.
  - `./tests/evals/run.sh`: Ran 58 tests in 1.095s — OK (skipped=30)
- Isolated `mktemp -d` E2E test with freshly compiled `dist/ai-specs-darwin-arm64`:
  - GitHub materialized `pr-template.md` (not ignored by `git check-ignore`).
  - Provider switch `github` → `gitlab` pruned unmodified `pr-template.md` and created `mr-template.md`.
  - Provider switch `gitlab` → `bitbucket` preserved user-modified `mr-template.md` with notice and created Bitbucket `pr-template.md`.
  - `ai-specs recipe files vcs-flow` reported accurate active/inactive/modified/missing states; `--reset vcs-flow` backed up edited `.md` to the project cache and restored default.
  - `ai-specs doctor` reported `OK pr-template` for valid regular file and `WARN pr-template` for missing, `../outside.md`, and absolute outside path.

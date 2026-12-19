# Task: Post-ROB-12 — Documentation Consolidation & Checo Non-Blocking Follow-Ups

- **Item**: `item:410`
- **Branch**: `docs/post-rob12-consolidation-and-followups`
- **Base**: `origin/development` (`25c7dac1`, PR #805)

## Part A — Documentation Audit & Consolidation

- [x] Audited `README.md`, `docs/*`, and all 9 `catalog/recipes/*/README.md` files.
- [x] Added [`docs/README.md`](../docs/README.md) as a single navigable documentation map linking all core references, all 9 shipped recipes, workflows/hooks/ledger/verification docs, operational guides, and historical ADRs/records.
- [x] Linked `docs/README.md` from `README.md`, `docs/recipes-catalog.md`, and `tests/evals/README.md`.
- [x] Removed stale references (`@pilatos bb`, `bb`/`bb-cli` CLI prereqs, `TRELLO_API_KEY` env example, `ledgers/tracker.json` as primary store, `ledger_mode` default `warn` → `ask`, missing `pi`/`omp` in supported agents list) while keeping all `internal/blackbox/` doc contract assertions intact.

## Part B — Checo Non-Blocking Follow-Ups (PRs #802, #803, #804, #805)

- [x] **PR #803 (Bitbucket):** cleaned residual `bb` / `@pilatos` mentions in `docs/recipes-catalog.md`, `docs/capabilities.md`, `docs/recipe-schema.md`, and `tests/evals/README.md`; expanded remote URL examples (`ssh://`, `https://user@`) in `catalog/recipes/vcs-flow/skills/vcs-merge-workflow/adapters/bitbucket.md`.
- [x] **PR #803 (Pi `timeout` unit check):** verified read-only against installed `@earendil-works/pi-coding-agent` (`docs/mcp.md:70`, `dist/core/mcp-config-schema.js:64`, `dist/extensions/mcp/runtime.js:155-156`) that Pi interprets `timeout` in `.pi/mcp.json` as **seconds** (`* 1000`). Left `timeout = 30000` ms intact across recipes to avoid breaking ms-based runtimes and golden contracts; documented the finding in `docs/mcp-distribution.md`.
- [x] **PR #804 (Trello + Linear):** removed stale `# (e.g. $TRELLO_API_KEY).` comment in `ai-specs/ai-specs.toml`; chained `BuildRecipeMCPFor` output into the `metamcp` subtest in `internal/sync/tracker_flow_http_mcp_test.go`; updated stale `reconcile` comment and allowed querystring without trailing `/` in `board_id` regex in `catalog/recipes/tracker-flow/recipe.toml` with unit test `TestTrackerFlowCatalogBoardIDRegex`.
- [x] **PR #805 (ROB-12):** extracted `_redact_secrets()` in `tests/evals/lib/harness.py` and applied it to `stdout`/`stderr` tails in `write_evidence()` preserving line structure, with `WriteEvidenceRedactionTests`; updated `odd/tasks/rob-12-live-goldens.md` and `odd/changes/archive/2026-12-19-rob-12-live-goldens/archived.md` to record PR #805 merged at `25c7dac1`.
- [x] **PR #802 (`glab` behind `%2F`-rejecting proxies):** added fail-open numeric `project_id` fallback via `glab api` in `catalog/recipes/worktree-flow/gate/runner/vcs_probe.go` (avoiding `%2F` in both path and query string, exact `path_with_namespace` matching, no private hostnames) with unit tests in `vcs_probe_test.go`.
- [x] **`plan-build-flow` `odd` brief check:** documented the 3 contract constraints pinning `Default artifact store: openspec` without active `mode` in `catalog/recipes/plan-build-flow/README.md` (`config.mode` must declare no default; `[provides.brief]` has no `when_config` filtering; blackbox/eval tests assert the rendered line verbatim).

## Part C — Build & Docker Verification

- [x] Run `scripts/build-cli.sh` and `scripts/verify-cli-sums.sh` in Docker (`golang:1.24.13-bookworm`).
- [x] Run `go vet`, `go test -count=1 ./...` on root module and `catalog/recipes/worktree-flow/gate`.
- [x] Run `./tests/evals/run.sh`, Python eval unit tests, and `./tests/run.sh` in Docker.

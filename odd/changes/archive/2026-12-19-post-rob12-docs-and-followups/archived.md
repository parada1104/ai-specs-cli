# archived: post-rob12-docs-and-followups

- date: 2026-12-19
- item: `item:410`
- branch: `docs/post-rob12-consolidation-and-followups`
- base: `origin/development` (`25c7dac1`, PR #805)

## summary

- **Part A — Documentation consolidation:** added `docs/README.md` indexing all core docs, all 9 catalog recipes, workflow/hook/ledger/verify docs, operational guides, and historical records; linked it from `README.md`, `docs/recipes-catalog.md`, and `tests/evals/README.md`; cleaned stale `@pilatos`/`bb`/`TRELLO_API_KEY`/`ledgers/tracker.json`/default `ledger_mode` references while preserving `internal/blackbox/` doc contracts.
- **Part B — Checo non-blocking follow-ups:**
  - PR #803: removed residual `bb`/`@pilatos` mentions, expanded Bitbucket remote URL examples (`ssh://`, `https://user@`), and verified read-only that installed `@earendil-works/pi-coding-agent` interprets `timeout` in `.pi/mcp.json` as **seconds** (`* 1000`); kept canonical `timeout = 30000` ms across recipes and documented the mismatch in `docs/mcp-distribution.md`.
  - PR #804: removed stale `$TRELLO_API_KEY` comment in `ai-specs/ai-specs.toml`, chained `BuildRecipeMCPFor` in `tracker_flow_http_mcp_test.go` `metamcp` subtest, updated stale `reconcile` comment and `board_id` regex (allowing `?query` without trailing `/`) in `catalog/recipes/tracker-flow/recipe.toml` with unit test.
  - PR #805: redacted `stdout`/`stderr` tails in `write_evidence()` via `_redact_secrets()` (preserving lines) with unit test; updated `odd/tasks/rob-12-live-goldens.md` and `odd/changes/archive/2026-12-19-rob-12-live-goldens/archived.md` noting PR #805 merged at `25c7dac1`.
  - PR #802: added fail-open `glab api` numeric `project_id` fallback in `catalog/recipes/worktree-flow/gate/runner/vcs_probe.go` for proxies rejecting `%2F` (omitting `%2F` from both path and query string) with unit tests in `vcs_probe_test.go` and zero private hostnames.
  - `plan-build-flow` `odd` brief: preserved existing contracts and documented the 3 constraints (`config.mode` has no default, `[provides.brief]` has no `when_config`, blackbox/eval tests assert `Default artifact store` verbatim) in `catalog/recipes/plan-build-flow/README.md`.

## domains

### docs / follow-ups

- promotion: none (documentation consolidation, test hygiene, and non-blocking follow-ups; no canonical spec delta)

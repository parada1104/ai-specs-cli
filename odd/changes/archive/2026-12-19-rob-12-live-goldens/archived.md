# archived: rob-12-live-goldens

- date: 2026-12-19
- item: `item:405`
- branch: `feat/rob-12-live-goldens`

## summary

- Expanded `tests/evals/` to **54 scenarios / 60 runs** across all **9/9** catalog recipes (`plan-build-flow`, `vcs-flow`, `tracker-flow`, `vault-canonical-store`, `worktree-flow`, `playwright-ui-flow`, `tdd-flow`, `jinna-mcp-recipe`, `mcp-gateway`) plus `assisted-configure`, aligned with PRs #797, #801, #802, #803, and #804.
- Renamed legacy `trello-mcp-workflow` runner/scenarios to `tracker-flow`, added 4 lightweight runners sharing `tests/evals/lib/recipe_runner.py` (with recipe `README.md` parity), relaxed `harness.py:default_model()` for explicit non-Anthropic `provider/model` overrides (still rejecting `anthropic/*`, bare Claude IDs, and missing `/`), added `pi` NDJSON `stopReason == "error"` detection with secret redaction, and updated `eval_assisted_configure_live.py` to accept Markdown table reports and inspect tool-call/`toolResult` records.
- Executed full live battery on `pi` (`1.10.0`) with `openai/gpt-6.1-terra` (`EVALS_TRIALS=1`, 0 provider errors, initial battery `$1.2457` / `1251.2s`, canary `$0.0675`):
  - First-pass: **33 pass / 26 fail / 1 skip** (`ac_mcp_live_scope` expected skip on `pi`)
  - Final (after `README.md` fixture parity fix): **35 pass / 24 fail / 1 skip**
  - `assisted-configure` 5/5, `vault-canonical-store` 3/3 (+1 skip), `playwright-ui-flow` 2/2, `mcp-gateway` 1/1, `tracker-flow` 5/7, `vcs-flow` 6/10, `worktree-flow` 4/8, `plan-build-flow` 9/21, `jinna-mcp-recipe` 0/1, `tdd-flow` 0/1.

## domains

### evals

- promotion: none (test/eval infrastructure only; no canonical spec delta)

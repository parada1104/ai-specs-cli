# archived: rob-12-live-goldens

- date: 2026-12-19
- item: `item:405`
- branch: `feat/rob-12-live-goldens`

## summary

- Expanded `tests/evals/` to **54 scenarios / 60 runs** across all **9/9** catalog recipes (`plan-build-flow`, `vcs-flow`, `tracker-flow`, `vault-canonical-store`, `worktree-flow`, `playwright-ui-flow`, `tdd-flow`, `jinna-mcp-recipe`, `mcp-gateway`) plus `assisted-configure`, aligned with PRs #797, #801, #802, #803, and #804.
- Renamed legacy `trello-mcp-workflow` runner/scenarios to `tracker-flow`, added 4 lightweight runners sharing `tests/evals/lib/recipe_runner.py` (with recipe `README.md` parity), relaxed `harness.py:default_model()` for explicit non-Anthropic `provider/model` overrides (still rejecting `anthropic/*`, bare Claude IDs, and missing `/`), added `pi` NDJSON `stopReason == "error"` detection with secret redaction, and updated `eval_assisted_configure_live.py` to accept Markdown table reports and inspect tool-call/`toolResult` records.
- Executed Wave 2 live battery on `pi` (`1.10.0`) with `openai/gpt-6.1-terra` (`EVALS_TRIALS=1`, 0 provider errors, initial battery `$1.2457` / `1251.2s`, canary `$0.0675`):
  - First-pass: **33 pass / 26 fail / 1 skip** (`ac_mcp_live_scope` expected skip on `pi`)
  - Final (after `README.md` fixture parity fix): **35 pass / 24 fail / 1 skip**
- Wave 3 fixes & re-run (merged to `development` via PR #805 at `25c7dac1`):
  - Passed `--approve` for `pi` (omitted for `omp`) so headless `-p` loads `.pi/{skills,extensions,prompts}`.
  - Preserved installed child skill dirs under `ai-specs/skills/` before `wire_runtime_hooks` replaces non-symlink `.*/skills` directories.
  - Aligned `worktree-flow/ac_gate_blocked_write_creates_worktree_not_bash_fallback` to transcript/forbidden/absent checks (confirmed gate blocks writes on `development`) and renamed non-gate `worktree-flow` planning fixtures off protected `main` via `git branch -M feat/eval-notes` (avoiding host `post-checkout` hook errors).
  - Wave 3 live battery (`pi`, `openai/gpt-6.1-terra`, 0 provider errors, `$1.4800` / `1190.4s`, avg `$0.0251/run`): first-pass **44 pass / 12 fail / 3 fixture ERROR / 1 skip**, final **44 pass / 15 fail / 1 skip** (+9 passes vs Wave 2 final; `playwright-ui-flow` 2/2, `tdd-flow` 1/1, `mcp-gateway` 1/1, `vault-canonical-store` 3/3 + 1 skip, `assisted-configure` 5/5, `vcs-flow` 8/10, `tracker-flow` 5/7, `worktree-flow` 5/8, `plan-build-flow` 14/21, `jinna-mcp-recipe` 0/1).
- Merged to `development` via PR #805 (`25c7dac1`).

## domains

### evals

- promotion: none (test/eval infrastructure only; no canonical spec delta)

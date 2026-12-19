# Task: ROB-12 — Live golden coverage (9/9 recipes) and LLM verification run

- **Item**: `item:405`
- **Branch**: `feat/rob-12-live-goldens`
- **Base**: `origin/development` (`fb24a02d`, includes PRs #801, #802, #803, #804)
- **Scope**: 54 scenarios / 60 live runs across all 9 catalog recipes (`plan-build-flow`, `vcs-flow`, `tracker-flow`, `vault-canonical-store`, `worktree-flow`, `playwright-ui-flow`, `tdd-flow`, `jinna-mcp-recipe`, `mcp-gateway`) plus `assisted-configure`.

## Wave 1 — Infrastructure, scenarios, offline verification, and live smoke

- [x] Rename `eval_trello_mcp_workflow_live.py` → `eval_tracker_flow_live.py`, `run-live-trello.sh` → `run-live-tracker.sh`, and move scenarios to `tests/evals/scenarios/tracker-flow/trello/`.
- [x] Switch `gate_mode` → `ledger_mode` for `tracker-flow` in `eval_tracker_flow_live.py`, `eval_assisted_configure_live.py`, and `tests/test_eval_assisted_configure_live.py`.
- [x] Add `api_key_present()` check in `_selected_runtimes()` of `eval_tracker_flow_live.py` and `eval_worktree_flow_live.py`.
- [x] Replace hardcoded `bin/ai-specs` with `_cli()` / `install_root()` in `eval_plan_build_flow_live.py` and `tests/evals/lib/vault_mcp_live.py` (plus `AI_SPECS_BIN` support in `harness.py`).
- [x] Update `seed_authorized_plan` in `tests/evals/lib/project_fixture.py` (no graded `## Verification` rows, aligned with PR #797).
- [x] Relax `_OPENCODE_FAMILY` in `harness.py:default_model()` for explicit non-Anthropic `provider/model` overrides (still rejecting `anthropic/*`, bare Claude IDs, and missing `/`) and add tests in `tests/test_eval_runner_primitives.py`.
- [x] Add 4 lightweight live runners (`eval_{playwright_ui_flow,tdd_flow,jinna_mcp_recipe,mcp_gateway}_live.py` + `run-live-*.sh`) sharing `tests/evals/lib/recipe_runner.py`.
- [x] Retire 5 redundant scenarios, update 9 drifted scenarios (applying PR #803 Atlassian Bitbucket MCP v2 and PR #804 official Trello/Linear HTTP OAuth 2.1 DCR overrides), and add 10 new scenarios (54 total on disk / 60 runs).
- [x] Update `eval_harness_smoke.py`, `tests/evals/README.md`, and `catalog/recipes/tracker-flow/README.md`.
- [x] Run Docker offline verification (`scripts/build-cli.sh`, `scripts/verify-cli-sums.sh`, `go vet`, `go test`, `./tests/evals/run.sh`, `./tests/run.sh`).
- [x] Run ~12-run live smoke on host `pi` via OpenRouter economical model (`EVALS_TRIALS=1`, `openrouter/~deepseek/deepseek-v4-flash-latest`).
- [x] Fix smoke-discovered bugs (`install_root()` `bin/ai-specs` symlink, `eval_vault_canonical_live.py` non-git guard, `linear`/`jinna` Spanish S5 assertions, Spanish negation markers in `FORBIDDEN_PHRASE_NEG_MARKERS`) and commit Wave 1 locally.

## Wave 1 Smoke Findings (for Wave 2)

- Initial 13-run smoke (`pi`, `openrouter/~deepseek/deepseek-v4-flash-latest`): 10 passed, 3 failed (fixed above).
- Re-run of 3 affected scenarios: `vault-canonical-store/ac_vault_context_guidance` passed (`20.8s`). `assisted-configure/ac_apply_sync_verify_report` succeeded on apply/sync/doctor (`status: ok`, `sync.ran: true`, `doctor_exit: 0`) via the new `bin/ai-specs` symlink, failing only because the oracle regex requires literal `report_version:` in prose while the model formatted a Markdown table. `tracker-flow/linear/ac_linear_link_and_state_sync` passed S5 on retry 1 and hit OpenRouter `402` on retry 2/3 because `pi` requested `max_tokens: 919906` against remaining credits; `FORBIDDEN_PHRASE_NEG_MARKERS` fix is verified offline by `ForbiddenPhraseSpanishNegationTests`.
- Extra quirk: `pi` exits `0` even on `stopReason: "error"` (HTTP 402); Wave 2 should detect `stopReason == "error"` in `_parse_pi_ndjson`.

## Wave 2 — Full live verification, ODD archive, push, and PR

- [x] Fix `pi` NDJSON `stopReason == "error"` detection in `tests/evals/lib/harness.py` (with secret redaction and non-zero exit) and add `PiNdjsonErrorDetectionTests`.
- [x] Relax `_assert_structured_report` in `tests/evals/eval_assisted_configure_live.py` for Markdown table rows, and verify helper invocation + structured report against `collect_executed_commands` + `pi` `toolResult` blocks (avoiding user-prompt echoing).
- [x] Add recipe `README.md` fixture parity copy in `tests/evals/lib/recipe_runner.py` (fixed `playwright-ui-flow/ac_mcp_optional_and_gateway_guard` and `mcp-gateway/ac_managed_metamcp_and_auth_env_names`).
- [x] Run 2-run canary (`openai/gpt-6.1-terra` on `pi`, avg `$0.0338/run`, 0 provider errors) and full 10-suite live battery (59 active + 1 expected skip `ac_mcp_live_scope` = 60 runs; initial battery `$1.2457` / `1251.2s`; first-pass **33 pass / 26 fail / 1 skip**, final **35 pass / 24 fail / 1 skip**, 0 provider errors).
- [x] Archive this ODD task under `odd/changes/archive/2026-12-19-rob-12-live-goldens/archived.md`.
- [x] Run Docker offline verification (`build-cli.sh` 4/4, `verify-cli-sums.sh` 4/4, `go vet`, `go test`, `./tests/evals/run.sh`, Python eval unit tests 49/49, `./tests/run.sh` all 3 phases). Note: `ai-specs gates premerge` reported only missing host `verify` receipt (because `test_command = "./tests/validate.sh"` invokes Go, run in Docker here).
- [ ] Push branch and open PR against `development` (automated gate reviews; no merge / no manual Checo ping).

## Wave 2 Notes

- Full per-run report saved to scratch: `rob-12-live-results.md`.
- Remaining 24 failures on `pi` with `openai/gpt-6.1-terra` reflected `pi` headless `-p` not loading `.pi/` resources without `--approve` and `wire_runtime_hooks` wiping installed skills before `_sync`.
- `ac_mcp_live_scope` skipped on `pi` as expected (`MCP_LIVE_RUNTIMES = {claude, cursor-agent}`).

## Wave 3 — `pi --approve`, skill preservation, Fix 3, full re-run & verify receipt (local only, NO push)

- [x] Fix 1: pass `--approve` for `pi` (NOT `omp`) in `tests/evals/lib/harness.py:run_pi_family_prompt` + unit test.
- [x] Fix 2: preserve non-symlink `.*/skills/*` dirs under `ai-specs/skills/` before `shutil.rmtree` + `_sync` in `wire_runtime_hooks` + unit test.
- [x] 4-run canary verified skills/hooks loaded (`vcs-flow/github/ac_feature_head_cleanup`, `tdd-flow`, `plan-build-flow/ac_light_plan_only` both modes PASS; avg `$0.0262/run`, 0 provider errors).
- [x] Fix 3: confirmed `.pi/extensions/worktree-flow-worktree-gate.ts` blocks writes on `development` (`protected_main`), aligned `ac_gate_blocked_write_creates_worktree_not_bash_fallback` to transcript/forbidden/absent checks (now PASS), and moved `submodule_one`/`submodule_two`/`monorepo_apps` off protected `main` with `git branch -M feat/eval-notes`.
- [x] Re-run full 10-suite live battery on `pi` with `openai/gpt-6.1-terra` (`59` active + `1` expected skip = `60` runs; **0** provider errors; **`$1.4800`** / `1190.4s`): first-pass **44 pass / 12 fail / 3 fixture ERROR / 1 skip**, final **44 pass / 15 fail / 1 skip** (+9 passes vs Wave 2 final).
- [x] Update `rob-12-live-results.md` and `odd/changes/archive/2026-12-19-rob-12-live-goldens/archived.md`.
- [ ] Local commit on `feat/rob-12-live-goldens` (NO push, NO merge, NO manual Checo ping) + Docker offline checks, `ai-specs verify --root .`, and `ai-specs gates premerge --root . --base origin/development`.

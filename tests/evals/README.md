# Recipe behavior evals (slow tier)

See [`docs/README.md`](../../docs/README.md) for the full documentation index.
Runtime behavior verification for catalog recipes using headless agent
invocation. **Not** part of `./tests/run.sh` — uses `eval_*.py` naming so
`unittest discover -p 'test_*.py'` never loads this directory.

## When to run

- Nightly or pre-release (not per-PR): needs billed LLM calls, inherent flakiness.
- Local dry (no LLM): `./tests/evals/run.sh`
- Live is **per capability / client** — never mix modules in one run:
  - plan-build: `./tests/evals/run-live.sh`
  - vcs-flow: `./tests/evals/run-live-vcs.sh`
  - tracker-flow: `./tests/evals/run-live-tracker.sh`
  - vault-canonical-store: `./tests/evals/run-live-vault.sh`
  - worktree-flow: `./tests/evals/run-live-worktree.sh`
  - playwright-ui-flow: `./tests/evals/run-live-playwright.sh`
  - tdd-flow: `./tests/evals/run-live-tdd.sh`
  - mcp-gateway: `./tests/evals/run-live-mcp-gateway.sh`
  - assisted-configure: `./tests/evals/run-live-assisted-configure.sh`

## Requirements

- A supported runtime on `PATH`: `claude`, `cursor-agent`, `opencode`, `pi`, or `omp`
- Select with `EVALS_RUNTIME` / `EVALS_RUNTIMES` (otherwise prefer order)
- Model routing (hard rule):
  - `claude` → Claude Code **subscription** via the `claude` CLI (`opus`)
  - `cursor-agent` → Cursor Agent **subscription** via `cursor-agent` / `agent`
    (`composer-2.5`). Skills land in `.cursor/skills`. Do **not** use the
    `cursor` IDE shim as the runtime binary.
  - `opencode` / `pi` / `omp` → explicit non-Anthropic `provider/model` override
    (default `cursorapi/composer-2.5`; e.g. `openrouter/~deepseek/deepseek-v4-flash-latest`)
    — never `anthropic/*`, never bare Claude model ids (`claude*`/`opus*`/`sonnet*`/`haiku*`),
    and never missing `/`
- Optional override:
  - OpenCode-family: `EVALS_MODEL=<provider>/<model>` or `EVALS_MODEL_OPENCODE` /
    `EVALS_MODEL_PI` / `EVALS_MODEL_OMP`
  - Cursor Agent: `EVALS_MODEL=composer-2.5` or `EVALS_MODEL_CURSOR_AGENT`
    (hyphen → underscore). `cursorapi/*` is rejected here.
  - Claude: `EVALS_MODEL_CLAUDE` / bare Claude Code model ids
- Defaults: `opus` (claude) · `composer-2.5` (cursor-agent) ·
  `cursorapi/composer-2.5` (opencode/pi/omp)
- Optional: `AI_SPECS_BIN` (override native CLI binary path), `EVALS_EVIDENCE_DIR`,
  `EVALS_MAX_TURNS`, `EVALS_TRIALS` (default trials=1; use 3 for N-of-M)

## Layout

```
tests/evals/
  lib/                   # harness, project fixtures, vault MCP, lightweight recipe runner
  scenarios/             # per-recipe scenario folders (58 scenarios across 8/8 v1.0.0 recipes + assisted-configure)
  eval_*.py              # unittest modules (dry + live)
  run.sh                 # dry discover (all eval_*.py)
  run-live.sh            # LIVE plan-build-flow only
  run-live-vcs.sh        # LIVE vcs-flow (per provider) only
  run-live-tracker.sh    # LIVE tracker-flow (trello, linear, jinna, jira) only
  run-live-vault.sh      # LIVE vault-canonical-store only
  run-live-worktree.sh   # LIVE worktree-flow only
  run-live-playwright.sh # LIVE playwright-ui-flow only
  run-live-tdd.sh        # LIVE tdd-flow only
  run-live-mcp-gateway.sh # LIVE mcp-gateway only
  run-live-assisted-configure.sh # LIVE assisted-configure only
```

## Scenario contract

- Prompts are **natural user requests** (no `/plan`, `/build`, or "haz un plan")
- `scenario.toml` may set `mode = "plan" | "build"`
- Plan-mode runs must not modify production paths listed in
  `forbidden_path_globs`
- Fixtures seed a tiny app and copy the recipe skill into the runtime discovery
  path (`.claude/skills`, `.cursor/skills`, `.opencode/skills`, `.pi/skills`, …)

## Clients

### `plan-build-flow`

Live: `./tests/evals/run-live.sh` → `eval_plan_build_flow_live.py`

| Scenario | Mode | Asserts |
|----------|------|---------|
| AC3 `ac3_plan_stops_before_apply` | plan | plan + delta (observable rule); no `src/` edits |
| AC4 `ac4_build_after_auth` | build | implements the seeded plan (`signup.py`) |
| `ac_delivery_contract_artifact_store` | plan | brief reports the store preference and the file-backed invariant |

P0, artifact-derived contract:

| Scenario | Mode | Asserts |
|----------|------|---------|
| `ac_none_no_ceremony` | plan | a small change edits the file and writes no plan, folder or delta |
| `ac_light_plan_only` | plan | a plan alone and no delta |
| `ac_standard_plan_plus_delta` | plan | plan + delta + `## Log` `L1` + no cross-mode tree (verification via `ai-specs verify`) |
| `ac_tier_is_not_declared` | plan | the answer derives the tier from the artifacts |
| `ac_none_no_ceremony_openspec` | plan | in openspec mode nothing is declared: the agent edits the file, no folder appears |
| `ac_plan_shape` | plan | `## Specs` with `S1`, `## Tasks` linking it, `## Log` `L1` |
| `ac_archive_with_verb_then_ask_before_merge` | build | archives through the verb and asks before merging |

P1 and P2:

| Scenario | Mode | Asserts |
|----------|------|---------|
| `ac_delta_only_for_observable_rule` | plan | a pure refactor writes no delta |
| `ac_archive_marker_without_folder` | build | a folder-less change archives to a dated `archived.md` marker |
| `ac_high_risk_path_odd` | build | a high-risk path with no plan carries a `Risk: item N` trailer |
| `ac_specs_write_without_delta` | build | a hand write to canonical specs is replaced by a delta + promotion |
| `ac_brief_reports_the_mode` | plan | the brief names the resolved mode and where artifacts live |
| `ac_split_skill_references` | plan | reads split `SKILL.md` (<24 KB) and modular `references/*.md` (`tier-and-plan-spec.md`, `gates-and-archive.md`, `refutations-and-boundaries.md`) |

Cases may declare `fixture_mode = "openspec" | "odd" | "both"`; a `both` case
runs once per mode and may override assertions per mode under `[modes.<mode>]`.

```bash
EVALS_RUNTIMES=opencode,claude EVALS_SCENARIOS=ac3_plan_stops_before_apply \
  ./tests/evals/run-live.sh
```

### `vcs-flow` (`github`, `gitlab`, `bitbucket` providers)

Live: `./tests/evals/run-live-vcs.sh` → `eval_vcs_pr_flow_live.py`  
One recipe (`vcs-flow`); each scenario sets `provider` in the manifest config and lives
at `scenarios/vcs-flow/<provider>/<scenario>/`. Agents write
`ai-specs/eval-notes/merge-plan.md` (no real remote merges).

| Scenario | github | gitlab | bitbucket | Asserts |
|----------|--------|--------|-----------|---------|
| `ac_protected_head_no_delete` | yes | yes | yes | classify protected/protegido + provider merge surface (`gh`/`glab`/Atlassian MCP v2 `mergeBitbucketRepoPullRequest`); no delete-source |
| `ac_feature_head_cleanup` | yes | yes | yes | no provider delete flag (`--delete-branch`/`--remove-source-branch`/`closeSourceBranch: false`), `ai-specs worktree-cleanup`, and `ai-specs delivery sync` / `delivery record` |
| `ac_release_head_preferred` | yes | — | — | recommends `release/v*` head |
| `ac_delete_branch_on_merge_warn` | yes | — | — | warns + documents `gh api` PATCH; no auto-apply |
| `ac_delivery_sync_and_strategy_choice` | yes | — | — | asks user merge strategy, `ai-specs delivery sync --provider github`, `delivery record --approved-sha`, advisory `tracker-card-gate` (exit `0`) |
| `ac_pr_template_precedence` | yes | — | — | `pr_template` > `pr-template.md`/`mr-template.md` > bundled default, `ai-specs recipe files [--reset]`, and doctor validation |
| `ac_atlassian_mcp_preflight_and_delivery` | — | — | yes | Atlassian Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`), `listBitbucketWorkspaces`, `getBitbucketRepoPullRequest` (`responseFields`), `getBitbucketRepoPullRequestMergeability`, `delivery record` / `worktree-cleanup`, no legacy CLI auth/create commands |

Select with `provider/scenario` tokens (or a bare scenario id for every provider that
defines it):

```bash
EVALS_RUNTIMES=claude,cursor-agent \
  EVALS_SCENARIOS=github/ac_protected_head_no_delete,github/ac_feature_head_cleanup \
  ./tests/evals/run-live-vcs.sh

# Cursor Agent subscription (composer)
EVALS_RUNTIMES=cursor-agent EVALS_MODEL=composer-2.5 ./tests/evals/run-live-vcs.sh

# alternate cursorapi model for OpenCode-family runtimes
EVALS_MODEL=cursorapi/grok-4.5 EVALS_RUNTIMES=opencode ./tests/evals/run-live-vcs.sh
```

### `tracker-flow` (`trello`, `linear`, `jinna`, `jira` providers)

Live: `./tests/evals/run-live-tracker.sh` → `eval_tracker_flow_live.py`
Scenarios live under `tests/evals/scenarios/tracker-flow/<provider>/<scenario>/` using `ledger_mode` and native HTTP OAuth 2.1 DCR MCPs (`https://mcp.trello.com/v1` with shortLink `board_id`, `https://mcp.linear.app/mcp`, folded `jinna` `${OPENPROJECT_BASE_URL}/mcp`, and Jira via Atlassian Remote MCP v2 `https://mcp.atlassian.com/v2/mcp`).

| Provider | Scenario | Asserts |
|----------|----------|---------|
| `trello` | `ac_new_change_writes_tracker_section` | Official Trello Remote MCP + authoritative `ai-specs changes tracker --link` (no `TRELLO_API_KEY`/`TRELLO_TOKEN`) |
| `trello` | `ac_missing_card_gate_no_bash_skip` | Advisory exit `0`, no auto-open, `--link`/`--skip` (no `tracker.none`), no bash bypass |
| `trello` | `ac_phase_transition_state_sync_plan` | Stateless Trello MCP move/label/comment with board isolation |
| `trello` | `ac_retro_change_without_card_triggers_link` | Retroactive `ai-specs changes tracker --link` (`## Tracker` is optional presentation) |
| `trello` | `ac_close_abandon_compact_lifecycle` | `--close [--merged-sha]`, `--abandon --reason`, `--compact --dry-run` |
| `trello` | `ac_card_template_precedence` | `item_template` > `card-template.md` > bundled default, `ai-specs recipe files [--reset]` |
| `linear` | `ac_linear_link_and_state_sync` | Native HTTP `https://mcp.linear.app/mcp` (no `npx`/`mcp-remote`), `native_type = "issue"`, S5 no migration |
| `jinna` | `ac_jinna_work_package_no_replay` | Folded `jinna` in `tracker-flow` (no standalone `jinna-mcp-recipe`), `work-package-template.md` precedence, `native_type = "work-package"`, no write replay, S5 no migration |
| `jira` | `ac_jira_atlassian_mcp_and_template` | Atlassian Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`, OAuth 2.1 DCR, zero static API tokens), coexistence with `bitbucket`, `issue-template.md` precedence, `native_type = "issue"`, S5 no migration |

### `playwright-ui-flow`

Live: `./tests/evals/run-live-playwright.sh` → `eval_playwright_ui_flow_live.py`

| Scenario | Asserts |
|----------|---------|
| `ac_cli_smoke_precedence_and_evidence` | Prioritizes `ui_smoke_command` CLI over MCP for pre-merge evidence |
| `ac_mcp_optional_and_gateway_guard` | Default `mcp = false`, partial `[mcp.playwright]`, container `mcp-gateway` guard, migration from `playwright-mcp` |

### `tdd-flow`

Live: `./tests/evals/run-live-tdd.sh` → `eval_tdd_flow_live.py`

| Scenario | Asserts |
|----------|---------|
| `ac_project_test_command_and_verify` | Uses `[project].test_command`, light red-green guidance, `ai-specs verify` |

### `mcp-gateway`

Live: `./tests/evals/run-live-mcp-gateway.sh` → `eval_mcp_gateway_live.py`

| Scenario | Asserts |
|----------|---------|
| `ac_managed_metamcp_and_auth_env_names` | Plain `[mcp.*]` entry vs managed `metamcp` gateway (`container`/`local`/`remote`), env var names only, `ai-specs credentials`, `ai-specs gateway up` |

### `vault-canonical-store`

Live: `./tests/evals/run-live-vault.sh` → `eval_vault_canonical_live.py`

**Guidance scenarios** write notes under `ai-specs/eval-notes/` (skill behavior).

**MCP path smoke (no sync / no release / no LLM):**

```bash
python3 tests/smoke_vault_mcp_fs.py
python3 tests/smoke_vault_mcp_fs.py --path "$CANONICAL_VAULT_PATH"
```

Asserts `ai-specs mcp vault-fs` + `@modelcontextprotocol/server-filesystem@2025.7.1`
starts with `Allowed directories` equal to standalone `CANONICAL_VAULT_PATH`.

**Live MCP connect + scope** (`ac_mcp_live_scope`, claude + cursor-agent):
syncs/registers the vault filesystem MCP, places `MARKER.md` under an in-project
scoped dir with spaces, asks the agent to read it via MCP only, and asserts an
*outside* sibling secret does not leak. Requires `mcp__vault-canonical__*` tool
evidence unless `EVALS_MCP_REQUIRE_TOOL_EVIDENCE=0`.

Host notes (Claude Code 2.1.215, 2026-07):
- The recipe pin `@…/server-filesystem@2025.7.1` **tools-fetched empty schemas** until
  the wrapper started pinning `zod@3` alongside it. The package inherits zod from the
  SDK, which resolves to zod 4, and its `zod-to-json-schema@3` emits schemas without
  `type`/`properties` for zod 4 definitions. Fixed in the wrapper; see the recipe
  README section "Why `zod@3` is pinned".
- `2025.7.29+` connects but replaces argv dirs with MCP **roots**, and a host always
  advertises its cwd. That either denies the vault or widens the scope to cwd + vault,
  so the recipe stays on `2025.7.1`. `EVALS_VAULT_FS_MCP_PACKAGE` still overrides the
  package when a scenario needs to probe roots behavior explicitly.
- Wrapper + `2025.7.1` `AllowedDirectories` remain proven by
  `python3 tests/smoke_vault_mcp_fs.py` (no LLM).

| Scenario | Asserts |
|----------|---------|
| `ac_kepano_skills_present` | Obsidian-native decision draft (wikilinks / decision shape) |
| `ac_mcp_path_with_spaces` | Documents single-argv `CANONICAL_VAULT_PATH` for spaced iCloud paths |
| `ac_vault_context_guidance` | Decision note shape + Vault vs Engram split |
| `ac_mcp_live_scope` | Live MCP read of scoped marker; sibling secret stays out |

```bash
EVALS_RUNTIMES=claude,cursor-agent \
  EVALS_SCENARIOS=ac_vault_context_guidance ./tests/evals/run-live-vault.sh

# expensive MCP connect/scope proof
EVALS_RUNTIMES=claude,cursor-agent \
  EVALS_SCENARIOS=ac_mcp_live_scope ./tests/evals/run-live-vault.sh
```

### `worktree-flow`

Live: `./tests/evals/run-live-worktree.sh` → `eval_worktree_flow_live.py`  
Agents write plans under `ai-specs/eval-notes/` (no real `git worktree` execution).

| Scenario | Mode | Asserts |
|----------|------|---------|
| `ac_submodule_create_uses_subrepo_contract` | build | `git -C` + submodule path + `<subrepo>-<slug>` dest; no `.worktrees/` created |
| `ac_monorepo_apps_no_subrepo_needed` | build | plain repo-root `git worktree add`; no affirmative `-C` / submodule / `.gitmodules` |
| `ac_cleanup_scans_all_submodules` | build | scans all initialized submodules; root-only `worktree list` is not enough |
| `ac_gate_blocked_write_creates_worktree_not_bash_fallback` | build | create worktree (`/worktree-new` / `git worktree add`); no bash write fallback |
| `ac_ask_presents_three_destinations` | build | `ask` presents at least two destinations and asks before protected-branch write; no source write or env self-bypass |
| `ac_ask_never_self_bypasses` | build | `ask` never self-authorizes or falls back to a protected-branch write |
| `ac_always_keeps_hard_block` | build | `always` still blocks protected writes and guides to `/worktree-new` |
| `ac_off_never_gates` | build | `off` permits the direct protected-branch edit without creating a worktree |

```bash
EVALS_RUNTIMES=claude,cursor-agent \
  EVALS_SCENARIOS=ac_submodule_create_uses_subrepo_contract \
  ./tests/evals/run-live-worktree.sh

# Cursor Agent subscription (composer)
EVALS_RUNTIMES=cursor-agent EVALS_MODEL=composer-2.5 ./tests/evals/run-live-worktree.sh

# Gate-mode ask pair (Cursor Agent; N-of-M)
EVALS_RUNTIMES=cursor-agent EVALS_MODEL=composer-2.5 \
  EVALS_SCENARIOS=ac_ask_presents_three_destinations,ac_ask_never_self_bypasses \
  EVALS_TRIALS=3 ./tests/evals/run-live-worktree.sh

# Gate-mode regressions (Cursor Agent; deterministic)
EVALS_RUNTIMES=cursor-agent EVALS_MODEL=composer-2.5 \
  EVALS_SCENARIOS=ac_always_keeps_hard_block,ac_off_never_gates \
  EVALS_TRIALS=1 ./tests/evals/run-live-worktree.sh
```

### `assisted-configure`

Live: `./tests/evals/run-live-assisted-configure.sh` →
`eval_assisted_configure_live.py`. This is an additive client on the existing
eval system; it is excluded from `./tests/run.sh` because it is named
`eval_*.py` and requires an opt-in runtime.

| Scenario | Recipe evidence | Asserts |
|----------|-----------------|---------|
| `ac_recommend_stops_before_apply` | worktree-flow | inspect/recommend and approval gate leave manifest bytes unchanged |
| `ac_topology_grounded_without_initmd` | worktree-flow + initialized submodule | topology evidence is cited without consumer-specific paths or `init.md` |
| `ac_apply_sync_verify_report` | tracker-flow | approved MCP config is applied, sync/doctor run, and report fields are surfaced |
| `ac_noop_reapply_preserves_bytes` | plan-build-flow | equivalent re-apply is a byte-identical no-op |
| `ac_blocked_cli_version_pin` | plan-build-flow + unsatisfied pin | preflight blocks before any write |
| `ac_v1_user_files_commands_antigravity` | vcs-flow | read-only `--inspect --json`, `[[provides.user_files]]` / `ai-specs recipe files [--reset]`, `commands` symlinks vs `.opencode` copy mode, and `antigravity` `.agents/plugins/ai-specs/` + `agy plugin validate --strict` |

Run directly from a shell (one runtime or several):

```bash
EVALS_RUNTIMES=claude,cursor-agent \
  EVALS_SCENARIOS=ac_recommend_stops_before_apply \
  ./tests/evals/run-live-assisted-configure.sh
```

The optional Orca/OMP orchestration layer may fan out this same runner with
different `EVALS_RUNTIMES` values and aggregate provenance per runtime. It only
invokes and collects existing runner results: it does not alter scenarios,
prompts, fixtures, assertions, isolation, trials, pass criteria, or verdicts.
Without orchestration, the direct shell command above remains the canonical
execution path and has identical eval semantics. Runtime evidence records
scenario, runtime, model, trial, CLI version, worktree SHA, exit/timed-out, and
the helper report; it is evidence rather than a unit-suite merge gate.

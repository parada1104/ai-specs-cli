# Barrido specs 1 — sync, render, locks, releases, upgrades (batch 1)

## Specs

- S1. Every requirement that names a deleted `lib/*.sh` or `lib/_internal/*.py` implementation SHALL be
  restated against the Go implementation that replaces it, keeping the behavioral claim unchanged.
- S2. Requirements that describe removed machinery SHALL be deleted, not reworded into something the
  code still does not do.
- S3. The `bootstrap-board` marker SHALL be documented at
  `<cache>/.recipe/<recipe-id>/bootstrap-ready` holding three lines (`board_id=`, `default_list=`,
  `epic_list=`); the "fails when `board_id` is missing" scenario SHALL be removed (only
  `validate-config` enforces required fields).
- S4. `sync-lock` SHALL list `[links]` in the emitted section order (after `[hooks]`) and SHALL describe
  `kind` as an open set whose prune-relevant values are `gate`, `doc` and `recipe-command`.
- S5. `sync-output-verbosity` SHALL state that a fan-out child inherits the parent's verbose mode
  (in-process), and the shell-`errexit` requirements SHALL be replaced by "the wrapped step's status is
  returned unchanged after cleanup".
- S6. `runtime-hook-distribution` SHALL document that CLI-served recipes (worktree-flow,
  trello-mcp-workflow, plan-build-flow) wire `exec "$cli" <verb>` with no materialized script, and that
  their config arrives through the per-project runtime snapshot rather than wiring env. The cursor deny
  JSON SHALL be `{"permission":"deny","agent_message":…}` (no `user_message`).
- S7. `runtime-brief-rendering` SHALL state the real section order (intro, project, mcp, runtime_flow,
  tracker, context_sources, conflict_policy, workflow_rules, useful_commands), SHALL record
  `--preserve-if-runtime-brief` as inert, and SHALL state that init writes
  `# AGENTS.md - Runtime context\n` exactly.
- S8. `rules-audit` SHALL replace the `rule_items` claim with `sources.cursor_rules[]`,
  `sources.cursorrules` and `sources.agents_md_sections[]`, SHALL add the "no rules but AGENTS.md
  present → Mode A" row, and SHALL replace `lib/_internal/rules-inventory.py` with
  `internal/rulesaudit`.
- S9. `release-materialization` SHALL state that `hooks/worktree-gate.sh` MUST NOT exist and that
  `.claude/settings.json` wires the CLI-served hook.
- S10. `upgrade-command` SHALL document the `KindBinary` install (regular executable at
  `~/.local/bin/ai-specs`, SHA256SUMS-verified release asset), SHALL allow dry-run to fetch
  `origin/main`, SHALL drop the "narrows on upgrade" scenario, and SHALL cite `internal/upgrade`.
- S11. `cli-version-contract` SHALL read `VERSION` from `AI_SPECS_HOME` (no `lib/`) and SHALL state that
  `[meta]` is written by `sync`, preserving `synced_at` when `cli_version` is unchanged.
- S12. The non-canonical H1 of `runtime-hook-distribution` SHALL become `# runtime-hook-distribution
  Specification`, delivered by the MODIFIED delta for that domain.

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S5 | worker | one |
| T2 | S6-S7 | worker | one |
| T3 | S8-S12 | worker | one |

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-specs-sync-render/plan.md)

````markdown
## Tasks

| ID | Spec | Domains | Route | Commit |
|----|------|---------|-------|--------|
| T1 | S1-S5 | sync-hooks, sync-lock, sync-output-verbosity, runtime-brief-rendering, rules-audit, upgrade-command, cli-version-contract (S1 restatements) | worker | pending |
| T2 | S6-S7 | runtime-hook-distribution, runtime-brief-rendering | worker | pending |
| T3 | S8-S12 | rules-audit, release-materialization, upgrade-command, cli-version-contract, runtime-hook-distribution (H1) | worker | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `grep -rnE "agents-render\.py\|recipe-materialize\.py\|rules-inventory\.py\|refresh-bundled\.py\|lib/(sync\|sync-agent)\.sh" odd/specs/{sync-hooks,sync-lock,sync-output-verbosity,runtime-hook-distribution,runtime-brief-rendering,rules-audit,release-materialization,upgrade-command,cli-version-contract}/spec.md` prints nothing after promotion |
| S2 | `go test ./internal/sync/...` (step.go and sync.go carry the status-after-cleanup behavior the replaced errexit requirements now describe) |
| S3 | `go test ./internal/sync/ -run TestRecipeHooksMarkerBytes` |
| S4 | `go test ./internal/lock/...` |
| S5 | `go test ./internal/sync/ -run 'TestAgentRunNestedSuppressesFraming\|TestSyncOneAgentClaudeFullFanout'` |
| S6 | `go test ./internal/sync/ -run 'CLIServed\|TestRenderHooksWiresCLICommandPerAgent\|TestSyncWritesRuntimeSnapshot'` |
| S7 | `go test ./internal/sync/ -run 'Brief\|AgentsRender'` and `go test ./internal/cli/ -run Init` |
| S8 | `go test ./internal/rulesaudit/... ./internal/cli/...` |
| S9 | `python3 -m unittest tests.test_release_materialization` |
| S10 | `go test ./internal/upgrade/...` |
| S11 | `go test ./internal/cliversion/...` |
| S12 | `head -1 odd/specs/runtime-hook-distribution/spec.md` prints `# runtime-hook-distribution Specification` after promotion |

## Log


L2: deltas for the nine batch-1 domains written under `odd/changes/specs-sync-render/specs/`
(23 MODIFIED in runtime-brief-rendering, 8 in upgrade-command, 6 in sync-output-verbosity, 5 in rules-audit,
4 in runtime-hook-distribution, 2 each in sync-lock and cli-version-contract, 1 each in sync-hooks and
release-materialization; ADDED: `CLI-served recipe hooks wire the CLI verb`, `Binary install upgrade`).
Not promoted, not committed.
````

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: this file is the per-change derivation of the batch-1 half of the audit; T1-T3 land in one PR
(`feat/specs-sync-render`).

L3 (evidence): PR #673 holds this change; `ai-specs gates premerge specs-sync-render --root .` reads `premerge-guardian: OK`. One review slice, no merge.

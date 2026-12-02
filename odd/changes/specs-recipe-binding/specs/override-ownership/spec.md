# Delta for override-ownership

## MODIFIED Requirements

### Requirement: Update policy by category

Governed targets SHALL honor `auto`, `confirm`, or `never-force`. Templates
default to `auto` unless `update_policy` is set on the recipe template entry.
Runtime hook scripts that sync materializes SHALL follow a gate provenance
policy distinct from template overrides: a recorded baseline matching current
bytes is treated as unmodified and MAY be force-updated by ordinary sync; a byte
mismatch or missing baseline is treated as user-modified or unknown and MUST be
preserved with a warning; an explicit refresh MAY replace a customized gate only
after its exact pre-refresh bytes are saved to the cache-only immutable backup
(see *Gate hook provenance and refresh backup*). Gates that the CLI serves are
not materialized and are outside this policy (see the same requirement).

| Policy | On `managed_stale` |
|---|---|
| `auto` | overwrite with current catalog render and update lock |
| `confirm` | preserve and WARN with refresh instructions in v1 |
| `never-force` | preserve and WARN with refresh instructions |

#### Scenario: Auto policy force-updates managed stale

- **GIVEN** a managed-stale target with effective policy `auto`
- **WHEN** sync runs
- **THEN** the target is overwritten with current catalog content
- **AND** the lock hash is updated without a user-modified warning

#### Scenario: User-modified is never force-updated

- **GIVEN** a target whose bytes differ from its managed hash
- **WHEN** sync runs
- **THEN** the target remains unchanged
- **AND** sync emits a non-blocking warning naming the path and indicating
  user modification with `rm <target> && ai-specs sync` refresh guidance

#### Scenario: Customized materialized gate is preserved instead of rewritten

- **GIVEN** a materialized gate hook script whose current bytes differ from its recorded baseline
- **WHEN** ordinary sync runs
- **THEN** the gate remains unchanged
- **AND** sync warns with `rm <target> && ai-specs sync` refresh guidance
- **AND** the gate is not treated as a template override

### Requirement: Doctor alignment

Doctor SHALL use the same classifier: warn for user-modified and diverged
untracked targets, and for managed-stale targets under `confirm` or
`never-force`; it SHALL remain quiet for managed-current and managed-stale
`auto` targets.

For materialized gate hook scripts, doctor SHALL warn when the current bytes
differ from the recorded baseline or when no baseline exists, and SHALL remain
quiet for gates whose baseline matches. Doctor SHALL NOT grade provenance for
CLI-served gate scripts (`worktree-gate.sh`, `tracker-card-gate.sh`,
`plan-build-gate.sh`); for the worktree-gate it SHALL warn when the retired
`ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` launcher is still
present, with `rm ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh && ai-specs sync`
guidance.

#### Scenario: Doctor warns on a customized gate

- **GIVEN** a materialized gate hook script whose current bytes differ from its recorded baseline
- **WHEN** doctor runs
- **THEN** it warns naming the path and indicating user modification
- **AND** it stays quiet for gates whose baseline matches current bytes

#### Scenario: Doctor skips provenance for CLI-served gates

- **GIVEN** a file at the path of a CLI-served gate script
- **WHEN** doctor runs
- **THEN** it SHALL NOT grade that file against a baseline

### Requirement: Gate hook provenance and refresh backup

For runtime hook scripts that sync materializes (for example the hook scripts of recipes whose gates the CLI does not serve), the CLI SHALL record a provenance baseline of the exact normalized bytes it last rendered, using the managed lock record mechanism or the per-project cache. Sync MUST classify each materialized gate hook against that baseline:

- baseline matches current bytes → unmodified; sync MAY force-update the gate and update the baseline
- baseline present but current bytes differ → user-modified; sync MUST preserve the gate with a warning
- no baseline → unknown provenance; sync MUST preserve the gate with a warning, and a baseline SHALL be recorded only when the CLI itself renders the gate

An explicit refresh or replacement of a customized gate hook MUST first save the exact pre-refresh bytes to a cache-only immutable backup in the per-project CLI cache, keyed deterministically by project cache key and project-relative target, with a content-hash suffix or equivalent so repeated refreshes cannot overwrite the original snapshot. Backup and baseline/lock updates MUST be atomic (all-or-nothing) and collision-safe; on any failure the gate MUST remain unchanged. Gate provenance, refresh, and backup MUST NOT depend on any external provider and MUST behave identically when external orchestration is absent or disabled.

The worktree-flow `worktree-gate`, the trello-mcp-workflow `tracker-card-gate`, and the plan-build-flow `plan-build-gate` are served by the CLI and SHALL NOT be materialized: sync SHALL wire the CLI verb into the agent hook configuration instead of a launcher script. When a launcher script for one of them is left over and recorded in the lock as a managed gate, sync SHALL remove it, and when its bytes differ from the recorded baseline sync SHALL print a notice `removed user-modified <name> launcher <path> (ai-specs now serves it from the CLI)` instead of preserving it.

#### Scenario: Baseline match refreshes the generated gate

- GIVEN a materialized gate whose recorded baseline matches its current bytes
- AND the current would-write catalog bytes differ
- WHEN ordinary sync runs
- THEN the gate is updated and the baseline is updated
- AND no user-modified warning is emitted

#### Scenario: Byte mismatch preserves the customized gate

- GIVEN a materialized gate whose current bytes differ from its recorded baseline
- WHEN ordinary sync runs
- THEN the gate remains unchanged
- AND sync warns naming the path with refresh guidance

#### Scenario: Missing provenance preserves the gate

- GIVEN a materialized gate with no recorded baseline
- WHEN ordinary sync runs
- THEN the gate is preserved with a warning
- AND no baseline is seeded because the CLI did not render the gate

#### Scenario: Explicit refresh backs up pre-refresh bytes immutably

- GIVEN a customized gate and an explicit user refresh
- WHEN the refresh runs
- THEN the exact pre-refresh bytes are saved to the cache-only immutable backup
- AND the gate is replaced with current content and the baseline is updated

#### Scenario: Repeated refresh is collision-safe

- GIVEN an earlier explicit refresh created a backup
- AND the gate is customized again and explicitly refreshed
- WHEN a second explicit refresh runs
- THEN the original snapshot remains intact
- AND the new pre-refresh bytes are backed up under a distinct path without collision

#### Scenario: Failed backup or lock write leaves the gate unchanged

- GIVEN an explicit refresh whose backup or baseline write fails
- WHEN the refresh runs
- THEN the gate remains unchanged
- AND lock/cache state is not partially updated

#### Scenario: Absent or disabled external orchestration keeps behavior identical

- GIVEN external orchestration is absent or disabled
- WHEN ordinary sync or an explicit refresh runs
- THEN gate provenance and backup behavior is identical
- AND no external provider is invoked

#### Scenario: CLI-served gate is not materialized

- GIVEN the worktree-flow recipe is enabled
- WHEN ordinary sync runs
- THEN no `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` is materialized
- AND the agent hook configuration invokes the CLI verb `worktree-gate --hook <id>`

#### Scenario: Leftover launcher modified by the user is removed with a notice

- GIVEN `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` is recorded in the lock as a managed gate
- AND its current bytes differ from the recorded baseline
- WHEN ordinary sync runs
- THEN the launcher is removed
- AND sync prints `removed user-modified worktree-gate launcher ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh (ai-specs now serves it from the CLI)`

#### Scenario: Unmodified leftover launcher is removed silently

- GIVEN a leftover CLI-served launcher recorded in the lock as a managed gate
- AND its current bytes match the recorded baseline
- WHEN ordinary sync runs
- THEN the launcher is removed
- AND sync prints no user-modified notice

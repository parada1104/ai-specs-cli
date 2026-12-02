# Delta for override-ownership

## MODIFIED Requirements

### Requirement: Gate hook provenance and refresh backup

For runtime hook scripts that sync materializes (for example the hook scripts of recipes whose gates the CLI does not serve), the CLI SHALL record a provenance baseline of the exact normalized bytes it last rendered, using the managed lock record mechanism or the per-project cache. Sync MUST classify each materialized gate hook against that baseline:

- baseline matches current bytes → unmodified; sync MAY force-update the gate and update the baseline
- baseline present but current bytes differ → user-modified; sync MUST preserve the gate with a warning
- no baseline → unknown provenance; sync MUST preserve the gate with a warning, and a baseline SHALL be recorded only when the CLI itself renders the gate

An explicit refresh or replacement of a customized gate hook MUST first save the exact pre-refresh bytes to a cache-only immutable backup in the per-project CLI cache, keyed deterministically by project cache key and project-relative target, with a content-hash suffix or equivalent so repeated refreshes cannot overwrite the original snapshot. Backup and baseline/lock updates MUST be atomic (all-or-nothing) and collision-safe; on any failure the gate MUST remain unchanged. Gate provenance, refresh, and backup MUST NOT depend on any external provider and MUST behave identically when external orchestration is absent or disabled.

The worktree-flow `worktree-gate`, the trello-mcp-workflow `tracker-card-gate`, and the plan-build-flow `plan-build-gate` are served by the CLI and SHALL NOT be materialized: sync SHALL wire the CLI verb into the agent hook configuration instead of a launcher script. When a launcher script for one of them is left over and recorded in the lock as a managed gate, sync SHALL remove it. Before removing a launcher whose bytes differ from the recorded baseline, or whose baseline cannot be established (the file is unreadable), sync MUST save its exact current bytes to the same cache-only immutable backup used for an explicit refresh, and MUST print a notice `removed user-modified <name> launcher <path> (ai-specs now serves it from the CLI)` naming the file and the backup location instead of preserving it. If that backup cannot be written, sync MUST keep the launcher and its lock record and warn naming the file. A launcher whose bytes match the baseline loses nothing: sync removes it silently and takes no backup. A launcher with no recorded baseline is not a managed record (the lock keeps no managed record without `sha256`), so sync cannot prove it wrote it and MUST leave it untouched.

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

#### Scenario: Leftover launcher modified by the user is backed up and removed with a notice

- GIVEN `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` is recorded in the lock as a managed gate
- AND its current bytes differ from the recorded baseline
- WHEN ordinary sync runs
- THEN the exact current bytes are saved to the cache-only immutable backup before the launcher is removed
- AND the launcher is removed
- AND sync prints `removed user-modified worktree-gate launcher ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh (ai-specs now serves it from the CLI)` and the backup location

#### Scenario: Failed launcher backup keeps the launcher

- GIVEN a leftover CLI-served launcher whose bytes differ from the recorded baseline
- AND the cache-only backup cannot be written
- WHEN ordinary sync runs
- THEN the launcher and its lock record remain unchanged
- AND sync warns naming the launcher

#### Scenario: Unmodified leftover launcher is removed silently

- GIVEN a leftover CLI-served launcher recorded in the lock as a managed gate
- AND its current bytes match the recorded baseline
- WHEN ordinary sync runs
- THEN the launcher is removed
- AND sync prints no user-modified notice
- AND no backup is taken

#### Scenario: Launcher with no recorded baseline is left untouched

- GIVEN a leftover CLI-served launcher whose lock record has no `sha256`
- WHEN ordinary sync runs
- THEN the launcher is neither removed nor backed up

# bugs-a1-overrides

## Specs

- **S1.** Before sync removes a retired CLI-served gate launcher (`worktree-gate`, `tracker-card-gate`, `plan-build-gate`) whose bytes differ from the recorded baseline, it SHALL save the exact bytes to the cache-only immutable refresh backup and print the `removed user-modified <name> launcher <path> (ai-specs now serves it from the CLI)` notice with the backup location; a failed backup keeps the launcher and its record with a warning, an unmodified launcher is removed silently without a backup, and a launcher with no recorded baseline (the lock keeps no managed record without `sha256`) is left untouched.
- **S2.** A file at `ai-specs/recipes/<id>/overrides/config.toml` is inert: sync succeeds, the effective recipe config comes only from `[recipes.<id>.config]` in `ai-specs.toml`, and the file is neither modified nor removed.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1 | Back up a modified retired launcher before removal, keep it when the backup fails (`internal/sync/orphans.go`) and update the launcher tests | worker | pending |
| T2 | S2 | Regression test that `overrides/config.toml` is inert | worker | pending |
| T3 | S1 | Delta for `override-ownership`: `Gate hook provenance and refresh backup` | worker | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/sync/ -run 'TestSyncPrunesRetiredGateLauncher|TestSyncKeepsRetiredGateLauncherWhenBackupFails|TestSyncKeepsUnrecordedRetiredGateLauncher|TestSyncRetiresPlanBuildGateScript|TestSyncRetiresTrackerCardGateScript'` |
| S2 | `go test ./internal/sync/ -run TestSyncIgnoresRecipeOverridesConfigToml` |

## Log

- **L1** — Lee y ejecuta .git/encargos/08-bugs-conciliacion.md (los 18 candidatos de tu informe triageados por Robert/Cody en 3 lotes: A1 contrato/pérdida de datos, A2 endurecimiento de validación, B specs/docs honestos; un change ODD + PR por lote, sin mergear). Cierra con LISTO bugs-conciliacion o LOTE LISTO por tanda.
- **L2** — the human decided: delete the launcher but back up its bytes first and always warn; the overrides loader premise is closed as not-a-bug with a regression test.

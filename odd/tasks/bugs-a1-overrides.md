# bugs-a1-overrides

Contrato y pérdida de datos: el launcher retirado que el usuario editó, y el fichero de overrides inerte.

## Specs

- **S1.** Before removing a retired CLI-served gate launcher whose bytes differ from the recorded
  baseline, or whose baseline cannot be established, sync SHALL save the exact current bytes to the
  cache-only immutable backup used for an explicit refresh, and SHALL print a notice naming the file and
  the backup location. If that backup cannot be written, sync SHALL keep the launcher and its lock record
  and warn. An unmodified launcher loses nothing and is removed silently with no backup. A launcher with
  no recorded baseline is not a managed record, so sync SHALL leave it untouched.
- **S2.** Sync SHALL NOT read, apply, modify or fail because of an
  `ai-specs/recipes/<id>/overrides/config.toml`; the recipe's effective configuration SHALL come only from
  `[recipes.<id>.config]` in `ai-specs.toml`.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1 | Back up the bytes before removing a retired launcher and notice it | worker | pending |
| T2 | S2 | Pin the inert overrides file with a regression test | worker | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/sync/ -run TestSyncPrunesRetiredGateLauncher\|TestSyncKeepsRetiredGateLauncherWhenBackupFails\|TestSyncKeepsUnrecordedRetiredGateLauncher` |
| S2 | `go test ./internal/sync/ -run TestSyncIgnoresRecipeOverridesConfigToml` |

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-bugs-a1-overrides/plan.md)

````markdown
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
````

## Log

- **L1** — Lee y ejecuta .git/encargos/08-bugs-conciliacion.md (los 18 candidatos de tu informe triageados por Robert/Cody en 3 lotes: A1 contrato/pérdida de datos, A2 endurecimiento de validación, B specs/docs honestos; un change ODD + PR por lote, sin mergear). Cierra con LISTO bugs-conciliacion o LOTE LISTO por tanda.
- **L2** — The premise of A1 was stale against the canonical specs merged in #671: `override-ownership`
  already said the launcher is removed with a notice, and `recipe-overrides-runtime` already said no
  loader exists. The human decided: keep removing the launcher, but back up its bytes first and always
  notice; and close the loader premise as not-a-bug with a regression test. Both decisions are in force
  here.
- **L3** — Evidence: the missing-baseline launcher is unreachable in sync because the lock drops a managed
  record without `sha256` (`internal/lock/lock.go:172-190`), so such a file is not in the prune list and is
  left untouched. The delta records that instead of promising a notice that cannot fire.

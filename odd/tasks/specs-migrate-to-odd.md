# ODD Tasks: Migrate openspec canonical domains into odd/specs as a pure rename

## Specs

- **S1.** `ai-specs specs migrate-to-odd` moves selected (or every) domain directory of `openspec/specs/` to `odd/specs/` as a pure rename: `spec.md` bytes are never edited.
- **S2.** `--dry-run` reports every planned move and writes nothing.
- **S3.** The command is idempotent: a domain already present only under `odd/specs/` is reported as already migrated, and a second run makes no change and exits 0.
- **S4.** A domain present in both trees is a conflict: the command refuses, moves nothing, lists the conflicting domains and exits non-zero, so it never overwrites a canonical spec.
- **S5.** The command refuses when the project does not declare plan-build-flow `mode = "odd"`, because moving the canonical tree while the mode still reads openspec would desync the parity source.
- **S6.** After a real migration the command reports the remaining live references to `openspec/specs` in the repository (excluding `.git/` and the openspec archive) so the operator can finish the sweep. The report is informational, never a rename failure.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2, S3, S4, S5, S6 | Implement the domain migration service | internal/specs/migrate.go | 56195534 |
| T2 | S1, S2 | Expose the specs migrate-to-odd subcommand with --root, --domain and --dry-run | internal/cli/specs.go | 56195534 |
| T3 | S1, S2, S3, S4, S5 | Pin the rename, dry-run, idempotency, conflict and mode guard with tests | internal/specs/migrate_test.go | 56195534 |
| T4 | S2 | Pin the CLI surface and its exit codes | internal/cli/specs_test.go | 56195534 |
| T5 | S6 | Pin the remaining-reference report | internal/specs/migrate_test.go | 56195534 |

## Verification

- **S1: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsRenamesPreservingBytes`, exit 0
- **S2: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsDryRunWritesNothing`, exit 0
- **S3: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsIsIdempotent`, exit 0
- **S4: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsConflictMovesNothing`, exit 0
- **S5: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsRefusesOutsideOddMode`, exit 0
- **S6: PASS** — `go test ./internal/specs/ -run TestMigrateDomainsReportsRemainingReferences`, exit 0

## Log

- **L1** — Encargo 02-followups-v0304, F2: "`plan-build-flow` ya migró a mano en #650; quedan ~53 dominios en `openspec/specs/`. Hace falta un comando (o subcomando de specs) que migre dominios al layout `odd/specs/` como renombre puro (sin editar contenido), idempotente, con dry-run, y que actualice/verifique que no queden referencias vivas a la ruta vieja. No ejecutes la migración masiva del repo en este encargo: solo el comando, testeado."
- **L2** — Decision: the command verifies and reports live references instead of rewriting them, because rewriting would edit files the migration is defined as leaving untouched. The bulk migration of this repository stays out of this change.

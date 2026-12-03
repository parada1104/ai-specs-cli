# Encargo 12 batch 11 — doctor and rules audit

Eleventh batch. The roadmap said 6 files and was right about the count and wrong about the weight:
**6 files, 3,089 lines, 149 cases**, heavier than any batch-9 or batch-10 slice. Ships as four PRs plus
the two files batch 10 left unassigned.

## Specs

- S1. The census SHALL be re-measured: 6 files, 3,089 lines, 149 cases.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test; the census
  matched many by name, so every deletion candidate SHALL be opened first.
- S4. A behaviour with no Go counterpart SHALL be ported, not assumed covered.
- S5. A test whose name overstates its coverage SHALL be recorded as a gap (program S7), not counted.
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean and run
  the remaining Python suite (program S17) after its retirement.
- S7. No dependency SHALL be added; `catalog/` SHALL NOT change in this batch.
- S8. Comments minimal and in English.

## Census

| File | Lines | Cases | Slice |
|---|---|---|---|
| `test_doctor.py` | 1,673 | 89 | 11C |
| `test_rules_audit.py` | 517 | 28 | 11A |
| `test_doctor_tracker_card.py` | 428 | 21 | 11B |
| `test_doctor_worktree_gate.py` | 227 | 9 | 11B |
| `test_doctor_readonly.py` | 121 | 1 | 11C |
| `test_rules_audit_readonly.py` | 123 | 1 | 11A |
| **Group** | **3,089** | **149** | |
| `test_cli_version.py` (unassigned in batch 10) | 245 | 16 | 11F |
| `test_docs_drift_fixes.py` (unassigned in batch 10) | 316 | 23 | 11F |

`cli_version` lands here because it is the version-policy twin of `CliVersionDoctorTests` and its Go side
is almost complete; `docs_drift_fixes` is a mixed CLI-surface bag and is ported whole here rather than
split, so no residue file has to survive until batch 15.

## Slices

| Slice | Files | Lines / cases | Why together |
|---|---|---|---|
| **11A** | `rules_audit`, `rules_audit_readonly` | 640 / 29 | one verb, one transport; the read-only snapshot has no Go counterpart and must be ported |
| **11B** | `doctor_worktree_gate`, `doctor_tracker_card` | 655 / 30 | the stub-CLI idiom; the stamped-bash gate case is a recorded gap |
| **11C** | `doctor`, `doctor_readonly` | 1,794 / 90 | one verb; the read-only snapshot has no Go counterpart |
| **11F** | `cli_version`, `docs_drift_fixes` | 561 / 39 | the two files batch 10 left unassigned |

## Gaps the census named (port these, do not delete)

- `doctor` read-only snapshot (§3 i) and `rules-audit` read-only snapshot: **no Go counterpart**.
- The tracked **skill**-leftover variant (only the command variant is in Go).
- `mcp-pi` / `mcp-omp` check names: zero hits.
- The PATH canary (`brew`/`apt-get`): zero hits.
- The `brief-render` INFO row.
- The witness-bound `fixture-tracker` recipe id, and "no unhosted INFO when plan-build-flow is enabled".
- The stamped `stamped_gate_impl="bash"` gate case: `checks_gate_test.go:53` stamps only "go".
- `rules_audit`: tdd-flow phrase matching, the `Reproject` classification, a close fence with trailing
  text, the body-offset regression, the `enabled = false` array-form filter, and the
  `.cursor`/`.opencode` command fan-out.
- `cli_version`: `lock_state` current and stale through `--inspect`, and `status: "blocked"` for a
  min-policy apply.
- `docs_drift_fixes`: the `--` positional paths for `skills list`, `skills remove`, `recipe add` and
  `recipe init`; the dirty-tree upgrade text; the `[meta] id = "phantom"` parse; doctor help not
  claiming read-only.

## A finding to report, not silently fix

`internal/doctor/cliversion.go:88` carries its own `compareVersions`, separate from
`internal/cliercversion`'s `CompareVersions`, and AGENTS.md asks for one authoritative grader per
behaviour. The 11F worker SHALL diff the two and report; reconciling them is a product change and needs
its own decision, not a test slice.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion |
| S4 | every gap above has a Go test or a recorded decision |
| S5 | the five `PlatformGet` existence-only cases and the two conditional ones are recorded as gaps |
| S6 | `gofmt -l`, `go vet`, `go test -count=1 ./cmd/... ./internal/...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat go.mod catalog/` empty |

Also fixed in this batch: the roadmap table carried duplicate stale rows for 10 and 11
(`odd/tasks/suite-go.md:136-137`); the program doc is corrected, not left with two counts per batch.

## Log

L1 (verbatim): «Sigue con el lote 11 ahora (doctor y rules audit) y después encadena los lotes 12 a 16 sin
detenerte entre lotes: al cerrar cada uno deja el marcador MERGEADO suite-go lote N y arranca el siguiente
en el mismo turno. Detente solo ante una decisión de producto (p. ej. quitar cobertura sin reemplazo) o un
bloqueo real. Mismos criterios de merge que en los lotes anteriores. Marca final: LISTO suite-go, con la
tabla de cobertura y el tiempo de la suite antes y después.»

L2 (evidence): census measured read-only on `development` @ `e0e55fa0`, all six files read in full. The
"no Go counterpart" statements rest on name greps plus opening the nearest candidates; each slice's
worker re-verifies before deleting (S3).

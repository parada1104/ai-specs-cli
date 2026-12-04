# Encargo 12 batch 13 — tracker and plan-build

Thirteenth batch: **6 files, 3,234 Python lines, 133 cases**. Ships as 5 slices.

## Specs

- S1. The census SHALL be re-measured: 6 files, 3,234 lines, 133 cases. The roadmap's inherited 8 names no files.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test and the assertion.
- S4. A behaviour with no Go counterpart SHALL be ported.
- S5. A test whose name overstates its coverage SHALL be recorded as a gap (program S7).
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean, plus `go -C catalog/recipes/worktree-flow/gate test ./...`, and run the remaining Python suite (program S17).
- S7. `catalog/**` **non-test** assets SHALL NOT change. A Go test inside the nested gate module is allowed; if it moves an embedded digest, `bin/SHA256SUMS` is regenerated in the same PR (encargo R-c).
- S8. No dependency SHALL be added. Comments minimal and in English.

## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S2, S4, S5 | `tests/test_plan_build_flow_recipe.py` -> `internal/blackbox/planbuildflow_recipe_port_test.go` | b6d608a2 |
| T2 | S2, S3, S4, S5 | `tests/test_tracker_card_gate_hook.py` -> `internal/blackbox/trackercardgate_port_test.go` | 5a46d8d7 |
| T3 | S2, S4, S7 | `tests/test_tracker_ledger_parity.py` + corpus -> `gate/ledger/` corpus runner | 6897cf24 |
| T4 | S2, S3, S4, S5 | `test_tracker_ledger_witness` + `test_tracker_ledger_host` -> two `internal/blackbox` ports | 84185172 |
| T5 | S2, S3, S4 | `tests/test_ledger_mode_config.py` -> `internal/blackbox/ledger_mode_config_port_test.go` | e61982e6 |
| T6 | S1, S3, S6 | parent: retire the six Python sources, S17, gate, PR, merge | 88c992a4 |

## Census

| File | Lines | Cases | Class -> behaviour | Slice |
|---|---|---|---|---|
| `test_plan_build_flow_recipe.py` | 904 | 45 | `PlanBuildFlowRecipeTests` (10): `recipe add` + `sync` through the binary. `PlanBuildFlowGoldenContentTests` (35): skill, README, `recipe.toml`, CHANGELOG, docs. | 13A |
| `test_tracker_card_gate_hook.py` | 769 | 39 | `TrackerCardGateHookTests` (36): grading through the retired bash script with a stub gate. `Bash32Tests` (3): bash 3.2 parse/run. | 13B |
| `test_tracker_ledger_parity.py` | 453 | 6 | 34-file corpus -> identity + witness + evidence + mode -> verdict through the gate binary; 2 bridge rows. | 13C |
| `test_tracker_ledger_witness.py` | 352 | 13 | `sync` writes the 4-state witness; it survives a real `sync`. | 13D |
| `test_tracker_ledger_host.py` | 334 | 15 | `--root`/`--checkpoint pre-merge` direct mode, usage errors, ask with no TTY, fail-open. | 13D |
| `test_ledger_mode_config.py` | 422 | 15 | Raw hint forwarding, static contracts on `recipe.toml`/docs, no provider vocabulary in the gate. | 13E |
| **Total** | **3,234** | **133** | | |

`test_change_paths` moves to batch 14 (`_change_paths.py` helper + imports `test_bitbucket_pr_flow_recipe`).
`test_repo_topology` retires with `test_hub` in batch 16 (`test_hub.py:914` imports its fixture).
`test_trello_mcp_workflow_recipe` stays in batch 14.

## Recorded decisions

- **The bash script is a retired artifact.** `internal/sync/trackergate_test.go:37` requires that `sync` never
  materializes `ai-specs/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh`, `:81` requires that it retires
  a previously materialized copy, and both renderers assert the wrapper wires `exec "$cli" tracker-card-gate`
  and never references the script. Tests that run the script with a stub gate pin a dead mechanism (lessons
  14, 19) and are deleted naming the live Go tests (`internal/cli/trackercardgate_test.go`,
  `trackercardgate_ask_test.go`, `internal/tracker/classify_test.go`, `classify_shlex_test.go`).
- **The three `Bash32Tests`** parse and run the same dead script; deleted, recorded, because the script ships
  to nobody.
- **The tracker corpus** gets its Go reader inside the nested gate module, precedent
  `gate/ledger/testdata/worktree-ledger-corpus`, because it is driven through the gate binary and that module
  cannot import `internal/blackbox`.
- **`test_tracker_ledger_host.test_the_python_lifecycle_host_is_gone`** is vacuous (`lib/` is gone): deleted as
  vacuous-by-construction (lesson 19).

## Gaps to port (not just mechanism)

- **13B:** shell-tokenizer matrix shapes with no Go analogue (`<<<`, CRLF heredoc, vertical-tab delimiter,
  mixed line endings, unbalanced quotes, trailing backslash, comment-continuation); archive commands
  (`openspec archive`, `git mv`, `mv -t`) gated; heredoc bodies not gated; symlink-outside; `gh pr view` /
  `ls lib` ambiguous; `tracker.none` never causing a host write.
- **13D witness:** a real `sync` leaves the witness; a linked worktree shares it; `worktree-gate --ledger`
  reads it from the linked worktree; re-sync after disabling the recipe overwrites it to `unbound`; explicit
  `[[bindings]]` wins over two declarers. **13D host:** nested `--root` resolving to the git toplevel, default
  checkpoint `pre-merge`, argv beating a piped payload, `identity_unavailable` text.
- **13E:** `reconcile` mapping keys and events, `ledger_mode` help text, adapter/Tracker docs, no provider
  vocabulary across gate production `.go` files, `plan-build-gate` ships no catalog script,
  `docs/capabilities.md` strings.
- **13A:** the skill/README/brief prose has no Go reader at all; and `PlanBuildFlowRecipeTests` covers
  `recipe add` + `sync` end to end.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion |
| S4 | every gap above has a Go test or a recorded decision |
| S6 | `gofmt -l`, `go vet`, `go test ./cmd/... ./internal/...`, `go -C catalog/recipes/worktree-flow/gate test ./...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat catalog/` names only test files; `scripts/verify-cli-sums.sh` green |

## Log

L1 (verbatim): "Continua el programa suite-go desde el HANDOFF del lote 13: recupera el estado de Engram (obs
601, odd/suite-go/tasks) y de odd/tasks/suite-go.md (seccion Next batch: 13 HANDOFF) y del encargo
.git/encargos/12-suite-tests-a-go.md. Re-mide el censo antes de planificar. Encadena los lotes 13 a 16 en el
mismo turno, sin detenerte entre lotes: al cerrar cada uno deja el marcador MERGEADO suite-go lote N y arranca
el siguiente. Mismos criterios de merge que en los lotes anteriores. Detente solo ante una decision de producto
o un bloqueo real. El lote 16 saca python3 de run.sh/validate.sh y elimina lo que quede de Python. Marca final:
LISTO suite-go, con la tabla de cobertura y el tiempo de la suite antes y despues (referencia: 823 s en total
y 624 s en la fase Python). Si llegas al 50% de contexto antes de terminar, deja un handoff igual al anterior y
termina con HANDOFF suite-go lote N."

L2 (evidence): census measured on `development` @ `07c699ef`: 41 `tests/test_*.py` at depth 1, 14,228 lines,
637 `def test_`. Matches the batch-12 handoff exactly, unlike every batch since 8.

L3 (evidence): the explorer reported this batch as 2,880 lines; own measurement gives 3,234
(769 + 335 + 454 + 352 + 423 + 904). The census is a hypothesis (lesson 13).

L4 (decision): the roadmap lists batch 13 twice and names no files, so membership was decided on what each
file exercises.

L5 (decision, Robert): qodana's `sarif_new_issues.py` ports to a small Go program inside the skill
(`ai-specs/skills/qodana-pr-review/sarifnew/main.go`, run with `go run` from `qodana-pr-review.sh`), no new CLI
verb, no third-party dependency, same fixtures; the `.py` and `__pycache__` go away. It belongs to batch 14.

L6 (decision, Robert): the destination for all four batches is dedicated worktrees under `.worktrees/`, one
per slice, merged into a per-batch branch and shipped as one PR per batch.

L7 (evidence, T6 verification on `feat/suite-13` after all five slices merged): `gofmt -l` clean; `go vet
./internal/...` ok; `go test ./cmd/... ./internal/...` ok; `go -C catalog/recipes/worktree-flow/gate test
./...` ok; S17 `python3 -m unittest discover -s tests -p 'test_*.py'` ok, 506 tests, 1 skip (636 before the
retirement); root `go test .` ok, which pins `bin/SHA256SUMS` against the embedded assets. `git diff --stat
development -- catalog/` names 34 corpus JSON copies and one Go test file, nothing else: S7 holds.

L8 (gap, S5): `test_plan_build_flow_recipe.test_readme_and_catalog_pin_recipe_1_8_0` called its CHANGELOG
slice "unreleased", but it spans most of the file. The Go port pins the `## [0.21.0]` split the file
supports and asserts the heading exists, which the Python version did not. Recorded as a name that overstated
its coverage, not as coverage.

L9 (gap, S5): `test_tracker_card_gate_hook` glob and `..` relpath shapes are not ported: they pinned the
retired bash script's own path handling. The live classifier's path handling is carried by
`internal/cli/TestTrackerCardGateGradesProductPathsOutsideTheOldFolderList`. Recorded as a gap in the live
classifier's coverage.

L10 (gap, S5): `test_tracker_ledger_witness.test_witness_survives_resolved_config_temp_deletion` is retired
because `RESOLVED_CONFIG_TEMP` and the `EXIT` trap belong to the retired shell host and its final assertion
held for any input. Its bound and `recipe_id` assertions are carried by `TestTrackerLedgerWitnessBoundNamesTheResolvedRecipe`.

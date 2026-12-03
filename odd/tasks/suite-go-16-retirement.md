# Encargo 12 batch 16 — goldens, parity and the Python retirement

Sixteenth and last batch: the remaining CLI test modules port to Go and `python3` leaves the harness.

Scope decided by Robert (L1): `tests/run.sh` and `tests/validate.sh` become Go and shell only, and the
Python CLI test suite reaches zero. `tests/evals/` and the `internal/*/testdata/*_ref.py` oracles are
NOT touched: they are a later change if Robert asks for it, and the final report records that they
remain pending his decision.

## Specs

- S1. The census SHALL be re-measured on the merged `development` tree: 9 CLI test modules plus `tests/parity/test_harness_normalizations.py`, 124 cases. The roadmap's inherited 9 names no files.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test and the assertion.
- S4. A behaviour with no Go counterpart SHALL be ported through the process boundary; interactive coverage stays PTY-driven (S13-S15).
- S5. A case that is vacuous by construction SHALL be recorded as a gap, never counted as coverage.
- S6. Frozen parity goldens SHALL NOT be re-captured from the live binary (lesson 3). A delta is a finding: it is fixed in the code or justified per fixture, never re-baselined.
- S7. `tests/run.sh` SHALL have no `python3` phase and `tests/validate.sh` SHALL have no `python-compile` phase when this batch closes.
- S8. `catalog/skills/testing-foundation/SKILL.md` and its `ai-specs/skills` twin still describe `python3` in the suite and must say the truth; because `catalog/` is embedded, `bin/SHA256SUMS` is regenerated in the same commit with go1.24.13.
- S9. `tests/evals/` and `internal/**/testdata/*_ref.py` SHALL NOT change in this batch.
- S10. No dependency SHALL be added. Comments minimal and in English.

## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S2, S3, S4 | `hub` + `repo_topology` + `u2d_native_route_guard` -> two `internal/blackbox` ports | pending |
| T2 | S2, S4, S6 | `parity_harness` + `parity/test_harness_normalizations` -> a Go parity runner over the 70 frozen goldens | pending |
| T3 | S2, S3, S4 | `behavior_goldens` + `recipe_remove` -> two `internal/blackbox` ports | pending |
| T4 | S1, S5, S7, S8, S9 | parent: drop both Python phases, retire the helper modules, fix the docs, regenerate `bin/SHA256SUMS`, final timings | pending |

## Census to re-measure

`test_hub` (32 cases, 961 lines, 13 of them PTY), `test_parity_harness` (39, 528),
`test_eval_runner_primitives` (36, 485), `test_recipe_remove` (4, 205), `test_eval_assisted_configure_live`
(4, 57), `test_eval_hook_wiring` (2, 51), `test_repo_topology` (2, 139), `test_u2d_native_route_guard`
(2, 72), `test_behavior_goldens` (1, 34), `tests/parity/test_harness_normalizations.py` (2, 50).

## The eval tests leave `run.sh`, they are not retired

`test_eval_assisted_configure_live`, `test_eval_hook_wiring` and `test_eval_runner_primitives` test the
eval harness's own Python primitives (`tests/evals/lib/harness.py`). The evals stay Python by Robert's
decision, so their tests stay Python and stay with them: they leave `tests/run.sh` and are run by the
eval harness's own command, documented in `tests/evals/`'s README and in `docs/scenario-tests.md`.
`tests/evals/` itself is not modified (S9); the documenting sentence goes where the suite is described.

## Recorded decisions

- **The parity goldens stay frozen.** 35 fixtures in two gate modes plus one behavior golden. The Go
  runner reads them as-is; a delta is reported as a finding and either fixed in the code or justified
  per fixture. Re-capturing is forbidden (lesson 3), so the runner gets no `-update` flag.
- **`_go_cli`, `_blackbox` and `gate_cli` retire only when their last importer goes.** After T1-T3 the
  only remaining importers are the eval modules, so the helpers that the evals do not use are deleted
  and the ones they do use are left with the evals.
- **`--self-test` and the legacy-vs-legacy harness cases retire with the Python harness.** The Go
  runner keeps the comparator's negative controls: a comparator that cannot report a delta is not a
  comparator (S5 of the program).
- **`test_u2d_native_route_guard`** only lists Python modules and filters on `is_file`; it retires with
  the last module it names rather than being ported.
- **`test_blackbox_target`** already retired in batch 14 (it loaded another module by name).

## Gaps the census named (port these)

- **hub:** process-boundary non-TTY status on a real `init`ed project (exit 0, "N OK / 0 ERROR", a WARN
  with no agents); a hand-written manifest exiting 1; the four topology lines through real `init`+`sync`;
  the agents picker opening and Ctrl-C aborting with no traceback; the remove-picker filtering plus the
  manifest edit through a PTY; the mixed-status picker excluding the errored recipe; confirm-yes opening
  "Project name:".
- **parity:** the whole runner — 35 fixture setups, the normalizers that still apply, the tree snapshot,
  a gate-present mode that builds the nested module and sets `WORKTREE_GATE_BIN`, and the
  verb-to-fixture completeness registry. The normalizers that existed only for the Python harness
  (mock-patched corpus, vendor clone) retire with it.
- **behavior goldens:** one whole-tree golden for `sync` with plan-build-flow in openspec mode. It
  embeds whole bundled-command bodies, which is why it went stale before; the Go test must fail loudly
  on drift rather than be re-captured.
- **recipe_remove:** `test_remove_tolerates_already_invalid_manifest` is the only gap; Go has it only
  in-process (`internal/config/writes_differential_test.go:241`). The other three are carried by
  `internal/cli/TestRecipeRemoveDifferentialAgainstShell` and its locked fixtures.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts on the merged tree |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion |
| S4 | every gap above has a process-boundary Go test or a recorded decision |
| S6 | no `-update` flag exists; every golden delta is listed with its verdict |
| S7 | `grep -c python3 tests/run.sh tests/validate.sh` is 0 |
| S8 | `scripts/verify-cli-sums.sh` green and `git diff --stat catalog/` names the SKILL.md plus `bin/SHA256SUMS` |
| S9 | `git diff --stat tests/evals/ 'internal/**/testdata/*_ref.py'` empty |

## Log

L1 (verbatim): «Robert aún no responde. Haz ahora la parte común a las tres opciones, que es la primera:
run.sh y validate.sh solo con Go y shell, y la suite de tests Python a cero. No toques tests/evals/ ni los
*_ref.py de testdata: eso queda para un change posterior si Robert lo pide. Cierra el lote 16 y el
programa con LISTO suite-go, y anota en el informe final que el alcance extra (evals y oráculos _ref.py)
sigue pendiente de su decisión.»

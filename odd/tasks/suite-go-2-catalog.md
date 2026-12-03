# Encargo 12 batch 2 — catalog and contract reads (category c)

Second batch of the Python-to-Go suite port. It takes the census **category c**: tests that read
the shipped catalog, the docs and the contracts instead of driving the CLI. It is stacked on
batch 1 because it adds to `internal/blackbox`, the harness that batch 1 landed.

## Specs

- S1. Every assertion of a ported contract test SHALL survive as an exact string, substring or
  absence check; no assertion may be relaxed to make the port pass.
- S2. The Go port SHALL NOT normalize paths or output.
- S3. A ported test SHALL NOT depend on a fixture that exists only to serve the Python harness
  when the same layout can be built inline.
- S4. A test already fully pinned by an existing Go test SHALL be reported as a duplicate with the
  Go test named, never ported silently.
- S5. The batch SHALL leave `go test ./internal/blackbox/` green and `gofmt -l` / `go vet` clean.
- S6. The Python sources SHALL be retired in the same commit that replaces them, once the port is
  verified assertion by assertion.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S5 | Port `recipes_catalog` and `capability_baseline` | worker | one |
| T2 | S1, S2, S3, S5 | Port `manifest_contract_docs` and `context_precedence_skill` | worker | one |
| T3 | S4, S6, S11 | Verify, retire the four Python files, grade locally, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 64 Go tests for 64 Python `def test_` lines: 37 + 13 + 11 + 3 |
| S2 | `grep -n 'normalize\|ReplaceAll.*<TEMP>' internal/blackbox/*_test.go` returns nothing |
| S3 | `context_precedence_skill_test.go` builds its workspace inline |
| S4 | Duplicate audit recorded in L4 below |
| S5 | `gofmt -l internal/blackbox && go vet ./internal/blackbox/ && go test -count=1 ./internal/blackbox/` |
| S6 | `git show --stat` lists the four deletions beside the four new test files |

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/12-suite-tests-a-go.md (pasar la suite de tests de Python a Go, por lotes). Nota de orden: el PR #689 (limpieza de odd/ y openspec/) se está mergeando ahora en otra sesión; haz primero el inventario y el plan, y crea tu worktree desde origin/development solo cuando #689 ya esté en development (git log origin/development | grep '#689'). Cierra cada lote con LOTE LISTO suite-go <n> y al final LISTO suite-go.»

L2 (evidence): this batch stacks on `feat/suite-go-1-harness` (PR #691) rather than forking from
`development`, because the tests it adds need `internal/blackbox`, which batch 1 introduces. The
PR targets `feat/suite-go-1-harness` and is retargeted to `development` once #691 merges.

L3 (evidence): 64 Go tests replace 4 Python files. `grep -c 'def test_'` on the sources reads 37
(`recipes_catalog`), 13 (`capability_baseline`), 11 (`manifest_contract_docs`) and 3
(`context_precedence_skill`), and the package holds 88 tests once they land (24 from batch 1 plus
64 here). `go test -count=1 ./internal/blackbox/` is green in 4.6s.

L4 (evidence): no duplicate found. The ports were checked against
`internal/gates/docs_contract_test.go`, `internal/sync/gate_provenance_docs_test.go` and the whole
`internal/blackbox` package; none of them assert these catalog-doc, README, baseline or Jinna
contracts. `tests/test_playwright_ui_flow_recipes.py:411` mentions `test_recipes_catalog`, but it
is a method named `test_recipes_catalog_documents_both`, not a dependency on the retired file.

L5 (decision): two of the ports are deliberately **stricter** than the Python, in ways that cannot
change today's result. The "At a glance" helper fails on a missing heading where Python sliced
silently at -1, and `providedPairs` fails on a missing `[provides]` array where Python returned an
empty set. Both are recorded rather than relaxed, because a silently-empty set is exactly the kind
of false green this migration is meant to remove.

L6 (decision): `tests/fixtures/sync-workspace` stays. The `context_precedence_skill` port builds its
workspace inline, but `test_false_success_fixes.py` and `test_sync_pipeline.py` (batch 4) still
read the fixture, so it is not orphaned yet.

L7 (note): the absence of a TOML parser in this package is a known limitation. The module has no
third-party dependencies and the black-box package may not import internal parsers, so TOML reads
use narrow regex and section helpers. They are exact for the current layout and fail red, not
green, if a file is reformatted.

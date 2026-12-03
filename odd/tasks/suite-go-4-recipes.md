# Encargo 12 batch 4 — `recipe add` and `recipe configure`

Fourth batch of the Python-to-Go suite port, cut from `development` after batches 1-3 merged.
It takes the two recipe verbs that mutate the manifest and the reconcile config.

## Specs

- S1. Every assertion of a ported test SHALL survive; none may be relaxed to make the port pass.
- S2. Where the Python asserted a parsed TOML value and this package has no TOML parser, the Go
  test SHALL assert the exact emitted text, which is stricter, and SHALL say so in a comment.
- S3. A test whose assertions are fully contained in another SHALL still be ported while it
  exists in the Python source, and the containment SHALL be recorded.
- S4. A test already fully pinned by an existing Go test SHALL be reported with the Go test named.
- S5. The batch SHALL leave `go test ./internal/blackbox/` green and `gofmt -l` / `go vet` clean.
- S6. The Python sources SHALL be retired in the same commit that replaces them, once verified.
- S7. A test whose name claims coverage it never had SHALL be recorded as a known gap, not counted
  as coverage.

## Census of this batch

| Python file | `def test_` | Unique names | Go tests |
|---|---|---|---|
| `test_recipe_add.py` | 24 | 24 | 24 |
| `test_recipe_configure.py` | 24 | 24 | 24 |

No shadowing, no byte-identical bodies, no dropped assertions. The package reaches 176 tests.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S5 | Port `recipe_add` | worker | one |
| T2 | S1, S2, S5 | Port `recipe_configure` | worker | one |
| T3 | S3, S4, S6, S7, S11 | Verify, retire the two Python files, record the TTY gap, grade, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 48 Go tests for 48 Python cases |
| S2 | `grep -n 'exact\|stronger' internal/blackbox/recipe_add_test.go internal/blackbox/recipe_configure_test.go` |
| S3 | Containment pairs recorded in L4 below |
| S4 | Duplicate audit recorded in L4 below |
| S5 | `gofmt -l internal/blackbox && go vet ./internal/blackbox/ && go test -count=1 ./internal/blackbox/` |
| S6 | `git show --stat` lists the two deletions beside the two new test files |
| S7 | TTY gap recorded in L5 below |

## Log

L1 (verbatim): «Robert dio permiso vigente para terminar la migración: mergea #693 (head congelado b647a409) y, de aquí en adelante, cada lote que cumpla TODO este criterio, sin pedir ok por lote: (1) head congelado y PR OPEN/MERGEABLE; (2) go test ./cmd/... ./internal/... verde con exit code real; (3) pr-gate reproducido en local con el evaluador compilado desde la base → OK; (4) mapa de cobertura del lote (test Python → test Go) en el PR; (5) merge commit sin squash; (6) tras cada merge, verificación por ÁRBOL de development y luego rebase --onto del lote siguiente si estaba apilado. Si un lote no cumple algo, o aparece una decisión de producto (p. ej. retirar cobertura sin reemplazo), detente y repórtalo. Cierra cada lote con 'MERGEADO suite-go lote <n>' y al final 'LISTO suite-go' con tabla de cobertura y tiempos antes/después. Sigue de corrido.»

L2 (evidence): the branch was cut from `development` at `572baddb`. The `post-merge` hook of
`worktree-flow` deletes the worktree of a merged batch, so the batch-3 worktree was already gone
when this one started; this batch lives in `.worktrees/suite-go-4`.

L3 (evidence): 48 Go tests replace 2 Python files (1,061 Python lines), 24 each, matching
`def test_` and unique-name counts exactly. `go test -count=1 ./internal/blackbox/` is green in
7.8s with 176 tests.

L4 (evidence): no duplicate to skip, and no existing Go test fully covers any of these.
`internal/config/writes_test.go` and `internal/cli/recipe_test.go` cover the writer and the verb at
unit level, never across the process boundary, so they pin no exit code and no stderr text. Two
pairs are *contained* rather than duplicated — `MCPEnvNonTTYGate` inside `MCPEnvDepsGate`, and
`ReportsInstallGuidanceWhenDepGateUnresolved` containing `RoutesCLIDepsThroughDepGate` — and both
members of each pair are ported while they exist in the Python source (S3).

L5 (known gap, recorded not counted): six of the 24 `recipe_add` tests are named `tty_*` but assert
only the NON-TTY behaviour, because the Python harness ran the CLI without a terminal. The
interactive dependency-gate paths were never covered by those tests, and this port does not cover
them either. They are ported as non-TTY tests with the same names so the retirement stays faithful,
and they are not counted as interactive coverage.

L6 (evidence): three assertions needed the exact manifest text because no TOML parser exists in this
package. For `ApplyRoutesRepoTopologyToProjectField` the first guess was wrong and the failing run
supplied the real text: the writer inserts `repo_topology = "monorepo-apps"` after the blank line,
so no blank line precedes `[recipes.worktree-flow]`. That layout quirk is now pinned deliberately:
a writer change will fail the test, which is the point.

L7 (note): a `tracker-card-gate needs-item at apply-start` advisory fires for each new branch. The
card is `6b10e22d5ca2e969b6fda166` on the Roadmap board, linked once for the program; the advisory is
advisory and does not gate the work.

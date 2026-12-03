# Encargo 12 batch 1 — Go black-box harness and the first ports

Foundation batch of the Python-to-Go suite port. It lands the shared harness every later
batch builds on, plus the first tests ported onto it. Program context and the full census
live in `odd/tasks/suite-go.md`.

## Specs

- S1. A Go black-box harness SHALL compile `cmd/ai-specs` once per package in `TestMain` and
  SHALL hand tests temp directories resolved through `filepath.EvalSymlinks`, so ported tests
  assert exact stdout and stderr without normalizing paths.
- S2. A ported test SHALL preserve every assertion of its Python source: exit code, exact
  stdout, exact stderr, file contents, and absence checks.
- S3. No Python test in this batch SHALL be deleted as a duplicate unless the cited Go test is
  shown to cover every assertion the Python file makes.
- S4. The batch SHALL leave `go test ./internal/blackbox/` green, and `go build ./...` plus
  `go vet ./...` clean.
- S5. The harness SHALL keep the CLI invocation hermetic: an isolated install root, a private
  `TMPDIR`, closed stdin, and no inherited environment beyond `PATH`.
- S6. A command sequence SHALL be able to pin one install root, because state one command
  writes to the cache is invisible to the next under a freshly built root.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S5, S6 | Harness: `TestMain` build-once, `TempDir`, `IsolatedHome`, `PopulateCatalog`, `Run`/`RunWith`, cache key | inline | one |
| T2 | S2, S3 | Port the batch-1 tests onto the harness | worker | one |
| T3 | S4, S11 | Grade locally and open PR 1 | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test -count=1 ./internal/blackbox/` |
| S2 | Per-test assertion table in `odd/tasks/suite-go.md` § Coverage |
| S3 | Deletion audit recorded in L5 of `odd/tasks/suite-go.md` |
| S4 | `go build ./... && go vet ./... && go test -count=1 ./internal/blackbox/` |
| S5 | `grep -n 'AI_SPECS_NO_NETWORK\|LC_ALL' internal/blackbox/harness_test.go` |
| S6 | `Options{Home: ...}` used by the sequence tests |

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/12-suite-tests-a-go.md (pasar la suite de tests de Python a Go, por lotes). Nota de orden: el PR #689 (limpieza de odd/ y openspec/) se está mergeando ahora en otra sesión; haz primero el inventario y el plan, y crea tu worktree desde origin/development solo cuando #689 ya esté en development (git log origin/development | grep '#689'). Cierra cada lote con LOTE LISTO suite-go <n> y al final LISTO suite-go.»

L2 (evidence): `git log origin/development | grep '#689'` reads `2e80ffea Merge pull request #689`. The
worktree was cut from `origin/development` only after that check, as ordered.

L3 (decision): batch 1 was re-scoped. The census put 13 files (1,988 Python lines) in it, which
is too large to review in one PR, so the batch keeps the harness plus the smallest ports and the
remaining files move to batch 2 (recipes: `recipe_list`, `recipe_remove`) and batch 4 (sync:
`gitignore_root_refresh`, `sync_write_containment`, `sync_env_scaffold`, `envrc_scaffold`).
The roadmap in `odd/tasks/suite-go.md` records the move.

L4 (evidence): the harness asserts exact strings, so the port needs no `normalize_output`
equivalent. `TestSyncWarnsForUntrackedRecipeCommand` compares `synced.Stderr` against
`"warning: " + notice + "\n"` byte for byte, which the Python harness could not do on macOS
because it compared an unresolved `TMPDIR` against the `/private`-prefixed path the CLI
reports.

L5 (evidence): the batch contains no deletable duplicate. `test_brief_render_policy.py` reads as
one, but its own docstring records that `internal/sync/briefpolicy_test.go` already pins the
verdict matrix and that what remains in Python is the doctor-level contract
(`brief-fragments-unused`), which no Go test observes. `test_sync_stamps.py` asserts the
reconciliation notice text on stderr and its exact-once count, which the cited
`TestStampReconcileDefaultsKeepsExplicitUserValue` does not. Both are ported, not deleted.

L6 (evidence): 24 Go tests replace the 7 Python files (654 Python lines).
`go test -count=1 ./internal/blackbox/` green in 4.4s; `go test -count=1 ./cmd/... ./internal/...`
green in 1m42s; `go build ./...`, `go vet ./...` and `gofmt -l` clean.
`ai-specs changes finish --root .` reads `premerge-guardian: OK`. The local `pr-gate`
reproduction, with the evaluator built from the base branch so the candidate is not graded by
its own rules (`gates premerge --root <worktree> --change suite-go-1-harness --base 2e80ffea`),
reads `premerge-guardian: OK (change suite-go-1-harness)`.

L7 (decision): the branch-scope hook reported `98607 authored changed lines in 69 commits`
because it measures against `origin/main`. That is the whole of `development`'s history, not this
batch: the work unit is one commit, 1,302 insertions and 734 deletions.

L8 (evidence): PR #691 opened against `development`, not merged, as ordered.

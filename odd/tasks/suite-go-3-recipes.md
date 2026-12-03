# Encargo 12 batch 3 — recipe lifecycle (config write, init, entrypoint parity)

Third batch of the Python-to-Go suite port, rebuilt on `development` after batches 1 and 2 merged.
It takes the recipe command surface: the config writer, `recipe init`, and the parity contract
that says every recipe entrypoint agrees on the same lifecycle.

## Specs

- S1. Every assertion of a ported test SHALL survive; none may be relaxed to make the port pass.
- S2. Where the Python asserted a parsed TOML value and this package has no TOML parser, the Go
  test SHALL assert the exact emitted text, which is stronger, and SHALL say so in a comment.
- S3. A Python test that is byte-identical to another SHALL be reported and covered once, never
  ported twice in silence and never dropped.
- S4. A test already fully pinned by an existing Go test SHALL be reported with the Go test named.
- S5. The batch SHALL leave `go test ./internal/blackbox/` green and `gofmt -l` / `go vet` clean.
- S6. The Python sources SHALL be retired in the same commit that replaces them, once verified.

## Census of this batch

| Python file | `def test_` | Unique names | Go top-level tests |
|---|---|---|---|
| `test_recipe_config_write.py` | 20 | 20 | 20 |
| `test_recipe_init.py` | 16 | 15 | 14 |
| `test_recipe_entrypoint_parity.py` | 11 | 11 | 6 (1 parent + 6 subtests, 5 plain) |

The two reductions are accounted for, not lost:

- `test_recipe_init.py` defines `test_init_ignores_project_local_catalog_in_favor_of_cli_catalog`
  **twice** with identical bodies, so one of the 16 never runs; and
  `test_trello_recipe_init_uses_cli_catalog_when_project_has_no_local_catalog` has a `_v2` twin
  with a byte-identical body. One Go test covers each pair.
- `test_recipe_entrypoint_parity.py`'s lifecycle class needs one shared 11-command setup, so it
  becomes one Go test with six subtests, mirroring the Python `setUpClass`.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S5 | Port `recipe_config_write` | worker | one |
| T2 | S1, S2, S3, S5 | Port `recipe_init` and `recipe_entrypoint_parity` | worker | one |
| T3 | S4, S6, S11 | Verify, retire the three Python files, grade locally, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 40 Go tests for 47 Python cases, all accounted for in the census table above |
| S2 | `grep -n 'exact\|identical\|stronger' internal/blackbox/recipe_config_write_test.go` |
| S3 | Duplicate pairs recorded in L4 below |
| S4 | Duplicate audit recorded in L5 below |
| S5 | `gofmt -l internal/blackbox && go vet ./internal/blackbox/ && go test -count=1 ./internal/blackbox/` |
| S6 | `git show --stat` lists the three deletions beside the three new test files |

## Log

L1 (verbatim): «Robert autorizó mergear los lotes 1 y 2. Heads congelados: #691=c9327c33 (base development), #692=8089c70e (base feat/suite-go-1-harness). Orden: (1) re-gradúa #691 en local con el evaluador desde la base y mergéalo (merge commit, sin squash) solo si el head sigue igual y MERGEABLE. NO borres todavía la rama feat/suite-go-1-harness. (2) Retargetea #692 a development; comprueba que su diff contra development sea SOLO el contenido del lote 2 (sin reintroducir ni revertir nada del lote 1: aplica la lección de #684/#685, compara árbol, no estado de GitHub). Re-gradúa en local y mergéalo. (3) Recién entonces borra las ramas de ambos lotes. Post-merge: development ff-only, go test completo, árbol verificado. Marcador: MERGEADO suite-go lotes 1-2. Sigue después con el lote 3 sobre development.»

L2 (evidence): batches 1 and 2 merged as #691 → `7b020a88` and #692 → `0b3b3d9c`, both with merge
commits, heads unchanged from the frozen values at merge time (`--match-head-commit`).
`development` verified ff-only and clean, `go test -count=1 ./cmd/... ./internal/...` exit 0, and
the merged tree checked by `git cat-file`: 14 `internal/blackbox` files present, all 11 retired
Python files absent, 88 black-box tests green.

L3 (evidence): the #692 tree check was done the way the #684/#685 incident requires. Instead of
trusting GitHub's `MERGEABLE`, `git diff origin/development 8089c70e` was inspected: it lists only
the four batch-2 test files (all added), the batch-2 plan, and the four batch-2 Python deletions.
`internal/blackbox/` shows `A` for four paths and no `M` or `D`, so batch 2 neither reverts nor
reintroduces anything from batch 1.

L4 (evidence): this batch is the first built directly on `development` rather than stacked. After
the rebase the branch is a single commit, and `go test -count=1 ./internal/blackbox/` is green with
128 tests (88 from batches 1-2 plus 40 here).

L5 (evidence): the exact-duplicate pairs inside `test_recipe_init.py` were confirmed by reading the
file, not by trusting the porting report: lines 186-206 and 219-239 are the same test under two
names, and lines 208-218 and 241-251 are the same name defined twice. `unitest` runs one of each;
the Go port covers each pair once and comments why.

L6 (decision): `internal/config/recipeconfig_test.go:297 TestUpdateRecipeConfig` exercises the config
writer function directly, including its multiline refusal. That is not a blind duplicate of the
black-box port: the unit test never crosses the process boundary, so it pins no exit code, no
stderr text and no byte-identical-manifest guarantee. Both are kept, for the same reason batches 1
and 2 kept their near-duplicates.

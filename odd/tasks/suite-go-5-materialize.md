# Encargo 12 batch 5 — `recipe_materialize` (72 cases)

Fifth batch of the Python-to-Go suite port, cut from `development` after batches 1-4 merged. It is
the largest single file in the suite: 1,430 Python lines, 72 cases across 8 classes. It was split
across three disjoint Go files and three workers.

## Specs

- S1. Every assertion of a ported test SHALL survive; none may be relaxed to make the port pass.
- S2. Where the Python asserted a parsed TOML value and this package has no TOML parser, the Go
  test SHALL assert the exact emitted text, which is stricter, and SHALL say so in a comment.
- S3. Two Python cases with byte-identical bodies SHALL both be ported, and the fact SHALL be
  recorded; a migration PR does not silently strengthen a weak test.
- S4. A test already fully pinned by an existing Go test SHALL be reported with the Go test named.
- S5. The batch SHALL leave `go test ./internal/blackbox/` green and `gofmt -l` / `go vet` clean.
- S6. The Python source SHALL be retired in the same commit that replaces it, once verified.
- S7. A test whose name claims coverage it does not have SHALL be recorded as a known gap, not
  counted as coverage gained.
- S8. A worker helper SHALL NOT write through a catalog symlink into the repository's own
  `catalog/`; test seeding stays inside the isolated temp home.

## Census of this batch

| Class | Cases | Go file |
|---|---|---|
| `RecipeMaterializeTests` (materialization core) | 17 | `recipe_materialize_core_test.go` |
| `RecipeMaterializeTests` (bindings, merge-config, hooks, presets) | 25 | `recipe_materialize_config_test.go` |
| `RecipeMaterializeTests` (validation, regex, shortlink, trello) | 11 | `recipe_materialize_snapshot_test.go` |
| `ResolvedConfigContextTests` | 5 | `recipe_materialize_snapshot_test.go` |
| `RuntimeHookMaterializeTests` | 3 | `recipe_materialize_snapshot_test.go` |
| `FragmentsToJsonTests` | 5 | `recipe_materialize_snapshot_test.go` |
| `BriefFragmentsMaterializeIntegrationTests` | 3 | `recipe_materialize_snapshot_test.go` |
| `StaleCleanupOverrideTests` | 2 | `recipe_materialize_snapshot_test.go` |
| `NativeBinaryGuardTests` | 1 | `recipe_materialize_snapshot_test.go` |
| **Total** | **72** | 72 Go tests |

`def test_` reads 72, unique names read 72, Go tests read 72. The package reaches 248 tests.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S5 | Port the 17 materialization-core cases | worker | one |
| T2 | S1, S2, S5 | Port the 25 bindings/hooks cases | worker | one |
| T3 | S1, S2, S5, S8 | Port the remaining 30 cases across six classes | worker | one |
| T4 | S3, S4, S6, S7, S11 | Verify, retire the Python file, record the gaps, grade, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 72 Go tests for 72 Python cases |
| S2 | `grep -n 'exact\|no TOML parser' internal/blackbox/recipe_materialize_snapshot_test.go` |
| S3 | Gaps recorded in L5 and L6 below |
| S4 | Duplicate audit recorded in L4 below |
| S5 | `gofmt -l internal/blackbox && go vet ./internal/blackbox/ && go test -count=1 ./internal/blackbox/` |
| S6 | `git show --stat` lists the deletion beside the three new files |
| S7 | L5 and L6 below |
| S8 | `git status --short catalog/` is empty after the suite runs |

## Log

L1 (verbatim): «Robert dio permiso vigente para terminar la migración… Cierra cada lote con 'MERGEADO suite-go lote <n>' y al final 'LISTO suite-go' con tabla de cobertura y tiempos antes/después. Sigue de corrido.»

L2 (decision): the file was split across three Go files and three workers by **named class group**,
not by halves, so that coverage could be checked case by case: `core` 17, `config` 25, `snapshot`
30. Each worker got an explicit list of Python test names and was forbidden from porting the
others'. The three files compile together and the counts sum to exactly 72.

L3 (evidence): after all three landed, `go test -list` reports 72 `TestMaterialize*` tests,
`def test_` reports 72 and unique names report 72. The whole package is green at 248 tests, in 34.8s.
That is a five-fold jump from the 7s the package took before this batch: the materialization tests
run a full `sync` against a materialized catalog, and they will dominate the "after" timing.

L4 (evidence): no duplicate skipped and no pre-covered case. `internal/sync/materialize*_test.go`
exercises the materializer in-process; these cases cross the process boundary and pin exit codes,
stdout text and the on-disk layout, so they are complementary rather than redundant.

L5 (known gap, recorded not counted): `test_regex_validation_missing_validation_dict` and
`test_regex_validation_empty_pattern` have **byte-identical bodies** (only their comments differ),
and both pass a `None` pattern to the fixture. The "empty pattern" case therefore never emits
`regex = ""` and does not test the empty-pattern path its name claims. Both are ported, because the
Python source contains both, but the second is not counted as empty-pattern coverage. Strengthening
it would need an explicit `[config.board_id.validation]` with `regex = ""`, which is a behavioural
improvement, not a migration; it is listed as a follow-up instead of smuggled into this PR.

L6 (known gap, carried from batch 4): the interactive TTY paths remain uncovered. Several
`recipe_add` tests are named `tty_*` but assert only non-TTY behaviour, and nothing in this batch
changes that.

L7 (evidence): the `snapshot` worker needed the catalog materialized to seed a recipe, and
`PopulateCatalog` would have written **through** the per-recipe symlink into the repository's own
`catalog/recipes/`. It removes the symlink before writing and materializes an unused anchor recipe
inside the temp home (S8). `git status --short catalog/` is empty after the full suite, which is the
check that this held.

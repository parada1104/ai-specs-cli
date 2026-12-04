# Encargo 14 A — Python oracles and dead references

Change A of encargo 14. Goal: no Go test depends on `python3`, and no Go test can read green without
measuring anything.

## Specs

- S1. The skip census SHALL be re-measured: **9 test functions**, not the inherited 6 (`internal/toml` 3, `internal/target` 2, the gate's tokenizer 1 and identity 1, `internal/sync` materialize and vendor-skill 2).
- S2. A differential test that needs a Python oracle SHALL compare against a versioned golden instead, generated once from the Python version present when the golden was captured, and SHALL fail when the golden is missing — never skip.
- S3. A test that only asserts `python3` is not spawned SHALL make the stub fail (`exit 127`) instead of skipping, so it measures the same thing with no interpreter.
- S4. A test that cannot measure anything SHALL be deleted naming the Go test that carries the behaviour.
- S5. The 22 `internal/**/testdata/*_ref.py` and the 2 `deps/testdata` drivers SHALL be deleted. MEASURED: nothing executes them, they cannot run (`lib/_internal` is empty), and every one already has a frozen `*_golden.json`. No golden is regenerated and none is re-captured from the Go binary.
- S6. `openspec/` residue that a Go test reads SHALL move into `internal/blackbox/testdata/` and the tests SHALL drop their `openspec/` fallback.
- S7. Obsolete comments naming deleted Python modules SHALL be corrected.
- S8. `tests/run.sh`, `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` SHALL be green with real exit codes.
- S9. No dependency SHALL be added. `tests/evals/` and its three modules SHALL NOT change.
- S10. `catalog/` is an embedded-asset root whose guardian demands `bin/SHA256SUMS` for ANY file under it, but `go:embed` structurally excludes nested Go modules (`assets.go`), so the two gate-module tests can never reach the binary. The guardian SHALL learn that carve-out, with RED tests, instead of the batch workaround that moved a corpus out of the module.

## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S1, S2 | `internal/toml` (3 oracles) + `internal/target` (2 oracles) -> versioned goldens that fail when missing | pending |
| T2 | S3, S4, S10 | gate-module oracle tests + the `internal/sync` non-spawn pair + the guardian carve-out | pending |
| T3 | S5, S7 | delete the 24 dead oracle drivers, correct the obsolete comments and docs | pending |
| T4 | S6 | move the two `openspec/` files into `internal/blackbox/testdata/` and drop the fallbacks | pending |
| T5 | S8, S9 | parent: archive the change, full suite, gate, PR, merge | pending |

## Measured facts the plan depends on

- The nine skip sites: `internal/toml/toml_test.go:82,288,369`, `internal/target/repr_test.go:41,75`,
  `catalog/recipes/worktree-flow/gate/runner/tokenize_diff_test.go:30`,
  `catalog/recipes/worktree-flow/gate/ledger/identity_test.go:336`,
  `internal/sync/syncagent_materialize_test.go:38`, `internal/sync/vendorskills_test.go:472`.
- `identity_test.go:336` can never measure anything: `tests/_change_paths.py` is gone, so it skips even
  with `python3` installed. `internal/tracker`'s `TestChangeDirResolutionOrder` carries the resolver.
- `tokenize_diff_test.go:30` covers one input already covered by
  `TestSplitPOSIXRepresentativePythonParity`.
- `internal/sync`'s two tests exist to prove no `python3` is spawned; a failing stub proves it without
  an interpreter, as `internal/sync/spine_test.go:809-835` already does.
- Nothing execs a `*_ref.py`: every hit in `*_test.go` is a comment. Each has a `*_golden.json`
  (`"python": "3.14.7"` provenance), so S5 needs deletions only.

## Recorded deviation

The encargo asked to freeze what the 22 `*_ref.py` compute and then delete them. Measured: they cannot
run (their `lib/_internal` targets are gone) and their frozen goldens already exist, so there is nothing
to freeze. Deleting them and correcting the comments satisfies the objective; regenerating would mean
capturing from the Go binary, which lesson 3 forbids.

## Verification

| Spec | Check |
|------|-------|
| S1 | `grep -n python3` over every `*_test.go` names no skip once the change lands |
| S2 | deleting a frozen golden makes its test fail; ONE mutation check per package |
| S3 | the `internal/sync` pair passes with a 127 stub and no `python3` on PATH |
| S4 | every deletion names its carrier |
| S5 | `find . -name '*_ref.py'` is empty; no golden regenerated (`git status` on the goldens) |
| S6 | `git grep openspec/ -- '*_test.go'` finds no read of the real tree |
| S10 | a guardian test proves a nested-module file under `catalog/` needs no sums while a real asset does |
| S8 | `./tests/run.sh` green, `go test`, `gofmt -l`, `go vet` |

## Log

L1 (verbatim): «Nuevo encargo, autorizado por Robert: lee .git/encargos/14-post-suite-go.md y ejecútalo
completo (dos changes en secuencia, A y luego B, con merge autorizado si cumplen los criterios). Marcador
final: LISTO post-suite-go.»

L2 (evidence): the census is 9, not 6 (lesson 13 again), and the 22 oracle drivers are already dead with
their goldens in place, so no capture is needed.

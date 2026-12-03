# Encargo 12 batch 7 — `test_init_tui` on the Go PTY harness

Seventh batch and the second of the interactive layer. It ports the wizard's test file, which is the
one Robert named explicitly as untouchable: it must not be retired and must not be converted to
non-TTY tests.

## Specs

- S1. Every interactive case SHALL drive a real pseudo-terminal through `RunPTY`; no case may be
  converted to a pipe to make it pass.
- S2. A case that does not need a terminal MAY run over a pipe, as it did in Python.
- S3. Every assertion SHALL survive; parsed TOML values become exact emitted text where no parser
  exists, which is stricter.
- S4. Ctrl-C (`\x03`) and EOF (`\x04`) SHALL both be exercised and SHALL assert the same
  observable outcome: no partial manifest.
- S5. The batch SHALL leave `go test ./internal/blackbox/` green and `gofmt -l` / `go vet` clean.
- S6. The batch SHALL add no dependency; `go.mod` stays unchanged.
- S7. The Python source SHALL be retired in the same commit that replaces it.

## Census of this batch

`tests/test_init_tui.py`: 711 lines, **23** `def test_` across 8 classes.

| Python class | Cases | Transport |
|---|---|---|
| `TestInitTuiPTYE2E` | 7 | PTY |
| `TopologyWizardNodeTests` | 2 | PTY |
| `TestConfigureRecipesStep` | 3 | PTY |
| `TestRenderManifest` | 3 | PTY (Python used `_spawn_pty` with `init --tui`) |
| `TestRunWizardHarnessEnv` | 1 | PTY (same) |
| `TestCatalogRecipes` | 2 | PTY (same) |
| `TestInitShellGating` | 5 | pipe (mode selection, no UI) |
| `TestEnsureDepsAndMain` | 0 | empty class |
| **Total** | **23** | **18 PTY + 5 piped** |

Package total after this batch: 281 tests.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S4, S5 | Port the 12 PTY cases (wizard E2E, topology node, configure-recipes step) | worker | one |
| T2 | S1, S2, S3, S5 | Port the remaining 11 cases, using `RunPTY` wherever the Python did | worker | one |
| T3 | S3, S6, S7, S11 | Verify, retire the Python file, grade, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 18 of the 23 Go tests call `RunPTY` |
| S2 | the five `TestInitTuiShellGating*` tests use `Run`/`RunWith` |
| S3 | 23 Go tests for 23 Python cases |
| S4 | the Ctrl-C and EOF cases assert the same no-manifest outcome |
| S5 | `gofmt -l internal/blackbox && go vet ./internal/blackbox/ && go test -count=1 ./internal/blackbox/` |
| S6 | `git diff --stat go.mod` is empty |
| S7 | `git show --stat` lists the deletion beside the two new files |

## Log

L1 (verbatim): «Requisito nuevo de Robert para el programa suite-go: la cobertura INTERACTIVA es obligatoria (hubs, wizards, TUI), porque probarlos a mano no es opción… (1) esos ficheros NO se retiran ni se convierten a no-TTY: se portan con un harness PTY en Go dentro de internal/blackbox.»

L2 (evidence, census): the requirement says 32 cases here; the file holds 23 `def test_` in 711 lines
across 8 classes. The plan books 23 and reports the measured number rather than the stated one.

L3 (decision, the interesting one): the split into "PTY cases" and "everything else" was wrong at
first, and the worker said so instead of papering over it. Six of the cases assigned to the non-PTY
half (`TestRenderManifest` ×3, `TestRunWizardHarnessEnv`, `TestCatalogRecipes` ×2) cannot run without
a terminal: Python drives them through `_spawn_pty` with `init --tui`, and over a pipe `--tui` falls
back to classic init. They were ported on `RunPTY` instead. The real split is **18 PTY + 5 piped**,
and only `TestInitShellGating` — which is about which mode `init` picks, not about the UI — runs over
pipes. Had the worker followed the assignment literally, six interactive cases would have been
silently downgraded to non-interactive, which is the exact failure this batch exists to prevent.

L4 (evidence): 23 Go tests for 23 Python cases, `go test -count=1 ./internal/blackbox/` green at 281
tests, `go vet` clean, `go.mod` unchanged.

L5 (note): both workers prefixed their helpers `initTui*`, which risked a collision in one package.
The package compiles and `go vet` is clean with both files present, so the prefixes did not actually
collide.

L6 (defect found and fixed, and a process gap it exposed): retiring `tests/test_init_tui.py` broke
`tests/test_u2d_native_route_guard.py`. That guard keeps `IN_SCOPE_MODULES`, a list of test module
names, and does `(TESTS / f"{name}.py").read_text()` for each; a missing file raised
`FileNotFoundError`, so both its cases errored.

Worse: it had **already** been broken since batch 5, which retired `test_recipe_materialize.py`,
another name on that list. Nobody saw it because every batch so far was verified with the Go suite,
`gofmt`, `go vet` and the local `pr-gate` reproduction — and none of those runs the Python suite.
`tests/run.sh` cannot cover it either, because it aborts at the parity harness before reaching
`unittest discover`.

Fix: the guard now grades only the in-scope modules still on disk. That is semantics, not a
weakening — a retired module cannot drive the launcher, so the rule it enforces is unaffected for
every module that still exists. Both of its cases pass again.

Process correction, now S17 of the program plan: every batch that retires a Python test also runs
`python3 -m unittest discover -s tests -p 'test_*.py'` and reports the result, treating the two
known pre-existing failures as baseline. This batch is the first to do so.

L7 (audit): every retired module name was grepped across the remaining Python suite. Two hits
remain and neither reads a file: `test_init_native.py:158` mentions `tests/test_init_tui.py` in a
comment, and `test_init_native.py:399` has a method *named*
`test_init_tui_py_env_seam_is_retired_for_the_native_verb`. Both are text, not file access.

L8 (evidence, S17): the remaining Python suite was run in this worktree:
`python3 -m unittest discover -s tests -p 'test_*.py'` → **Ran 1575 tests in 576.9s**, with exactly
the two known pre-existing failures (`test_git_pr_flow_recipe.test_skill_never_recommends_delete_branch`
and `test_behavior_goldens.test_sync_plan_build_hook`), 1 skip and 2 expected failures. No new
failure. The baseline was 1853 tests with the same two failures; the difference is the 278 retired
cases, and the guard that used to error is the reason this run mattered.

That also proves the batch did not break anything Python-side, which the Go suite and `pr-gate`
could not have told us. Those two failures are the subject of the next assignment (encargo 13,
`odd/tasks/suite-sana.md`), not of this batch.

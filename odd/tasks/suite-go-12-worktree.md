# Encargo 12 batch 12 — worktree and gate

Twelfth batch: **11 files, 4,814 Python lines, 232 cases**. Ships as 6 PRs. It carries one coupling no
earlier batch had: the release workflow runs two of these Python modules by name, so retiring them needs
a Go corpus runner and a workflow edit in the same PR.

## Specs

- S1. The census SHALL be re-measured: 11 files, 4,814 lines, 232 cases.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test; the gate is a
  nested module with 436 tests of its own, so "no counterpart" SHALL be re-verified, never assumed.
- S4. A behaviour with no Go counterpart SHALL be ported.
- S5. A test whose name overstates its coverage SHALL be recorded as a gap (program S7).
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean, plus
  `go -C catalog/recipes/worktree-flow/gate test ./...` for the nested module, and run the remaining
  Python suite (program S17).
- S7. No dependency SHALL be added; `catalog/` SHALL NOT change in this batch.
- S8. Comments minimal and in English.

## The coupling that orders the work

`.github/workflows/release-binaries.yml:93` runs
`python3 -m unittest tests.test_worktree_gate_parity tests.test_worktree_gate_hook -q`, and
`tests/test_worktree_gate_release_phase4.py:49` asserts that exact string. Retiring `parity` or `hook`
without changing both would break the release job with an import error and block publishing.

Also: `test_worktree_gate_metrics.py:41` imports `test_worktree_gate_parity`, so those two retire together.

**Neither corpus has a Go reader today**: no Go test reads `tests/fixtures/worktree-gate-corpus` (16
files) or `tests/fixtures/worktree-gate-tokenizer-corpus.json`. Slice 12B builds the Go runner for the
event corpus, 12C for the tokenizer corpus, and each retires its Python counterpart plus the workflow
line in the same PR.

## Census

| File | Lines | Cases | Slice |
|---|---|---|---|
| `test_worktree_cleanup.py` | 1,274 | 43 | 12F-12G (two line ranges) |
| `test_worktree_gate_hook.py` | 892 | 90 | 12D-12E (two line ranges) |
| `test_worktree_flow_recipe.py` | 529 | 34 | 12F |
| `test_worktree_root_propagation.py` | 425 | 10 | 12C |
| `test_git_pr_flow_recipe.py` | 420 | 25 | 12F |
| `test_worktree_gate_parity.py` | 390 | 8 | 12B |
| `test_worktree_gate_metrics.py` | 295 | 3 | 12B |
| `test_worktree_gate_harness_phase4.py` | 234 | 5 | 12A |
| `test_worktree_gate_dist_config.py` | 172 | 7 | 12A |
| `test_worktree_gate_tokenizer.py` | 124 | 3 | 12C |
| `test_worktree_gate_release_phase4.py` | 59 | 4 | 12A |
| **Total** | **4,814** | **232** | |

`test_doctor_worktree_gate.py` is **not** in this batch: batch 11 retired it in slice 11B, pinned 1:1 by
`internal/doctor/checks_gate_test.go`.

## Slices

| Slice | Files | Lines / cases | Why together |
|---|---|---|---|
| **12A** | `dist_config`, `harness_phase4`, `release_phase4` | 465 / 16 | `sync` wiring plus the static release reads; owns the workflow edit |
| **12B** | `parity`, `metrics` | 685 / 11 | coupled by an import; builds the Go corpus runner and retires both with the workflow line |
| **12C** | `tokenizer`, `root_propagation` | 549 / 13 | wrapper-driven; builds the tokenizer corpus runner |
| **12D** | `hook`, lines 1-517 | ~525 / ~45 | shell, path and mode blocking |
| **12E** | `hook`, lines 523-880 | ~520 / ~45 | scope matrix, URI allowlist, cwd; retires the file |
| **12F** | `cleanup` 1-709, `flow_recipe`, `git_pr_flow` | ~1,660 / ~102 | launcher, merge proofs, recipe prose |
| **12G** | `cleanup` 712-1274 | ~565 / ~21 | fetch, dual remote, submodule scope, ledger; retires the file |

12F is over the review budget; split it if the port grows, and say so rather than shipping a 1,600-line
diff.

## Gaps the census named (port these)

- `dist_config`: a leftover legacy hook kept byte-identical and non-executable by `sync`; "no
  `cache/bin/worktree-gate` acquired".
- `harness_phase4`: a real gate exit 2 mapped to `permission: deny` by the cursor wrapper (Go uses a fake
  CLI that exits 0); re-sync stability for pi, omp and cursor (Go covers claude and opencode only).
- `hook`: the scope matrix (central path allowed, production blocked, subrepo/repository), symlink escape,
  and the `perl -i`, `mv` and heredoc shell cases.
- `metrics`: the 24-`git`-call ceiling, the zero-`python3`-spawn check, and the latency bound.
- `root_propagation`: "sync leaves the common root byte-identical", real `git worktree add` ownership, and
  "worktree list unchanged on hard error".
- `cleanup`: the shell launcher (`WORKTREE_CLEANUP_BIN`, "too old", "no verified Go implementation"), the
  fast-forward / rebase patch-id / multi-commit merge proofs, dual remote, SIGPIPE and the submodule
  scope flags.
- `flow_recipe`: the 12 golden content tests (worktree-new and the SKILL prose).
- `git_pr_flow`: everything; no Go test reads that skill or the awk account extraction.

## Recorded decisions

- `tokenizer:74` guards the corpus against local `shlex` drift. Once the Python oracle is gone it has no
  meaning; the Go runner instead pins the corpus against the Go tokenizer and the fixture against itself.
  Recorded, not silently dropped.
- `test_u2d_native_route_guard.py` lists `test_worktree_root_propagation`; the guard filters on
  `is_file`, so retirement is safe and the stale entry is batch 16's business.
- `tests/gate_cli.py` stays: out-of-group users (`test_hub`, `test_tracker_ledger_parity`,
  `test_ledger_mode_config`, `test_upgrade_scenario`) keep it alive.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion, including in the nested gate module |
| S4 | every gap above has a Go test or a recorded decision |
| S6 | `gofmt -l`, `go vet`, `go test ./cmd/... ./internal/...`, `go -C catalog/recipes/worktree-flow/gate test ./...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat go.mod catalog/` empty |

## Log

L1 (verbatim): «Sigue con el lote 11 ahora (doctor y rules audit) y después encadena los lotes 12 a 16 sin
detenerte entre lotes: al cerrar cada uno deja el marcador MERGEADO suite-go lote N y arranca el siguiente
en el mismo turno. Detente solo ante una decisión de producto (p. ej. quitar cobertura sin reemplazo) o un
bloqueo real. Mismos criterios de merge que en los lotes anteriores. Marca final: LISTO suite-go, con la
tabla de cobertura y el tiempo de la suite antes y después.»

L2 (evidence): the census was measured on `development` @ `a1c68154`, after batch 11 merged. A first
measurement ran against a stale checkout because the main worktree had only been fetched, not pulled; the
numbers were re-verified against the merged tree and `test_doctor_worktree_gate.py` is confirmed gone.

L3 (verbatim, decision): «Sobre los dos bypass del gate (perl -pi y mv -t DIR): decidido. No los
arregles dentro del lote 12 y mantén S7. Al cerrar el lote 12, y antes de arrancar el 13, abre un change
aparte de fix para catalog/recipes/worktree-flow/gate: test RED primero para ambas formas (y busca
variantes hermanas: perl -i.bak, sed -i, cp -t, install -t, ln -t), arreglo, regenerar bin/SHA256SUMS en
el mismo PR, mismos criterios de merge. Luego sigue con el lote 13. No necesitas detenerte a preguntarme
por esto.»

L4 (evidence): the two bypasses are product defects in the nested gate module, proven by the extractor
logic itself without touching a protected tree: `hasI` accepts only `-i` or tokens STARTING with `-i`, so
`-pi` yields `hasI=false` and the `perl` branch contributes no destination; and the `cp`/`mv` branch takes
the LAST non-flag argument, so `mv -t DIR src` classifies `src` (the source) instead of `DIR`. The ordinary
form `mv src DIR` classifies `DIR` correctly, so the logic is right for the common shape and wrong for the
flag-first shape. Recorded here and carried into the dedicated fix change L3 orders; batch 12 keeps S7.

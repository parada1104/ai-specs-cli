# Encargo 12 batch 8 — `test_hub_tui` on the Go PTY harness

Eighth batch and the last file of the interactive layer. It ports the hub's interactive contract to
`internal/blackbox` and retires the Python source in the same change.

## Specs

- S1. «lote 8, tests/test_hub_tui.py sobre el harness PTY (RunPTY, nunca tubería)»: every case
  SHALL drive a real pseudo-terminal through `RunPTY`; no case may be piped to make it pass.
- S2. Every assertion SHALL survive the port unchanged in strength: the same needles, the same
  exact menu titles, the same absence checks (`Traceback`, `exited`), the same exit codes and the
  same manifest contents.
- S3. The 15 Python cases SHALL become 15 Go tests with a one-to-one coverage map in the PR.
- S4. The batch SHALL leave `go test ./internal/blackbox/`, `gofmt -l` and `go vet` clean, and the
  full `go test ./cmd/... ./internal/...` green with a real exit code.
- S5. The batch SHALL add no dependency; `go.mod` stays unchanged (S15 of the program).
- S6. The Python source SHALL be retired in the same commit that replaces it (program S2, S4).
- S7. «corre los tests PTY también en un contenedor linux/amd64 (docker --platform linux/amd64)
  para cubrir el riesgo que quedó abierto»: the PTY suite SHALL run green in a linux/amd64
  container as part of this batch's evidence.
- S8. S17 of the program applies: the batch SHALL run
  `python3 -m unittest discover -s tests -p 'test_*.py'` after retiring the file.

## Census of this batch

`tests/test_hub_tui.py`: 488 lines, **15** `def test_` across 7 classes. The file is already a
black-box PTY file: it drives the built Go binary (`_go_cli.cli()`) through `_spawn_pty`, so the
port is a transport translation, not a behaviour redesign.

| Python class | Cases |
|---|---|
| `TestCommandMenu` | 6 |
| `TestStatusPanelRender` | 1 |
| `TestDelegateRunnerResume` | 1 |
| `TestHubPTYE2E` | 4 |
| `TestPauseOnlySite` | 1 |
| `TestRecipeAddPicker` | 1 |
| `TestSkillsSubmenuPTY` | 1 |
| **Total** | **15** |

Menu index order, which the staged keystrokes depend on: 0 Sync, 1 Doctor, 2 Agents, 3 Skills,
4 Recipes, 5 Configure recipes, 6 Rules audit, 7 Upgrade, 8 Version, 9 Help, 10 Init wizard,
11 Quit. `_quit_stages()` is `("What do you want to do?", 11 × ArrowDown + Enter)`.

Two Python-side helpers have Go equivalents that the port must reuse rather than reinvent:
`_make_home` (`IsolatedHome` plus the `lib/` removal), `_ai_specs_init` (`Run(project, "init")`
then clear `[agents].enabled`), and `_strip_ansi` (the package's ANSI strip already used by the
init TUI port).

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S3 | Port the 15 cases into `internal/blackbox/hub_tui_pty_test.go` on `RunPTY` | worker | one |
| T2 | S4, S5, S6 | Verify, retire `tests/test_hub_tui.py`, gofmt/vet/package and full suite | inline | one |
| T3 | S7, S8 | linux/amd64 container run and the full Python suite | inline | one |
| T4 | program S11 | Local `gates premerge`, open the PR, merge on the standing criteria | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | 15 of the 15 Go tests drive their hub session through `RunPTY`; `RunWith` appears only in the `init` setup step, which the Python also ran outside the pty |
| S2 | assertion-by-assertion comparison, recorded in the PR table |
| S3 | 15 Go tests for 15 Python cases |
| S4 | `gofmt -l internal/blackbox`, `go vet ./internal/blackbox/`, `go test -count=1 ./cmd/... ./internal/...` |
| S5 | `git diff --stat go.mod go.sum` is empty |
| S6 | `git show --stat` lists the deletion beside the new file |
| S7 | `docker run --platform linux/amd64 … go test -run 'PTY' ./internal/blackbox/` |
| S8 | `python3 -m unittest discover -s tests -p 'test_*.py'` |

## Log

L1 (verbatim): «Siguiente: lote 8, tests/test_hub_tui.py sobre el harness PTY (RunPTY, nunca
tubería). Además: corre los tests PTY también en un contenedor linux/amd64 (docker --platform
linux/amd64) para cubrir el riesgo que quedó abierto, y borra la rama local
feat/suite-sana-3-pr-gate (su PR #700 está cerrado).»

L2 (evidence): `git branch -D feat/suite-sana-3-pr-gate` removed `9e65b113`; PR #700 is closed and
the gate it touched was retired in #702.

L3 (evidence): the worktree is `.worktrees/suite-go-8`, branch `feat/suite-go-8-hub-tui`, cut from
`origin/development` at `82f51b66`.

L4 (evidence, S1-S3): `internal/blackbox/hub_tui_pty_test.go` holds the 15 Go tests, one per Python
case, and every hub session drives `RunPTY`. `RunWith` appears once, in `hubTuiWorkspace.init`, which
is the Python `_ai_specs_init` setup step that never ran under the pty either. Assertions were
compared one by one against the deleted file; the only translation is the manifest check, where a
parsed TOML value became the exact emitted `[recipes.conv-pick-recipe]` header (stricter).

L5 (evidence, S4, S5): `gofmt -l internal/blackbox` empty, `go vet ./internal/blackbox/` exit 0,
`go test -count=1 -run HubTui ./internal/blackbox/` 15 PASS, `go test -count=3 -run HubTui` ok (no
flakiness across three repeats), `go test -count=1 ./internal/blackbox/` ok, and the full
`go test -count=1 ./cmd/... ./internal/...` exit 0. `go.mod` unchanged; the repository has no
`go.sum`.

L6 (evidence, S7): the linux/amd64 container (`docker run --platform linux/amd64`, golang:1.24.13,
`CGO_ENABLED=0`, GOTOOLCHAIN local) runs the PTY family green: **43 PASS, 0 FAIL, 0 SKIP** in 28.4s,
including the 15 new `TestHubTui*` tests. The same container ran 28 PASS before the port, so the
open platform risk is closed for the harness and for this batch's tests, not just for the old ones.

L7 (evidence, S8/S17): `python3 -m unittest discover -s tests -p 'test_*.py'` in this worktree reads
**Ran 1560 tests in 618.887s — OK (skipped=1, expected failures=2)**. Batch 7 left 1575, so the
difference is exactly the 15 retired cases. No new failure, and the two pre-existing ones are gone
because encargo 13 fixed them, not because this batch hid them.

L8 (process note): the port has no RED phase to observe. It replaces an already-green Python
contract against product code that already exists, so the worker reported RED as not applicable and
did not run a mutation check. The equivalent evidence is the assertion-by-assertion comparison in
L4 plus the three-repeat run in L5.

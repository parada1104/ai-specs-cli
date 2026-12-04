# Porting the Python test suite to Go — program inventory and roadmap

Program-level document for encargo 12. It holds the census, the measured baseline, the batch
roadmap, and the coverage table that grows as batches land. Each batch carries its own house
plan (`odd/tasks/suite-go-<n>-<area>.md`) and its own PR.

## Specs

- S1. `tests/run.sh` and `tests/validate.sh` SHALL stop depending on Python, with equivalent
  coverage demonstrated batch by batch, and the full suite SHALL run faster than the measured
  baseline.
- S2. Every batch SHALL leave the suite runnable and green, with pre-existing failures
  documented rather than hidden, and SHALL demonstrate equivalent coverage as a
  `Python test -> Go test` table.
- S3. The black-box harness SHALL compile `cmd/ai-specs` ONCE per package (TestMain) and SHALL
  offer temp directories resolved through `filepath.EvalSymlinks`, which removes the macOS
  `/private` false red at its root instead of normalizing it away.
- S4. A Python test whose behavior an existing Go test already pins SHALL be deleted, not
  ported; the deletion SHALL name the Go test that carries the behavior.
- S5. Golden and behavior tests SHALL become Go tests reading golden files with an `-update`
  flag.
- S6. Catalog, docs and contract reads SHALL become Go tests.
- S7. The parity harness SHALL NOT remain in Python: it compares frozen goldens against the live
  Go binary with no live Python implementation left to compare against, so its goldens become Go
  corpus with per-fixture justification.
- S8. Live evals that call models or the network SHALL stay outside `run.sh` and be documented
  separately; deterministic eval primitives SHALL move to Go.
- S9. `openspec/` SHALL be deleted entirely: its two remaining historical files
  (`changes/archive/2026-09-07-bitbucket-bb-cli-alignment/apply-progress.md` and
  `changes/archive/2026-09-11-jinna-mcp-recipe/design.md`) SHALL move into the `testdata` of the
  Go test that replaces the Python test reading them.
- S10. Comments SHALL stay minimal and in English; assets under `catalog/` SHALL keep
  `bin/SHA256SUMS` in the same pull request when touched (R-c, go1.24.13).
- S11. Each batch SHALL be graded locally with the exact `pr-gate` workflow command, because the
  GitHub check is in `startup_failure` for an external cause.
- S12. No batch SHALL be merged and no tag or release SHALL be created; each PR waits for
  Robert's authorization, except under the standing per-batch authorization once the six merge
  criteria hold.
- S13. Interactive coverage SHALL be mandatory for the hubs, the wizards and the TUI, because
  testing them by hand is not an option. `tests/test_init_tui.py`, `tests/test_hub_tui.py` and
  `tests/test_pty_harness.py` SHALL NOT be retired and SHALL NOT be converted to non-TTY tests:
  they SHALL be ported to Go driving a real pseudo-terminal.
- S14. The Go PTY harness SHALL live in `internal/blackbox` and SHALL provide a real
  pseudo-terminal, staged keystrokes that wait for markers, per-run timeouts, and the
  resume-after-consumed-needle correction the Python helper already had (a marker that arrives in
  the same chunk as the previous one is consumed, not lost, and its stage still fires).
- S15. The PTY harness SHALL NOT add a third-party dependency: `syscall` and the platform ioctls
  on darwin and linux, with an explicit `t.Skip` on any platform without PTY support. If a
  dependency ever becomes genuinely necessary, the work stops and Robert decides first.
- S16. The six `recipe_add` `tty_*` tests, which never exercised an interactive path, SHALL gain
  real PTY tests for the dependency-gate prompts they are named after.
- S17. A batch that retires a Python test SHALL run the remaining Python suite
  (`python3 -m unittest discover -s tests -p 'test_*.py'`) as part of its verification. The Go
  suite and the local `pr-gate` reproduction cannot see a Python test that reads another Python
  test file, so retiring one can break the other silently. Known pre-existing Python failures are
  recorded, not treated as regressions.

## Census

Measured on `origin/development` at `2e80ffea` (PR #689 included).

| Metric | Value |
|---|---|
| Top-level `tests/test_*.py` | 106 |
| All `.py` under `tests/` | 135 |
| Lines of top-level `tests/test_*.py` | 42,432 |
| Lines of shared Python harness | 3,359 |
| Existing Go test lines (`internal/`) | 76,505 |
| Existing Go tests, root module | 1,662 |
| Existing Go tests, gate module | 436 |

### Category classification

Categories: **a** black-box CLI through the process boundary, **b** goldens/corpus,
**c** static reads of catalog/docs/contracts, **d** evals, **e** legacy-vs-Go parity,
**H** Python harness self-test (deleted with the harness).

| Category | Files | Disposition |
|---|---|---|
| a | 81 | Port onto the Go black-box harness |
| b | 7 | Port to Go tests reading the existing corpus, with `-update` |
| c | 9 | Port to Go contract tests |
| d | 3 | Port the deterministic primitives; live evals stay out of `run.sh` |
| e | 1 | Retire `parity.py`; keep the 41 goldens as Go corpus (S7) |
| H | 5 | Delete with the Python harness |

The assignment's estimate of ~85 (a) / ~21 (c) does not reproduce: the measured split is 81 (a)
and 9 (c). The estimate only holds if the 5 harness self-tests and ~7 recipe-doc-heavy
black-box files are counted as (c), which misreads how they invoke the CLI.

## Baseline (before)

Measured on `origin/development` with `-count=1` to defeat the Go test cache.

| Phase | Result | Wall time |
|---|---|---|
| `tests/test_vault_fs_mcp.sh` | pass | 1s |
| `go -C catalog/recipes/worktree-flow/gate test ./...` | pass | 71s |
| `go test ./cmd/... ./internal/...` | pass | 95s |
| `python3 tests/parity/run.py` | **FAIL 30/35** | 32s |
| `python3 -m unittest discover` | **1853 tests, 2 failures** | **624s** |
| **Total if `run.sh` did not abort** | | **823s (13m43s)** |
| **Total as `run.sh` actually behaves** | aborts after parity | **199s, Python never runs** |

The Python suite is 78% of the whole run (624s of 823s). Its two failures are pre-existing on
the base commit and unrelated to this work: `test_behavior_goldens.test_sync_plan_build_hook` and
`test_git_pr_flow_recipe.test_skill_never_recommends_delete_branch`. One test is skipped and two
are expected failures.

This also corrects the assignment's "~9m42s" figure. That number cannot come from a run of
`run.sh` as it stands, because `run.sh` never reaches `unittest discover`. It is consistent with
a run where parity passed, plus a faster machine state, or with the Python phase alone being
shorter before the suite grew.

Two baseline defects found, both part of the problem this encargo solves:

1. **`run.sh` aborts before the Python suite.** `set -euo pipefail` plus the parity harness
   exiting non-zero means `unittest discover` is never reached: the 106 Python test files do not
   execute at all today. The suite is not slow, it is disabled.
2. **Parity is red for two different reasons.** 29 of the 30 failures are the macOS
   `/private<TEMP>` prefix. One is real: `recipe-remove-configure` step 2 shows the Go binary
   listing `mcp-gateway 1.0.0 [available]` while the frozen legacy golden omits it. That is a
   genuine delta the port must record, not a normalization artifact.

## Batch roadmap

Batches are ordered so the foundation lands first and each later batch is independently
reviewable. Route is inline unless a batch splits into genuinely independent units.

| Batch | Area | Files | Plan | PR |
|---|---|---|---|---|
| 1 | Black-box harness + first ports | 7 | `suite-go-1-harness.md` | #691 |
| 2 | Catalog and contract reads | 4 | `suite-go-2-catalog.md` | #692 |
| 3 | Recipe lifecycle (config write, init, entrypoint parity) | 3 | `suite-go-3-recipes.md` | #693 |
| 4 | Recipe add and configure | 2 | `suite-go-4-recipes.md` | #694 |
| 5 | Recipe materialize (72 cases) | 1 | `suite-go-5-materialize.md` | #695 |
| 6 | **PTY harness + the six `recipe_add` TTY paths** | 1 (+gap) | `suite-go-6-pty.md` | #696 |
| 7 | `test_init_tui` (23 cases) | 1 | `suite-go-7-init-tui.md` | #697 |
| 8 | `test_hub_tui` (15 cases) | 1 | `suite-go-8-hub-tui.md` | #704 |
| 9 | Skills and deps (re-measured: 9 files, 101 cases) | 9 | `suite-go-9-skills-deps.md` | #705, #706, #707 |
| 10 | Sync and render (re-measured: 17 files, 11,117 lines) | 17 | `suite-go-10-sync-render.md` | #713-#724, #726, #728, #729 |
| 11 | Doctor and rules audit (re-measured: 6 files, 3,089 lines, 149 cases) | 8 | `suite-go-11-doctor.md` | #731-#734 |
| 12 | Worktree and gate (re-measured: 11 files, 4,814 lines, 232 cases) | 11 | `suite-go-12-worktree.md` | #735-#743 |
| 13 | Tracker and plan-build — **NEXT** | 8 | — | — |
| 10 | Sync and render | 15 | — | — |
| 11 | Doctor and rules audit | 6 | — | — |
| 12 | Worktree and gate | 11 | — | — |
| 13 | Tracker and plan-build | 8 | — | — |
| 14 | Provider recipes | 7 | — | — |
| 15 | Install, upgrade, launcher | 15 | — | — |
| 16 | Goldens, parity, evals, Python retirement | 9 | — | — |

Batches 6-8 are the interactive layer and are deliberately sequenced right after batch 5, as
Robert ordered (S13). Batch 16 closes S1: it retires `parity.py`, moves the goldens to Go corpus,
deletes the Python harness, removes `python3` from `run.sh` and `validate.sh`, and deletes
`openspec/` (S9).

A batch that ports a Python test also **deletes** it in the same pull request. The Go test is the
replacement, the Python suite does not execute at all today (see Baseline), and carrying 106
files to the final batch would make it unreviewable. Shared Python helpers stay until batch 11,
because the remaining unported tests still import them.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S3 | Go black-box harness (`internal/blackbox`): TestMain build-once, `EvalSymlinks` temp roots, isolated install home, catalog seeding, cache key | inline | one |
| T2 | S2, S4 | Port batch-1 black-box tests onto the harness | worker | one |
| T3 | S2, S11, S12 | Grade locally, open PR 1, no merge | inline | one |
| T4 | S2, S4 | Port the batch-2 catalog and contract tests onto the harness | worker | one |
| T5 | S2, S11, S12 | Grade locally, open PR 2 stacked on PR 1, no merge | inline | one |
| T6 | S2, S4 | Port the batch-3 recipe tests onto the harness | worker | one |
| T7 | S2, S11, S12 | Grade locally, open PR 3 stacked on PR 2, no merge | inline | one |
| T8 | S2, S4 | Port the batch-4 recipe tests (`recipe_add`, `recipe_configure`) | worker | one |
| T9 | S2, S11, S12 | Grade locally, open PR 4 on `development`, no merge | inline | one |
| T10 | S2, S4 | Port `recipe_materialize` alone (1,430 lines, 72 cases) | worker | one |
| T11 | S2, S4 | Port the batch-5 tests (`recipe_materialize`, split by class group across three files) | worker | one |
| T12 | S2, S11, S12 | Grade locally, open PR 5 on `development`, merge when the six criteria hold | inline | one |
| T13 | S13, S14, S15 | Go PTY harness in `internal/blackbox` (syscall, darwin/linux, skip elsewhere) | inline | one |
| T14 | S14, S15 | Port `test_pty_harness.py` (the coalesced-chunk regression) and the six `recipe_add` TTY paths as real PTY tests | worker | one |
| T15 | S13 | Port `test_init_tui.py` onto the PTY harness | worker | one |
| T16 | S13 | Port `test_hub_tui.py` onto the PTY harness | worker | ef5645ef |
| T17 | S13, S17 | Verify batch 8, retire the Python source, grade locally, open PR 8 | inline | ef5645ef |
| T18 | S1-S4, S17 | Batch 9 census and three slices | worker | 15076c71, 29e435b3, 97de9cc0 |
| T19 | S5, S11 | Verify each slice on its merged head, grade, merge PRs 9A-9C | inline | 9bccbd3e, a3e8a0b3, d47a384f |
| T20 | S1-S4, S17 | Batch 10: 13 slices across 17 files | worker waves | #713-#724, #726, #728, #729 |
| T21 | S4 | Fix the temp leak the port found, with its RED test | inline | #722 |
| T22 | S1-S4, S17 | Batch 11: doctor, rules audit and the two unassigned files | worker waves | #731-#734 |
| T23 | S1-S4, S17 | Batch 12: worktree and gate, seven slices | worker waves | #735-#743 |
| T24 | S4 | Fix the gate write-form bypasses, RED first, out of batch scope | inline | #740 |

## Coverage table

Grows one block per landed batch.

### Batch 1

24 Go tests replace 7 Python files (654 Python lines).

| Python test | Go test(s) | Note |
|---|---|---|
| `test_sync_commands.py` | `TestSyncWarnsForUntrackedRecipeCommand` | exact stdout ending, exact stderr, cache pruning, doctor WARN line |
| `test_recipe_list.py` | 11 `TestRecipeList*` tests | exact padded status rows, hidden internal recipes, invalid TOML, catalog precedence |
| `test_trello_consolidation.py` | 4 `TestTrelloConsolidation*` tests | template walk, PM contract markers, `card-decision` materialization |
| `test_session_context_recipe.py` | 3 `TestSessionContext*` tests | capability and skill sets, tool-agnostic prose, materialization paths |
| `test_tdd_flow_recipe.py` | 2 `TestTDDFlow*` tests | manifest declaration, `test_command` config shape, materialization |
| `test_sync_stamps.py` | `TestSyncKeepsExplicitConfigValueAndReportsIt` | byte-identical manifest and the notice counted EXACTLY once per run |
| `test_brief_render_policy.py` | `TestDoctorWarnsOnDeadRecipeFragments`, `TestDoctorIgnoresRecipeWithoutBriefFragments` | the doctor-level `brief-fragments-unused` contract |

### Batch 8

15 Go tests replace `tests/test_hub_tui.py` (488 Python lines), all through `RunPTY`. The Python file
was already a black-box PTY file, so the port is a transport translation: same markers, same menu
index order, same keystrokes, same absence checks. The manifest check got stricter (exact emitted
`[recipes.conv-pick-recipe]`, since the package has no TOML parser). Package total 281 -> 296.

| Python test | Go test(s) | Note |
|---|---|---|
| `TestCommandMenu` (6 cases) | `TestHubTuiMenuPromptReturnsEachAction`, `TestHubTuiMenuNoneMapsToQuit`, `TestHubTuiMenuHasExactTwelveEntries`, `TestHubTuiMenuAgentsInMenu`, `TestHubTuiRecipesSubmenuConfigureAliasStillDispatches`, `TestHubTuiConfigureRecipesVisibleInMainMenu` | exact twelve titles, Ctrl-C quits with exit 0, submenu alias still dispatches |
| `TestStatusPanelRender.test_render_contains_summary_and_title` | `TestHubTuiStatusPanelRenderContainsSummaryAndTitle` | `Summary:` plus the VERSION the isolated home carries |
| `TestDelegateRunnerResume.test_loop_runs_then_input_then_quit` | `TestHubTuiDelegateRunnerResumesThenQuits` | menu drawn at least twice after a delegated action |
| `TestHubPTYE2E` (4 cases) | `TestHubTuiQuitImmediately`, `TestHubTuiVersionInlineThenQuit`, `TestHubTuiDoctorDelegatesAndResumes`, `TestHubTuiOfferInitDecline` | incl. the uninitialized project declining init and writing no manifest |
| `TestPauseOnlySite.test_aborted_pause_returns_zero` | `TestHubTuiAbortedPauseReturnsZero` | Ctrl-D at the pause exits cleanly; the one-`tui.Pause` half stays in `internal/hub/invariants_test.go` |
| `TestRecipeAddPicker.test_add_uses_pick_one_not_text` | `TestHubTuiRecipeAddUsesPicker` | declared gap: prompt construction is not observable; picker id and manifest are |
| `TestSkillsSubmenuPTY.test_skills_shows_categorized_headers` | `TestHubTuiSkillsShowsCategorizedHeaders` | bundled/local/vendored headers |

The PTY harness also ran green on linux/amd64 for the first time (43 tests, 0 skip), which closes the
platform risk batch 6 left open.

### Batch 9

101 Python cases across 9 files (2,311 lines) became 68 new Go test functions and 60 deletions that
name the Go assertion carrying each case. Three PRs, because a single one would have been the largest
of the program: the `skills` verbs (#705), the dependency layer (#706) and the shipped skill prose
(#707). `tests/test_*.py` went 86 -> 77 files and 36,115 -> 33,804 lines; `internal/blackbox` went
296 -> 314 tests, and 364 Go test functions were added across the program's packages.

The census the roadmap carried said 11 files and was wrong in both directions, so batch 9 re-measured
it and the plan records which candidates belong to other batches and why.

| Slice | Python test | Go test(s) | Note |
|---|---|---|---|
| A | `test_skills_add.py` (17) | 3 ports + 1 seam pair, 13 differential subtests | non-kebab id; 5 traversal/separator ids; auto-sync never runs the `AI_SPECS_GO_BIN` stub |
| A | `test_skills_list.py` (13) | 5 ports, 8 differential subtests | stale legacy copy is not "installed"; malformed manifest leaks no traceback; the pinned ref was already pinned |
| A | `test_skills_remove.py` (19) | 7 ports, 11 differential subtests | last/middle dep; substring vs superstring; **registered** traversal id with an outside tree that must survive |
| B | `test_dep_check.py` (12) | 12 ports (`internal/doctor`) | the doctor-level `recipe-dep` row: WARN-only exits 0, passive `github_release` leaves the cache unchanged |
| B | `test_deps_pinning.py` (5) | 5 ports (`internal/blackbox`) | two-commit fixture; tag/rev/sha assert V1 and no-ref asserts V2, so a HEAD vendor fails three |
| B | `test_skill_sync_consumer.py` (2) | 2 ports (`internal/sync`) | the real `sync.sh` against an argv-logging stub |
| C | `test_harness_cli_literacy.py` (13) | 13 ports (`internal/blackbox`) | 7 were proposed as covered and were not: `RefreshBundled` is not the `sync` path |
| C | `test_orca_aware_delegation_skill.py` (18) | 18 ports (`internal/skills`) | prose contract; metadata was already pinned |
| C | `test_testing_foundation_skill.py` (2) | 2 ports (same file) | pins the CURRENT text; the `run.sh runs the Python suite` line changes in batch 16 |

Two things the batch leaves deliberately open: the `testing-foundation` sentence above, and
`S9` (`openspec/` deletion), which L4 mis-assigned to this batch — none of the three `openspec/`
readers is in this group, so S9 closes where those tests land.

### Batch 10

The largest batch of the program: **17 files, 11,117 Python lines and ~377 cases**, shipped as 13 slices
and one product fix in **15 pull requests** (#713-#724, #726, #728, #729). Python went 77 -> 60 files and
33,804 -> 22,691 lines; `internal/blackbox` went 314 -> 593 tests, and 306 test functions were added
across the program's packages.

Slices: ownership and containment (41 cases, **all ports**), retired-agent leftovers (23), the AGENTS.md
brief lifecycle (36), per-harness hooks and MCP ownership (52, including 16 Node-boundary cases),
scaffolds and capture (28), `sync_pipeline` in four sub-slices (13 + 22 + 20 + 29 = 84), `external_dirs`
in two (14 + 31 = 45), and `agents_render_brief_fragments` in two (32 + 32 = 64).

## A product defect the port found

`test_resolved_config_only_mode_writes_json_and_leaves_no_recipe_mcp_temp` named a contract it never
checked: Python's `invoke()` built a fresh `TMPDIR` per call and the glob searched the project's parent
directory, so it never saw the CLI's temp dir. Ported against a shared `TMPDIR`, the standalone
`sync-agent --all` left **two** `ai-specs-recipe-mcp-*.json` files behind: `buildAgentRun` protects the
capture temp with `defer removeIfSet`, but the temp `materialize` creates when no `--recipe-mcp` is given
is stored in `a.recipeMCP`, read later in `runBody`, and nothing removed it. Fixed in #722 with the RED
test that caught it, **before** the file was retired, so the suite never went green on a defect.

## Census corrections

- The gitignore harness-env and `.pi`/`.omp` lines were called a gap; `TestGitignoreDifferential` compares
  the whole artifact against its golden, which contains them. What was unpinned is the `sync -v` wiring.
- The MCP/codex half of `hooks_render` was called "mirrored name for name"; true only for the render layer.
  `mcp-block` had zero hits in any Go test, and no Go test ran `sync` with the codex agent.
- `init_test.go`'s head said the end-to-end differential lived in `test_init_native.py` — and it did. The
  Go tests pinned the writers, not the verb.
- Two cases were already carried by a golden ported hours earlier in the same batch (10N's classic-init
  golden closed two of 10J's cases).

## Coupling that ordered the work

`test_sync_skills_ownership` imported `_hook_recipe_toml` from `test_hooks_render`, so ownership had to
retire before hooks; `tests/fixtures/sync-workspace` is read by `test_sync_pipeline` and
`test_false_success_fixes`, so it dies only when both are gone (it stays: Go tests read it now). Twice the
merge order alone decided whether a retirement was correct or a silent coverage loss, and once deleting
before merging development would have broken the Python suite on an import.

### Batch 11

6 files, 3,089 lines, 149 cases — plus the two files batch 10 left unassigned (`test_cli_version`,
`test_docs_drift_fixes`). Four PRs (#731-#734). Python went 60 -> 52 files and 33,804 -> ? lines;
`internal/blackbox` grew by 57 test functions.

The batch found three Python tests that passed **by accident**: a PATH canary whose stub wrote to a
`$CANARY_DIR` the harness never set (it could never fire), `test_stale_commands_reports_warn` matching
"stale" from an unrelated `brief-provenance` row while doctor reported the command as OK, and two cases that
accepted zero matching rows. All three are corrected in the port.

Seven `doctor` cases are recorded as name-overstates gaps, not coverage (program S7): five `PlatformGet`
cases that only assert a check exists, `test_severity_labels_present`, and the conditional
actionable-guidance case. One tracker case (`T15`) is vacuous in Python for the same reason and is recorded
the same way.

Finding, reported and NOT fixed: `internal/doctor/cliversion.go:88` carries its own `compareVersions` beside
`internal/cliversion`'s `CompareVersions`, plus its own `parseToolPolicy`, `checkPolicy` and
`readInstalledVersion`. A 500,529-input differential shows 73 disagreements, all with an int64-overflow
operand no test can reach; Python's unbounded ints match neither. One authoritative grader per behaviour is
AGENTS.md policy, so reconciling them is a product decision with its own PR.

### Batch 12

11 files, 4,814 lines, 232 cases, shipped as 7 slices in 9 PRs (#735-#743). Python went 52 -> 41 files and
16,451 -> 14,228 lines; `internal/blackbox` reached 775 tests.

It carried a coupling no earlier batch had: `.github/workflows/release-binaries.yml` ran two of these Python
modules by name, and `test_worktree_gate_release_phase4` asserted that line. Retiring them needed a Go
corpus runner and a workflow edit in the same change. The coupling was recorded in the plan, in the test and
in the commit before it could bite — and it did bite: the Python suite failed on exactly that assertion after
12A's retirement landed, which is what S17 exists for. Slice 12B moved the assertion with the workflow.

**A product defect found by porting, fixed in a separate change:** `perl -pi`, `perl -i.bak`, `sed -ni`,
`sed --in-place` and every `-t`/`--target-directory` form of `cp`/`mv`, plus `install` and `ln` (which the
extractor did not know at all), slipped past the worktree gate on protected branches. RED first: 24 failing
subtests. Robert ordered it out of the batch (S7 forbids `catalog/` changes there) into PR #740, with
`bin/SHA256SUMS` regenerated in the same change and `install`/`ln` gated only in command position so
`npm install` and `go install` stay free.

Three more vacuous Python assertions surfaced: the no-fetch test read a child's stderr that the CLI captures
(now a trace file required to be non-empty), a submodule path prefix check that is true by construction
(kept and recorded), and a submodule-scope prefix assertion with the same shape.

**A process failure of my own:** slice 12B reported its two Python modules ready to delete and I never ran the
deletion, leaving `test_worktree_gate_parity.py` and `test_worktree_gate_metrics.py` orphaned while the rest
of the batch retired theirs. Found by checking instead of trusting the report; retired in #741 with the
arithmetic confirming it (749 - 11 = 738).

## Lessons this program paid for (updated through batch 12)

The twelve in the 2026-12-03 handoff still hold. These are new since:

13. **The census is a hypothesis, not a measurement.** Not one batch since 8 had the inherited count right, and
    the errors went both ways: 11 files that were 9, 15 that were 17 and 11,117 lines, 6 that were 3,089. Re-measure
    before planning, every time.
14. **A Go test that pins a mechanism is not a Go test that pins the contract.** Batch 10's slice A ported **41**
    cases of write-safety that the census called covered, because every incumbent Go test exercised `runBody`,
    `agentWriteGuard` or `ContainWrite` in-process and never drove `sync` through the process boundary.
15. **A test name can declare a contract the test never checks.** Found repeatedly: `leaves_no_recipe_mcp_temp`
    (which hid a real temp-file leak), a PATH canary whose stub wrote to an unset variable, `stale_commands_reports`
    matching text from an unrelated row, a no-fetch test reading stderr the CLI captures, and assertions that pass
    with zero matching rows. Port the assertion, never the shape of it.
16. **Merge order is part of correctness.** Three times a retirement was only safe because `development` was merged
    first: `test_sync_skills_ownership` imported a helper from `test_hooks_render`; `sync-workspace` had two
    readers; `test_external_dirs` was half-ported when its other reader retired. Deleting before merging is a
    silent coverage loss.
17. **A workflow that names a Python module couples the retirement to CI.** `release-binaries.yml` ran two of the
    gate modules by name and a test asserted that line. The plan recorded it, the suite caught it, and the
    assertion had to move with the workflow in the same PR.
18. **Check your own reports.** A worker said "ready to delete" and I never ran the deletion; two modules sat
    orphaned until a count did not add up. Verify claims by counting, not by reading the summary.
19. **Vacuous by construction is still a gap.** A prefix check that holds for every input, or a negative that
    cannot fail, is recorded under S7 and never counted as coverage.


## Log





L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/12-suite-tests-a-go.md (pasar la suite de tests de Python a Go, por lotes). Nota de orden: el PR #689 (limpieza de odd/ y openspec/) se está mergeando ahora en otra sesión; haz primero el inventario y el plan, y crea tu worktree desde origin/development solo cuando #689 ya esté en development (git log origin/development | grep '#689'). Cierra cada lote con LOTE LISTO suite-go <n> y al final LISTO suite-go.»

L2 (verbatim, scope addition): «Agregado al alcance del encargo 12 (#689 ya está en development, 2e80ffea): en openspec/ quedan solo 2 ficheros históricos (openspec/changes/archive/2026-09-07-bitbucket-bb-cli-alignment/apply-progress.md y 2026-09-11-jinna-mcp-recipe/design.md) porque 3 tests Python los leen. Al portar esos tests a Go, mueve esos 2 ficheros a testdata del test Go correspondiente y elimina openspec/ por completo; repórtalo en el lote que los toque.»

L3 (evidence): `git log origin/development | grep '#689'` reads `2e80ffea Merge pull request #689`.
Local `development` equals `origin/development`, so the worktree was cut from the ordered base.
Worktree `.worktrees/suite-go`, branch `feat/suite-go-1-harness`.

L4 (evidence): the three Python readers of the two `openspec/` files are
`tests/test_bitbucket_pr_flow_recipe.py:500`, `tests/test_change_paths.py:169` and
`tests/test_jinna_provider_recipe.py:475`. All three resolve against the repo root, not a temp
directory. They land in batches 9, 11 and 9 respectively, so S9 closes in batch 11.

L5 (evidence): the Explorer census reported four hard duplicates. That is wrong for three of them,
and only the explorer's own caveat ("treat every P marker as diff before porting") kept the batch
honest. Verified individually:

- `test_brief_render_policy.py` — **not** a duplicate. Its docstring records that
  `internal/sync/briefpolicy_test.go` already pins the verdict matrix, and that what remains in
  Python is the doctor-level contract (`brief-fragments-unused`), which no Go test observes.
- `test_sync_stamps.py` — **not** a duplicate. It asserts the reconciliation notice text on stderr
  and its exact-once count, which the cited `TestStampReconcileDefaultsKeepsExplicitUserValue`
  does not.
- `test_cli_version.py` and `test_upgrade_notices.py` — still unverified; they are in batches 10
  and 11, where they get the same individual treatment before anything is deleted.

No file was deleted in batch 1 on duplicate grounds. All seven were ported, and the Python
sources were then removed because the Go tests replace them (see the roadmap note).

L8 (verbatim, scope addition): «Requisito nuevo de Robert para el programa suite-go: la cobertura INTERACTIVA es obligatoria (hubs, wizards, TUI), porque probarlos a mano no es opción. Hoy la suite Python sí la tiene vía PTY: tests/test_init_tui.py (32) y tests/test_hub_tui.py (15) con _spawn_pty (y tests/test_pty_harness.py). Instrucciones: (1) esos ficheros NO se retiran ni se convierten a no-TTY: se portan con un harness PTY en Go dentro de internal/blackbox (pseudo-terminal real, envío de teclas por etapas con espera de marcadores, timeouts y la corrección de 'resume after consumed needle' que ya tenía el Python). Prefiere no añadir dependencias de terceros (posix_openpt/ioctl vía syscall en darwin/linux, con skip explícito en plataformas sin PTY); si de verdad hace falta una dependencia, detente y repórtamelo antes. (2) Cubre además el hueco que reportaste: los 6 tests 'TTY…' de recipe_add que nunca probaron la ruta interactiva → añade tests PTY reales para esos caminos. (3) Mete esto en el roadmap como lote(s) propio(s) y priorízalo justo después del lote 5. El criterio de merge vigente aplica igual.»

L9 (correction to the census): the new requirement states `tests/test_init_tui.py` holds 32 cases.
Measured here it holds **23** `def test_` in 711 lines, and `tests/test_hub_tui.py` holds **15** in
488 lines, which matches. The 32 may count subtests or include the `render_manifest` cases
separately; the plan books the measured 23 + 15 = 38 cases and will report the real number rather
than the stated one. This is a count discrepancy, not a coverage one: nothing is dropped either way.

L10 (evidence): `go.mod` carries a single `require`, and it is the repository's own nested gate
module pinned by `replace`. There is no third-party dependency and no `go.sum`, so S15 is
satisfied by construction as long as the PTY harness stays on `syscall`.

## Handoff (2026-12-03)

### Where the program stands

| | |
|---|---|
| Batches merged | **1-12** (#691-#697, #704; 9 = #705-#707; 10 = #713-#724, #726, #728, #729; 11 = #731-#734; 12 = #735-#743) |
| Go black-box tests | **775** in `internal/blackbox`, plus the PTY harness |
| Python ported and retired | **65 files** (106 → 41); 636 Python tests left of 1853 |
| Python lines retired | 42,432 → **14,228** |
| `tests/run.sh` | **all 5 phases green**, `RUNSH_EXIT=0`, **11m29s**, 1056 Python tests left |
| Parity corpus | **`failing: 0`** in both gate modes since encargo 13 |
| CI | **no `pr-gate`**: retired in #702; `release-binaries.yml` untouched |
| PTY on linux/amd64 | **green** (43 tests, 0 skip) in a `--platform linux/amd64` container |

Encargo 13 (`odd/tasks/suite-sana.md`) is closed except for the escalated PR #700, which Robert
decided to close instead of merge — the CI gate was retired rather than redirected.

### Next batch: 13, tracker and plan-build — HANDOFF

Batches 1-12 are merged. Batch 13 is the tracker and plan-build group; its roadmap row says **8 files** and
that number is the original census, so it MUST be re-measured before planning. Every batch since 8 found the
inherited count wrong or meaningless (11 files that were 9; 15 that were 17 and 11,117 lines; 6 that were
3,089 lines).

The 41 files still in Python:

`behavior_goldens`, `bitbucket_pr_flow_recipe`, `blackbox_target`, `change_paths`,
`cli_release_trust_root`, `eval_assisted_configure_live`, `eval_hook_wiring`, `eval_runner_primitives`,
`gitlab_mr_flow_recipe`, `hub`, `install_binary_entry`, `install_dist_copy`, `install_legacy_lib_dirt`,
`install_narrow_checkout`, `install_no_lib_chmod`, `install_no_python`, `jinna_consumer_recipe`,
`jinna_provider_recipe`, `jinna_runtime_boundaries`, `launcher_flip`, `launcher_self_heal`,
`ledger_mode_config`, `parity_harness`, `plan_build_flow_recipe`, `playwright_ui_flow_recipes`,
`qodana_pr_review_report`, `recipe_remove`, `release_materialization`, `repo_topology`,
`tracker_card_gate_hook`, `tracker_ledger_host`, `tracker_ledger_parity`, `tracker_ledger_witness`,
`trello_mcp_workflow_recipe`, `u2d_native_route_guard`, `upgrade`, `upgrade_mode_dirt`, `upgrade_notices`,
`upgrade_output`, `upgrade_scenario`, `vault_canonical_store_recipe`.

Remaining roadmap rows, all with inherited counts to re-measure: 13 tracker and plan-build (8),
14 provider recipes (7), 15 install, upgrade, launcher (15), 16 goldens, parity, evals and Python retirement
(9).

### The criteria in force

S1-S17 live in `## Specs` above. The ones a fresh session must not miss:

- **S2** every ported assertion survives; none relaxed.
- **S4** a duplicate is deleted only with the Go test that carries the behaviour named.
- **S7** a test whose name claims coverage it lacks is recorded as a gap, not counted.
- **S13-S15** interactive coverage is mandatory, PTY-driven, with no third-party dependency.
- **S17** every batch that retires a Python test also runs `python3 -m unittest discover -s tests -p 'test_*.py'`. The Go suite and the local gate **cannot** see a Python test that reads another Python test file.

Standing merge criteria: head frozen and MERGEABLE; `go test ./cmd/... ./internal/...` green with a
real exit code; local `gates premerge` with the evaluator built from the base; coverage map in the
PR; merge commit, no squash; post-merge tree verification. Marker per batch: `MERGEADO suite-go lote <n>`.

### Lessons this program paid for

1. **A test's name is not its cause.** `test_skill_never_recommends_delete_branch` failed on
   whitespace — the prose was reflowed mid-phrase, not lost. `test_sync_plan_build_hook` was a stale
   golden. Deducing from names cost time twice; read the assertion.
2. **Isolation beats argument for goldens.** Rebuild the assets at the golden's capture commit and
   run the *current* binary: an empty diff proves the expectation is stale, not the code.
3. **Never re-capture a golden from the live binary.** Parity then compares Go to Go and measures
   nothing. Each accepted delta needs a Go test or a canonical spec; otherwise it is a suspected
   regression and stays red.
4. **Resolve temp roots, do not normalize them.** `Path(td).resolve()` / `EvalSymlinks` removed 9 of
   30 parity failures at the source and lets ported tests assert exact output.
5. **`set -e` in a test runner hides phases.** Dropping it exposed that the Python suite had not run
   in months. Keep `pipefail`; do not use `set -u` with arrays on macOS bash 3.2.
6. **A counter declared as `()` expands to empty**, so `[ "" -eq 0 ]` errors and a green run reports
   failure. Declare counters as `0`.
7. **Retiring a Python file can break another Python file.** `tests/test_u2d_native_route_guard.py`
   reads every module it lists. That is why S17 exists.
8. **Editing an embedded asset needs `bin/SHA256SUMS`** in the same change (R-c). A mode-only change
   is a false positive, and the right answer is to fix the layer that matters — the actuator — not
   to touch the asset. Digests are toolchain-pinned: regenerate with go1.24.13 via
   `scripts/build-cli.sh`, verify with `scripts/verify-cli-sums.sh`.
9. **`gofmt -l` exits 0 while listing unformatted files** — capture its output and fail on non-empty.
10. **Trust-model changes are not batch work.** #700 was correct and proven, and still not mine to
    merge: moving a gate's workflow from the base branch to the candidate is a product decision.
11. **Validate your own probe before concluding.** The first pr-gate probe was invalid YAML (a plain
    scalar containing `: `); without an independent parser check it would have produced a confident,
    wrong report that Actions was broken repo-wide.
12. **Delegation discipline held.** Every worker that refused to touch a delta it could not justify
    was right; the three fixtures they left red turned out to be two real Go defects.

## Program closed (2026-12-03)

Batches 13-16 are merged: #745 (tracker and plan-build), #746 (provider recipes), #747 (install,
upgrade, launcher) and this batch's PR (goldens, parity and the Python retirement). Batches 1-12
merged earlier, so the program is complete.

| | before batch 13 | after batch 16 |
|---|---|---|
| CLI test modules in Python | 41 | **0** (3 eval-harness modules remain, by decision) |
| Python test lines | 14,228 | 0 for the CLI suite |
| `tests/run.sh` phases | 5, two of them `python3` | **3, none of them `python3`** |
| Go black-box tests | 775 | **1,162** |
| Parity corpus | Python runner, 48s | Go runner, 70 live comparisons, 11.5s |

The parity and behavior goldens stay frozen and are read-only for the Go runner: there is no
`-update` flag and the corpus is hashed before and after the run.

### Still pending, deliberately

Robert's scope decision for this batch was the common denominator: `run.sh` and `validate.sh` become
Go and shell only, and the Python CLI suite reaches zero. What remains is a later change if he asks:

- `tests/evals/` (4,398 lines) and the three `tests/test_eval_*.py` modules that test its primitives.
  They keep their own command and are not part of `run.sh`.
- The `internal/*/testdata/*_ref.py` oracle files (~22) and the six Go tests that skip silently when
  `python3` is absent (`internal/toml`, `internal/target`, the gate's tokenizer and identity tests,
  `internal/sync`'s materialize and vendor-skill tests). Those tests read green without measuring
  anything on a machine without Python; freezing them into goldens is the follow-up.

# Encargo 12 batch 9 — skills and deps

Ninth batch: the skills verbs, the dependency layer and the shipped skill prose. Three reviewable
slices, three pull requests, one batch marker.

## Specs

- S1. The census SHALL be re-measured, not inherited: the roadmap said 11 files and the measurement
  is **9 files, 2,311 lines, 101 `def test_`**. Files that belong to other batches are named and
  left there, not swept in.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour an existing Go test already pins SHALL be deleted naming that Go test
  (program S4), and the deletion SHALL be recorded in the coverage table.
- S4. A behaviour the census could not match to a Go test SHALL be ported, not assumed covered. The
  census is evidence to check, not a verdict to trust: the explorer's own caveat ("in doubt, diff it")
  is the rule.
- S5. Slices SHALL stay reviewable: three PRs of roughly equal weight, each under the review-size
  budget, each green on its own.
- S6. The batch SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean.
- S7. No dependency SHALL be added; `go.mod` unchanged (program S15).
- S8. S17 of the program applies to each slice: the remaining Python suite runs after the retirement.
- S9. `catalog/` assets SHALL NOT change in this batch. `catalog/skills/testing-foundation/SKILL.md:28`
  still says `./tests/run.sh runs the Python unittest suite.`, which program S1 makes false when
  batch 16 removes Python from `run.sh`. The port pins the CURRENT text and records the conflict;
  changing it is batch 16's job, with `bin/SHA256SUMS` in the same PR (R-c).
- S10. Comments SHALL stay minimal and in English.

## Census of this batch

Measured on `development` @ `5d091f23`.

| File | Lines | Tests | Category | Transport |
|---|---|---|---|---|
| `tests/test_skills_add.py` | 284 | 17 | a | black box, `cli_path()` |
| `tests/test_skills_list.py` | 301 | 13 | a | black box |
| `tests/test_skills_remove.py` | 411 | 19 | a | black box |
| `tests/test_dep_check.py` | 412 | 12 | a | black box (`doctor`) |
| `tests/test_deps_pinning.py` | 159 | 5 | a | black box (`init`/`sync`) |
| `tests/test_skill_sync_consumer.py` | 107 | 2 | a + static | `bash sync.sh` with a stub binary |
| `tests/test_harness_cli_literacy.py` | 298 | 13 | a, mixed | `invoke` + 4 static reads |
| `tests/test_orca_aware_delegation_skill.py` | 290 | 18 | c | static reads |
| `tests/test_testing_foundation_skill.py` | 49 | 2 | c | static reads |
| **Total** | **2,311** | **101** | | |

Left in their own batches, with reason:

- `test_sync_skills_ownership` (868/38) — sync write containment, not skill content; it also imports
  a helper from `test_hooks_render`.
- `test_sync_agent_leftovers` (408/14) — pruning of a retired agent's artifacts.
- `test_runtime_brief_baseline` (468/9) and `test_runtime_brief_ownership` (440/18) — `AGENTS.md`
  brief rendering; batch 10 (sync and render).
- `test_u2d_native_route_guard` (72/2) — the Python harness self-test; batch 16. It lists
  `test_deps_pinning` but tolerates retired modules through an `is_file` filter, and the retirement
  is verified in S8.
- `test_external_dirs` (~1,227) and `test_docs_drift_fixes` (316/23) — cache layout and defect
  contracts, not this group.

Two program-doc corrections found while measuring:

- `## Log` L4 says the three `openspec/` readers land in "batches 9, 11 and 9". None of them is in
  this group (`bitbucket_pr_flow_recipe`, `change_paths`, `jinna_provider_recipe`), and the roadmap
  puts provider recipes in batch 14. S9 does not close here; the batch numbers belong to the
  re-measured roadmap, not to L4's estimate.
- `test_testing_foundation_skill` pins a sentence that program S1 will falsify (S9 above).

## Slices

### Slice A — the `skills` verb trio

`skills_add` (17), `skills_list` (13), `skills_remove` (19): 996 lines, 49 cases. Most of it is
deletion: `internal/cli/skills_test.go` already replays a frozen differential for all three verbs.

Gaps the census could not match to a Go test, and which slice A must port or explicitly record:

- `skills_add`: the five `--id` traversal/separator refusals (Python `:193`); "native sync never
  executes the `AI_SPECS_GO_BIN` stub" (Python `:241`).
- `skills_list`: the stale legacy copy under `ai-specs/skills/<id>` not counting as installed
  (Python `:186`); the pinned ref rendered.
- `skills_remove`: substring versus superstring ids (Python `:155`); blank lines inside a multiline
  string (Python `:225`); restore after an invalid result (Python `:254`); separator and dot ids
  (Python `:390`).

### Slice B — the dependency layer

`dep_check` (12), `deps_pinning` (5), `skill_sync_consumer` (2): 678 lines, 19 cases. This is where
the real porting is.

- `dep_check`: the doctor-level `recipe-dep` rows exist as unit-level Go tests only. The doctor
  contract (exit 0 on a WARN-only finding, cache unchanged after a passive `github_release` check)
  is not pinned in Go.
- `deps_pinning`: `rev`, the `ref = <sha>` form, V1-versus-V2 content and the lock hashes have no Go
  counterpart; `internal/sync/vendorskills_test.go:195` clones a single-commit fixture, so it cannot
  tell a pin from HEAD.
- `skill_sync_consumer`: nothing in Go reads `sync.sh`; the two verbs it consumes are pinned
  separately.

### Slice C — shipped skill prose

`harness_cli_literacy` (13), `orca_aware_delegation_skill` (18), `testing_foundation_skill` (2):
637 lines, 33 cases. Mostly static reads with one fixed pattern.

- `harness_cli_literacy`: flatten and cleanup have Go counterparts; the `git rm -r --cached`
  guidance, the AGENTS.md pointer and "every `ai-specs <cmd>` named in the skills exists in `help`"
  do not.
- `orca_aware_delegation_skill`: metadata is pinned by `internal/skills/syncmeta_test.go:219`; the
  prose contract (activation boundary, worktree → sync → dispatch, worker never commits, ≤950 words)
  is not.
- `testing_foundation_skill`: nothing in `internal/` reads it.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S3, S4 | Slice A: port the identified gaps, delete the 49 covered cases naming their Go tests | worker | one |
| T2 | S1, S2, S3, S4 | Slice B: port `dep_check`, `deps_pinning` and the `sync.sh` consumer | worker | one |
| T3 | S1, S2, S3, S4 | Slice C: port the prose contracts and the uncovered literacy cases | worker | one |
| T4 | S5, S6, S7, S8 | Verify all three slices, retire the Python sources, grade each PR locally | inline | one |
| T5 | S5, program S11 | Open and merge PRs 9A, 9B, 9C in order on the standing criteria | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | the batch plan's census table matches `wc -l` and `grep -c 'def test_'` on the nine files |
| S2 | case-by-case comparison, recorded per slice in the PR table |
| S3 | every deleted case names the Go test that carries it |
| S4 | every gap in `## Slices` has a Go test, or an explicit recorded decision not to port it |
| S5 | three PRs, each under the review-size budget and green alone |
| S6 | `gofmt -l internal/…`, `go vet`, `go test -count=1 ./cmd/... ./internal/...` |
| S7 | `git diff --stat go.mod` empty |
| S8 | `python3 -m unittest discover -s tests -p 'test_*.py'` after each slice's retirement |
| S9 | `git diff --stat catalog/` empty in all three PRs |

## Log

L1 (verbatim): «Siguiente: lote 8, tests/test_hub_tui.py sobre el harness PTY (RunPTY, nunca
tubería).» — batch 8 completed and merged as #704 before this batch started.

L2 (evidence): the census in `## Census` was measured by one explorer on `development` @ `5d091f23`,
each file read in full; the three duplicate claims in `## Slices` are the explorer's, and T1-T3
re-verify them before deleting anything (S4).

L3 (decision): batch 9 ships as three PRs rather than one. The batch is 101 cases and 2,311 Python
lines; a single PR would be the largest of the program and the least reviewable, and each slice is a
coherent unit a reviewer can hold in one pass.

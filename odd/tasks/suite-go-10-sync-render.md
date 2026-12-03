# Encargo 12 batch 10 — sync and render

Tenth batch. It is ~5× batch 9: the re-measured census is **17 files and 11,117 Python lines**, so it
ships as a sub-program of slices, each with its own PR, in the order the cross-file coupling forces.

## Specs

- S1. The census SHALL be re-measured, not inherited: the roadmap said 15 files of average size; the
  measurement is 17 files and 11,117 lines.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test (program S4).
  The census matched many files by name only; every deletion candidate SHALL be opened before it is
  deleted (program lesson 12, "trust every claim as diff before porting").
- S4. A behaviour the census could not match to a Go test SHALL be ported, not assumed covered.
- S5. Slices SHALL be ordered by the coupling they carry: `test_sync_skills_ownership` imports
  `_hook_recipe_toml` from `test_hooks_render`, so ownership retires before (or with) hooks_render;
  `tests/fixtures/sync-workspace` is read by `test_sync_pipeline` and `test_false_success_fixes`, so it
  goes only when both are retired.
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean, and run
  the remaining Python suite (program S17) after its retirement.
- S7. No dependency SHALL be added; `catalog/` assets SHALL NOT change in this batch.
- S8. Comments minimal and in English.

## Census

Re-measured on `development` @ `402b03ad`.

| File | Lines | Cases | Cat | Slice |
|---|---|---|---|---|
| `test_sync_pipeline.py` | 3,095 | 84 | a | 10E-10H (five by class group) |
| `test_hooks_render.py` | 1,291 | 52 | a + 16 Node boundary | 10D |
| `test_external_dirs.py` | 1,227 | 45 | a | 10J-10K |
| `test_agents_render_brief_fragments.py` | 1,088 | 64 | a | 10L-10M |
| `test_sync_skills_ownership.py` | 868 | 38 | a | 10A |
| `test_runtime_brief_baseline.py` | 468 | 9 | a | 10C |
| `test_init_native.py` | 468 | 12 | b | 10N |
| `test_runtime_brief_ownership.py` | 440 | 18 | a | 10C |
| `test_sync_agent_leftovers.py` | 408 | 14 | a | 10B |
| `test_envrc_scaffold.py` | 375 | 10 | a | 10I |
| `test_false_success_fixes.py` | 331 | 9 | a | 10B |
| `test_agents_md_render_opt_out.py` | 245 | 9 | a | 10C |
| `test_sync_recipe_capture.py` | 207 | 9 | a | 10I |
| `test_init_brief_route.py` | 176 | 3 | b | 10N |
| `test_sync_write_containment.py` | 160 | 3 | a | 10A |
| `test_sync_env_scaffold.py` | 153 | 5 | a | 10I |
| `test_gitignore_root_refresh.py` | 117 | 4 | a | 10I |
| **Total** | **11,117** | **~377** | | |

Out of group, with reason: `test_docs_drift_fixes` (316/23, a mixed CLI-surface bag: help text,
upgrade message, positionals — install/upgrade area), `test_cli_version` (245/16, version policy
through `recipe configure --inspect` — recipe-config area, program L5 still unverified), `test_hub`
(961/32, the hub), `test_worktree_root_propagation` (425, batch 12), `test_release_materialization`
(210/1, the install/release gate).

## Slices

Order is binding (S5). Wave 1 runs 10A, 10B, 10C in parallel on disjoint files.

| Slice | Files | Lines / cases | Why together |
|---|---|---|---|
| **10A** | `sync_skills_ownership`, `sync_write_containment` | 1,028 / 41 | Both are "sync must not write outside the project" and both cut across the same agent-skill paths. Must land before 10D. |
| **10B** | `sync_agent_leftovers`, `false_success_fixes` | 739 / 23 | Pruning of a retired agent's artifacts plus the four "it claimed success and did nothing" cases. |
| **10C** | `runtime_brief_baseline`, `runtime_brief_ownership`, `agents_md_render_opt_out` | 1,153 / 36 | The AGENTS.md brief lifecycle: init writes it, sync preserves or adopts it, `render=false` opts out. |
| 10D | `hooks_render` | 1,291 / 52 | Per-harness hook and MCP ownership; the Node process-boundary cases need a Go home for `tests/fixtures/workspace-context/*.mjs`. |
| 10E-10H | `sync_pipeline`, by class group | 3,095 / 84 | Too large for one review: MCP env rendering; subrepo fan-out and skills; pi/omp and the skill-sync script; auto-binding, hooks, drift, the CLI-version gate. |
| 10I | `envrc_scaffold`, `sync_env_scaffold`, `sync_recipe_capture`, `gitignore_root_refresh` | 852 / 28 | The scaffold and capture layer around sync. |
| 10J-10K | `external_dirs` | 1,227 / 45 | Init/gitignore/lint/vendor/materialize; then leftover cleanup, resolution precedence, orphans, resync. |
| 10L-10M | `agents_render_brief_fragments` | 1,088 / 64 | Substitution, collection and merge; then validation, MCP description, VCS isolation, topology, gate mode. |
| 10N | `init_native`, `init_brief_route` | 644 / 15 | Both golden-driven with their own fixture dirs; two `expectedFailure` tests die with the seam. |

Known Go counterparts to check first, from the census (leads, not verdicts): `internal/sync/agentprune_test.go`,
`internal/sync/syncagent_test.go`, `internal/sync/skillprune_test.go`, `internal/projectcache/writecontain_test.go`,
`internal/sync/agentsrender_test.go`, `internal/sync/briefpolicy_test.go`, `internal/sync/mcprender_ownership_test.go`,
`internal/sync/hooksrender_test.go`, `internal/sync/envscaffold_test.go`, `internal/sync/gitignore_test.go`,
`internal/sync/spine_test.go`, `internal/skills/legacy_differential_test.go`, `internal/cli/init_test.go`,
`internal/hub/hub_test.go`.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2, S3, S4 | 10A ownership and containment | worker | one |
| T2 | S1, S2, S3, S4 | 10B leftovers and false successes | worker | one |
| T3 | S1, S2, S3, S4 | 10C brief lifecycle | worker | one |
| T4 | S6, S7, S8 | Verify each slice on its merged head, S17, gate, merge | inline | one |
| T5 | S1-S5 | 10D, 10E-10H, 10I, 10J-10K, 10L-10M, 10N in later waves | worker | one each |

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and `grep -c 'def test_'` |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion; every lead opened |
| S4 | every gap named in the slice has a Go test or a recorded decision |
| S5 | ownership lands before hooks_render; the `sync-workspace` fixture dies last |
| S6 | `gofmt -l`, `go vet`, `go test -count=1 ./cmd/... ./internal/...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat go.mod catalog/` empty |

## Log

L1 (verbatim): «Siguiente: lote 8, tests/test_hub_tui.py sobre el harness PTY» — batches 8 and 9 are
closed and merged (#704, #705, #706, #707) before this batch starts.

L2 (evidence): census measured read-only on `development` @ `402b03ad`, every file read in full. The
census's Go counterparts are matched partly by name; S3 makes every deletion candidate be opened first.

L3 (decision): batch 10 ships as ~13 PRs. It is 11,117 Python lines and ~377 cases, five times batch 9;
a single PR would be unreviewable, and the coupling in S5 already forces an order.

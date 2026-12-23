# ODD Tasks: worktree-flow-respeta-post-merge

- **Branch:** `fix/worktree-flow-respeta-post-merge` (WT-6, `post-merge-keeps-user-hook`)

## Specs
- S1: "`ai-specs sync` with worktree-flow enabled overwrites a user's own .git/hooks/post-merge with no warning or copy; with core.hooksPath=.husky it overwrites the versioned .husky/post-merge."

## Tasks
- [x] T1 (S1) One materializer for both hooks; post-merge carries the marker
- [x] T2 (S1) Earlier unmarked post-merge bodies are recognised by sha256, on sync and on disable
- [x] T3 (S1) A symlinked hook is preserved, not resolved by git and written through
- [x] T4 (S1) Docs, CHANGELOG and spec delta
- [x] T5 (S1) Review R1: the opt-in names `.husky/<hook>` under husky 9 and a line that does not cut the user's hook short

## Log
- L1: Tests first, in Docker: `go test ./internal/sync -run PostMerge` failed (user hook overwritten, earlier hooks left on disable).
- L2: `git rev-parse --git-path hooks/post-merge` returns a link's target, so only the hooks directory is asked of git.
- L3: After the fix, in Docker: `internal/sync`, `cli`, `doctor`, `schema`, `specs`, `gates` and the gate module pass; `blackbox` fails only its four known offline cases (`TestE2ECatalogMCPMatrix*` twice, `TestSpGuardPortAutoBindingWithoutExplicitBindings`, `TestSpSubPortSyncRendersRichBriefFromManifest`)
- L4: Review R1: in husky 9 `_/<hook>` sources `_/h`, which ends in `exit`, so a line added there never runs. The test uses husky 9.1.7's wrapper, follows the printed line and does a real merge; it failed before the fix.
- L5: The line is no longer `exec …`: before the user's own `exec` it would replace the rest of the hook. `|| true` because husky runs the hook with `sh -e`.

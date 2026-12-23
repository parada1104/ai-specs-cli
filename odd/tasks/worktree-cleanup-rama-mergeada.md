# ODD Tasks: worktree-cleanup-rama-mergeada

- **Branch:** `fix/worktree-cleanup-rama-mergeada` (follows #832)

## Specs
- S1: "una rama ya mergeada y su worktree se borran": the remote branch goes when the integration branch of that remote contains its live tip, whoever pushed it (delta: `worktree-flow`).

## Tasks
- [x] T1 (S1) Grade the live remote tip against the live remote base; drop the pushed-from-this-clone condition
- [x] T2 (S1) Docs, CHANGELOG and spec delta

## Log
- L1: Tests first, in Docker: a merged branch someone else created, and one with a colleague's later commit merged by squash or merge commit, stayed on the remote. Both go now. Unmerged or unfetched commits still keep the branch.
- L2: The dropped condition also kept two things containment does not, reproduced before dropping it: a long-lived shared branch (`release/2.0`) worked on in a worktree and merged, and a merged name that someone reuses for a new branch with no commits yet. Both are deleted now; no commit is lost, the ref is.

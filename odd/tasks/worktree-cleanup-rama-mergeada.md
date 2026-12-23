# ODD Tasks: worktree-cleanup-rama-mergeada

- **Branch:** `fix/worktree-cleanup-rama-mergeada` (follows #832)

## Specs
- S1: "una rama ya mergeada y su worktree se borran": the remote branch goes when the integration branch of that remote has its live tip in its history, whoever pushed it (delta: `worktree-flow`).
- S2: No commit of someone else is deleted because its content happens to match the base (delta: `worktree-flow`).

## Tasks
- [x] T1 (S1) Skip the pushed-from-this-clone condition when the remote tip is an ancestor of the remote base
- [x] T2 (S1) Docs, CHANGELOG and spec delta
- [x] T3 (S2) Keep that condition after a squash or a rebase

## Log
- L1: Tests first, in Docker: a merged branch someone else created, and one with a colleague's later commit merged by a merge commit, stayed on the remote. Both go now. Unmerged or unfetched commits still keep the branch.
- L2: The condition also kept two things ancestry does not, reproduced before relaxing it: a long-lived shared branch (`release/2.0`) worked on in a worktree and merged, and a merged name that someone reuses for a new branch with no commits yet. Both are deleted now; no commit is lost, the ref is.
- L3: Review R1: the first version accepted every merge proof for anyone's tip, and lost a colleague's commit that undid part of a squashed branch. Reproduced, with a third variant: a change made and undone in the same range.
- L4: Comparing the paths of `record.sha...tip` with the base was discarded: that third variant leaves no path to compare. Only ancestry relaxes the condition.

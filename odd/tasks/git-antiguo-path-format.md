# ODD Tasks: git-antiguo-path-format

- **Branch:** `fix/git-antiguo-path-format`

## Specs
- S1: On git older than 2.31 (Ubuntu 20.04), `rev-parse --path-format=…` echoes the option and exits 0, so sync wrote the hooks to a junk directory in the project root and the common directory resolved to a junk path (delta: `worktree-flow`).

## Tasks
- [x] T1 (S1) One reader drops the echoed line, used at every `--path-format` call
- [x] T2 (S1) Tests with a git that echoes the option, and a run on Ubuntu 20.04 with git 2.25.1
- [x] T3 (S1) CHANGELOG and spec delta

## Log
- L1: Before the fix, on Ubuntu 20.04 with git 2.25.1: sync exits 0, no hook in `.git/hooks`, two junk entries in the root, no witness in `.git/ai-specs`, a merge cleans nothing and `worktree-gate` returns 0 for a write on `main`. After it, all of them are right.
- L2: The common directory was affected too, not only the hooks: every checkout looked like a linked worktree, so the gate allowed the write.
- L3: Old git also answers with a path relative to the physical directory. Joined to a symlinked one it was wrong, and `TestDecideCentralPlanningSymlinkEscapeRejected` failed on 2.25 until `gitpath.Absolute` resolved the directory first.
- L4: The gate module and `internal/{sync,doctor,planbuild,tracker,gates,cli}` were run on git 2.25.1 with `init -b` translated. What still fails there is in the tests: five read `--path-format` themselves and two compare modes under the container's umask.
- L5: The declared minimum stays at git 2.31; sync already warns below it.
- L6: Once #832 was in the epic, its `containedWorktree` was the seventh call: with that git a merged worktree with a submodule was never removed. Same reader, with a test that failed before.

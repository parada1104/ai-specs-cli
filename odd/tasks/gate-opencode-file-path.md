# ODD Tasks: gate-opencode-file-path

- **Branch:** `fix/gate-opencode-file-path` (WT-7, `gate-reads-opencode-file-path`)

## Specs
- S1: The gates read `tool_input.filePath` after `file_path` and `notebook_path` (deltas: `runtime-hook-distribution`, `worktree-flow`).

## Tasks
- [x] T1 (S1) Worktree gate, plan-build gate and tracker gate parsers read `filePath`, with tests
- [ ] T2 OpenCode `apply_patch` is outside the gate matchers: separate gap, not fixed here

## Log
- L1: Before the fix, in Docker, the parser tables and the three verb tests failed: `worktree-gate` returned 0 for `edit` and `write` on `main`.
- L2: `TestOpenCodePluginEventIsRefusedOnAProtectedBranch` runs the generated plugin and needs node: it skips without it. Run in Docker with node 22: it fails without the fix and passes with it.

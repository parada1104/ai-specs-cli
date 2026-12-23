# ODD Tasks: gate-opencode-file-path

- **Branch:** `fix/gate-opencode-file-path` (WT-7, `gate-reads-opencode-file-path`)

## Specs
- S1: The gates read `tool_input.filePath` after `file_path` and `notebook_path` (deltas: `runtime-hook-distribution`, `worktree-flow`).
- S2: The generated OpenCode plugin fires for `apply_patch` and `patch`, and the gates grade every file in `tool_input.patchText` (same deltas).

## Tasks
- [x] T1 (S1) Worktree gate, plan-build gate and tracker gate parsers read `filePath`, with tests
- [x] T2 (S2) `apply_patch` and `patch` reach the three gates: plugin matcher, one patch reader, every target graded

## Log
- L1: Before the fix, in Docker, the parser tables and the three verb tests failed: `worktree-gate` returned 0 for `edit` and `write` on `main`.
- L2: `TestOpenCodePluginEventIsRefusedOnAProtectedBranch` runs the generated plugin and needs node: it skips without it. Run in Docker with node 22: it fails without the fix and passes with it.
- L3: OpenCode 1.19.6 registers `apply_patch` and its `dev` branch `patch`, both with `patchText` as the only argument; 1.19.6 gives `gpt-*` models (not gpt-4 or oss) `apply_patch` and withholds `edit` and `write`.
- L4: The matcher is widened in the OpenCode renderer, not in the recipes, so the other harnesses' wiring does not change. The matcher is written into the plugin, so this part needs a sync.
- L5: Before the fix, in Docker, the three verb tests returned no refusal for either tool and the plugin did not spawn the gate.

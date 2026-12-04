# Legacy artifacts

Retired provider material, kept for reference only. No CLI command, gate or test reads these files.

- `openspec-config.yaml` — the preserved OpenSpec provider config (formerly `openspec/config.yaml`).
- The retired `openspec/` tree of this repository (732 files, last change folder 2026-07-31) was removed from the working tree on 2026-12-02. Its full history stays in git: `git log --diff-filter=D -- openspec/`. OpenSpec mode itself is still supported for other projects; only this repository's copy is gone.
- Two artifacts were kept, because Go tests assert on their content. They now live in `internal/blackbox/testdata/` (`bitbucket-bb-cli-alignment-apply-progress.md`, `jinna_mcp_recipe_design.md`) and the `openspec/` tree is gone. `TestBitbucketPrFlowPort*` and `TestChangePathsPortRealBitbucketArtifactResolvesAndIsClean` read the first; `TestJinnaPort*` reads the second. A missing copy fails those tests.

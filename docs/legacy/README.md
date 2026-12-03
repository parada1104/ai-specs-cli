# Legacy artifacts

Retired provider material, kept for reference only. No CLI command, gate or test reads these files.

- `openspec-config.yaml` — the preserved OpenSpec provider config (formerly `openspec/config.yaml`).
- The retired `openspec/` tree of this repository (732 files, last change folder 2026-07-31) was removed from the working tree on 2026-12-02. Its full history stays in git: `git log --diff-filter=D -- openspec/`. OpenSpec mode itself is still supported for other projects; only this repository's copy is gone.
- Two artifacts stay, because the test suite still reads them as real files: `openspec/changes/archive/2026-09-07-bitbucket-bb-cli-alignment/apply-progress.md` and `openspec/changes/archive/2026-09-11-jinna-mcp-recipe/design.md`. Three tests assert on their content (`tests/test_change_paths.py`, `tests/test_bitbucket_pr_flow_recipe.py`, `tests/test_jinna_provider_recipe.py`); deleting them would have deleted those checks instead of reducing the tree.

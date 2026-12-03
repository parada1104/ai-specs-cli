# archived: specs-sync-render

- date: 2026-12-02

## domains

### cli-version-contract

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: Installed CLI version resolution, Lock file meta section

### release-materialization

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: Worktree gate evidence comes from the candidate CLI

### rules-audit

- promotion: e22ab5efee6dc487a739ff9e93885951f170cec0
- modified: Inventory scope, Read-only invariant, Mode detection, Plan deliverable, Bundled command distribution

### runtime-brief-rendering

- promotion: e22ab5efee6dc487a739ff9e93885951f170cec0
- modified: Brief sections rendered from [brief] table, Structured fields resolved from --resolved-config, Capability-binding lookup names the provider recipe, VCS provider bullet uses binding recipe id, MCP env secrets redacted, --preserve-if-runtime-brief escape hatch preserved, Subrepos receive enriched output, Default template pre-enables session-context recipe, init renders a non-empty AGENTS.md immediately, init→sync idempotency, Fragment deduplication on additional recipe enable, [brief].render manifest opt-out disables AGENTS.md writes, Precedence of render flag over marker and per-section modes, Observability when render is disabled, Recipe fragments merged into brief sections, Merge order follows manifest enabled declaration order, Fragment deduplication, APPEND default and REPLACE opt-in per section, {config.KEY} substitution in fragment text, mcp_descriptions override-fills-gap rule in renderer, brief_fragments included in resolved-config.json per recipe, Backward compatibility — existing behaviors preserved, Harness CLI literacy pointer

### runtime-hook-distribution

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: CLI-served recipe hooks wire the CLI verb, Script materialization, Direct rendering for the exit-code-native harness (Claude), Adapter rendering for non-native harnesses (Cursor, OpenCode, Pi, Omp), Config values flow to hooks

### sync-hooks

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: Hook execution during sync

### sync-lock

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: Lock is a provenance stamp, Ownership records for generated artifacts

### sync-output-verbosity

- promotion: e22ab5efee6dc487a739ff9e93885951f170cec0
- modified: Verbose propagates through public-root fan-out, Nested runs do not repeat the banner, Fan-out terminates after dispatching children, `run_step` restores errexit only after its own cleanup, every capture block restores errexit after its own cleanup, a temporary-file failure names itself

### upgrade-command

- promotion: 511e902259abe09f584057e02e2948993d337a82
- modified: Binary install upgrade, Command availability and help, Detection of a valid global install, Pre-flight checks, Fast-forward upgrade, Dry-run mode behavior, Symlink integrity check, Compact upgrade output by default, Narrowed global installation

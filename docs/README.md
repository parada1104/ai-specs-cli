# ai-specs Documentation Index

Single navigable map of reference documentation, catalog recipes, workflow contracts, and operational guides for `ai-specs`.

## Getting started & core references

| Document | Covers |
|----------|--------|
| [`README.md`](../README.md) | Install, quick start, interactive hub, CLI summary, key concepts, and repo layout |
| [`docs/migration-0x-to-1.0.md`](migration-0x-to-1.0.md) | **Upgrading `0.x → 1.0.0`:** command symlinks, `overrides/` → `[[provides.user_files]]`, `vcs-flow`/`tracker-flow` templates, folded `jinna`, `jira` MCP v2, `antigravity`, and `--close --base` |
| [`CHANGELOG.md`](../CHANGELOG.md) | Release history and version-to-version migration notes |
| [`docs/ai-specs-toml.md`](ai-specs-toml.md) | Canonical `ai-specs/ai-specs.toml` manifest schema, `[project]`, `[agents]`, `[[deps]]`, `[mcp.<name>]`, `[recipes.<id>]`, `[[bindings]]`, `[tool]`, and env scaffolding |
| [`docs/skills-by-agent.md`](skills-by-agent.md) | Which agents receive project skills from `sync`, where, and how they read `AGENTS.md` |
| [`docs/mcp-distribution.md`](mcp-distribution.md) | How `[mcp.<name>]` entries render into each agent's native config file (incl. `antigravity` and timeout unit notes) |
| [`docs/bundled-merge-rules.md`](bundled-merge-rules.md) | SHA-256 lock-backed merge behavior for bundled and vendored skills |

## Capabilities & shipped catalog (8 recipes)

| Document | Covers |
|----------|--------|
| [`docs/capabilities.md`](capabilities.md) | Capability model, `vcs-pr-flow` baseline, Tracker Ledger port, and Worktree domain port |
| [`docs/recipes-catalog.md`](recipes-catalog.md) | Full catalog guide, agent-assisted `recipe configure`, `recipe files`, CLI prerequisites, and migration notes |
| [`docs/recipe-schema.md`](recipe-schema.md) | Canonical `recipe.toml` schema (`[[capabilities]]`, `[[deps.cli]]`, `[config]`, `[[provides.mcp]]`, `[[provides.user_files]]`, `when_config`) |

| Recipe | Tier | Capability | Transport / MCP | README |
|--------|------|------------|-----------------|--------|
| `plan-build-flow` | Foundational | `plan-build-flow` | Ambient skill + CLI-served `plan-build-gate` | [`catalog/recipes/plan-build-flow/README.md`](../catalog/recipes/plan-build-flow/README.md) |
| `worktree-flow` | Foundational | `worktree-isolation`, `worktree-cleanup` | `git` + CLI-served `worktree-gate` | [`catalog/recipes/worktree-flow/README.md`](../catalog/recipes/worktree-flow/README.md) |
| `vcs-flow` | Specific | `vcs-pr-flow` | `gh` (`github`), `glab` + `jq` (`gitlab`), or Atlassian Remote MCP v2 HTTP OAuth 2.1 DCR (`bitbucket`) | [`catalog/recipes/vcs-flow/README.md`](../catalog/recipes/vcs-flow/README.md) |
| `tracker-flow` | Specific | `tracker` | HTTP OAuth (`trello`, `linear`, `jinna`, `jira`) + unified ledger | [`catalog/recipes/tracker-flow/README.md`](../catalog/recipes/tracker-flow/README.md) |
| `vault-canonical-store` | Specific | `canonical-store` | Obsidian CLI (`ai-specs vault`) + optional `vault-canonical` MCP (`mcp = true`) | [`catalog/recipes/vault-canonical-store/README.md`](../catalog/recipes/vault-canonical-store/README.md) |
| `playwright-ui-flow` | Specific | `ui-browser-testing` | `npx` Playwright CLI + optional `playwright` MCP (`mcp = true`) | [`catalog/recipes/playwright-ui-flow/README.md`](../catalog/recipes/playwright-ui-flow/README.md) |
| `engram-memory` | Specific | `memory` | Engram's own integration, installed by `ai-specs setup` | [`catalog/recipes/engram-memory/README.md`](../catalog/recipes/engram-memory/README.md) |
| `mcp-gateway` | Specific | — | Opt-in managed MetaMCP gateway | [`catalog/recipes/mcp-gateway/README.md`](../catalog/recipes/mcp-gateway/README.md) |

Retired recipes (no longer in the catalog; see migration notes in [`docs/recipes-catalog.md`](recipes-catalog.md) and each replacement README): `session-context` (now core bundled skills), `tdd-flow` (use `[project].test_command` and `ai-specs verify`), `git-pr-flow` / `gitlab-mr-flow` / `bitbucket-pr-flow` (unified in `vcs-flow`), `trello-mcp-workflow` (replaced by `tracker-flow`), `jinna-mcp-recipe` (folded into `tracker-flow` under `provider = "jinna"`), and `playwright-mcp` (merged into `playwright-ui-flow` with `mcp = true`).

## Workflows, hooks, delivery & verification

| Document | Covers |
|----------|--------|
| [`docs/machine-setup.md`](machine-setup.md) | `ai-specs setup`: the global `ai-specs` skill and Engram memory in your coding agents |
| [`docs/runtime-hooks.md`](runtime-hooks.md) | Portable `[[provides.hooks]]` adapters, `worktree-gate`, `tracker-card-gate`, and unified ledger checkpoints (`<git-common-dir>/ai-specs/ledger/state.json`) |
| [`docs/archive-flow.md`](archive-flow.md) | Local pre-PR archive flow (`odd/changes/archive/` and `ai-specs changes finish`) |
| [`docs/artifact-scope.md`](artifact-scope.md) | Moving ODD artifacts into subrepos under `[project].artifact_scope = "subrepo"` |
| [`docs/verify-receipt.md`](verify-receipt.md) | `ai-specs verify` commit-bound test receipts replacing self-reported `## Verification` rows |

## Operational guides & testing

| Document | Covers |
|----------|--------|
| [`docs/ai/runtime-brief-ownership.md`](ai/runtime-brief-ownership.md) | What `AGENTS.md` is made of, who maintains it, and what happens to a hand-written one |
| [`docs/ai/troubleshooting.md`](ai/troubleshooting.md) | Common manifest validation and sync issues |
| [`docs/ai/examples/minimal-manifest.toml`](ai/examples/minimal-manifest.toml) | Minimal valid `ai-specs.toml` example |
| [`docs/troubleshooting-launcher-self-heal.md`](troubleshooting-launcher-self-heal.md) | Native binary self-healing, `bin/SHA256SUMS` trust root, and env overrides |
| [`docs/acceptance.md`](acceptance.md) | Acceptance scenarios by risk zone: what to try for a change, how to run it, and what CI runs |
| [`docs/scenario-tests.md`](scenario-tests.md) | Hermetic end-to-end bash scenarios under `tests/scenarios/` |
| [`tests/evals/README.md`](../tests/evals/README.md) | Recipe behavior evals (dry and live runners across all 7 recipes + `assisted-configure`) |

## Architecture & historical records

| Document | Covers |
|----------|--------|
| [`docs/go-adr/0001-cli-framework.md`](go-adr/0001-cli-framework.md) | ADR: stdlib `flag` + explicit dispatch |
| [`docs/go-adr/0002-toml-line-editor.md`](go-adr/0002-toml-line-editor.md) | ADR: purpose-built TOML reader + line/segment editor |
| [`docs/go-migration-parity-contract.md`](go-migration-parity-contract.md) | Historical CLI parity baseline for the Go single-binary migration |
| [`docs/go-migration-orchestration-handoff.md`](go-migration-orchestration-handoff.md) | Historical handoff from the Go single-binary migration epic |
| [`docs/legacy/README.md`](legacy/README.md) | Retired provider reference artifacts kept for context |

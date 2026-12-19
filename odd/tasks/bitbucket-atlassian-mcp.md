# bitbucket-atlassian-mcp: Migrate vcs-flow (bitbucket) to Atlassian Remote MCP v2

Item `item:407` ("ai-specs-cli: migrar Bitbucket (vcs-flow) al MCP oficial de Atlassian v2").
Branch `feat/bitbucket-atlassian-mcp` from `origin/development`.

## Specs

- S1: Remove `@pilatos/bitbucket-cli` (`bb`) from `vcs-flow` `[[deps.cli]]` and provision Atlassian Remote MCP v2 (`id = "bitbucket"`, `type = "http"`, `url = "https://mcp.atlassian.com/v2/mcp"`, `timeout = 30000`, `when_config = { provider = "bitbucket" }`, no `oauth` block, no `$VAR`).
- S2: Update `[[provides.brief.mcp_descriptions]]`, `[config.provider].help_text`, `[provides.brief].workflow_rules`, and `internal/sync/agentsrender.go` so `provider = "bitbucket"` describes Atlassian Remote MCP v2 instead of `bb` CLI.
- S3: Verify and test pure HTTP OAuth 2.1 DCR rendering across all runtimes (`claude`, `pi`, `opencode`, `codex`, `cursor`, `omp`) and managed MetaMCP gateway (`metamcp`).
- S4: Rewrite `catalog/recipes/vcs-flow/skills/vcs-merge-workflow/adapters/bitbucket.md` around the live-verified Atlassian Remote MCP v2 contract (verified against `nnodes/desafio-nnodes` on 2026-12-19) and update `SKILL.md`, `pr-create.md`, `README.md`, `docs/recipes-catalog.md`, and `odd/specs/vcs-pr-flow/spec.md`.
- S5: Keep `catalog/recipes/worktree-flow/gate/runner/vcs_probe.go`'s optional fail-open `bb` CLI probe intact.
- S6: Update tests, goldens (`schema_golden.json`), doctor coverage, and offline eval scenarios; rebuild binaries and verify `bin/SHA256SUMS`; pass Docker `golang:1.24.13-bookworm` verification and `ai-specs gates premerge`.

## Tasks

- [x] T1 [S1,S2] Update `catalog/recipes/vcs-flow/recipe.toml` and `internal/sync/agentsrender.go` to replace `bb` CLI with Atlassian Remote MCP v2.
- [x] T2 [S3] Verify `internal/sync/mcprender.go` and `internal/sync/metamcpmanaged.go` for pure HTTP OAuth 2.1 DCR rendering and add `internal/sync/bitbucketmcp_test.go`.
- [x] T3 [S4] Rewrite `adapters/bitbucket.md` and update `SKILL.md`, `pr-create.md`, `README.md`, `docs/recipes-catalog.md`, and `odd/specs/vcs-pr-flow/spec.md`.
- [x] T4 [S5,S6] Update blackbox/sync/doctor tests, offline eval scenarios, `schema_golden.json`, and archive ODD delta.
- [x] T5 [S6] Rebuild binaries and verify `scripts/verify-cli-sums.sh`, `go vet`, `go test`, `./tests/run.sh`, and `ai-specs gates premerge` in Docker `golang:1.24.13-bookworm`.

## Log

- L1: Branch `feat/bitbucket-atlassian-mcp` created from `origin/development` (`611d9120`).
- L2: Verified `internal/sync/mcprender.go` and `internal/sync/metamcpmanaged.go`: a pure HTTP OAuth 2.1 DCR preset (`type = "http"`, literal URL, no `oauth` block, no `$VAR`) renders directly on all six runtimes (`claude`, `pi`, `cursor`, `omp`, `opencode` as `type: "remote"`, `codex` as TOML `[mcp_servers.bitbucket]`) with zero omission warnings, and passes cleanly into the managed MetaMCP gateway as `STREAMABLE_HTTP` with empty headers.
- L3: Kept `catalog/recipes/worktree-flow/gate/runner/vcs_probe.go` optional fail-open `bb` CLI probe intact.
- L4: Live-verified Atlassian Remote MCP v2 contract against `nnodes/desafio-nnodes` (2026-12-19) recorded in `adapters/bitbucket.md`; no live Bitbucket mutation run during this change.

# Task: Migrate `tracker-flow` (`provider = "trello"` & `provider = "linear"`) to native HTTP OAuth 2.1 DCR

- **Item**: `item:406`
- **Branch**: `feat/trello-atlassian-mcp`
- **Scope**:
  - Migrate `provider = "trello"` from `@delorenj/mcp-server-trello@1.8.1` (`npx` + `TRELLO_API_KEY` + `TRELLO_TOKEN`) to Atlassian's official Trello Remote MCP (`https://mcp.trello.com/v1`, Streamable HTTP + OAuth 2.1 DCR).
  - Migrate `provider = "linear"` (approved scope expansion) from `npx -y mcp-remote@0.18.3 https://mcp.linear.app/mcp` to Linear's official Streamable HTTP Remote MCP (`https://mcp.linear.app/mcp`, OAuth 2.1 DCR).
  - Remove ALL `[[deps.cli]]` (`npx`) entries from `tracker-flow` across all three providers (`trello`, `linear`, `jinna`).

## Checklist

- [x] Update `catalog/recipes/tracker-flow/recipe.toml`: remove both `[[deps.cli]]` (`npx`) entries, convert `trello` and `linear` `[[provides.mcp]]` presets to `type = "http"` with zero `env`/`oauth`, update `[config.board_id]` regex + `help_text`, update `[config.board_isolation]` (`forbidden_tools` / `restricted_tools`), and update `[[provides.brief.mcp_descriptions]]`.
- [x] Update `internal/sync/hooksrunner.go`: replace shortLink rejection with bare legacy 24-hex objectId migration error naming the formats accepted by `https://mcp.trello.com/v1` (keep `hooksIsAlnum` reused by `materialize_loop.go`).
- [x] Rewrite `catalog/recipes/tracker-flow/skills/tracker-flow/adapters/trello.md` around the verified stateless `https://mcp.trello.com/v1` contract (session board resolution, exact domain tool/action mapping, forbidden/restricted tools, card board ARI validation).
- [x] Update `catalog/recipes/tracker-flow/skills/tracker-flow/adapters/linear.md` and `adapters/jinna.md`: native HTTP OAuth 2.1 DCR prerequisites for Linear, and align reconcile notes with `[config.reconcile_providers.{linear,jinna}]`.
- [x] Update `SKILL.md`, `commands/tracker-workflow.md`, `init.md`, `README.md`, `docs/recipes-catalog.md`, `docs/recipe-schema.md`, and `odd/specs/{tracker-flow,trello-card-linking,trello-progress-comment,trello-session-bootstrap,trello-state-sync}/spec.md`.
- [x] Add `internal/sync/tracker_flow_http_mcp_test.go` verifying clean HTTP rendering of both `trello` and `linear` across `claude`, `pi`, `opencode`, `cursor`, `codex`, and `metamcp`.
- [x] Update affected unit/blackbox tests, `internal/schema/testdata/schema_golden.json`, `tests/parity/goldens/`, eval scenarios, and `tests/scenarios/{change_status_flow,ledger_cleanup_flow}.sh`.
- [x] Rebuild CLI binaries and regenerate `bin/SHA256SUMS` inside Docker `golang:1.24.13-bookworm`.
- [x] Archive ODD change under `odd/changes/archive/2026-12-19-trello-atlassian-mcp/archived.md`.

## Notes

- No live Trello or Linear writes were executed.
- `https://mcp.linear.app/.well-known/oauth-authorization-server` verified live (`2026-12-19`): supports Streamable HTTP + OAuth 2.1 DCR (`https://mcp.linear.app/register`), PKCE `S256`, `token_endpoint_auth_methods_supported` including `"none"`, scopes `read`/`write`.
- This repository's own `ai-specs/ai-specs.toml` and `AGENTS.md` were updated to canonical shortLink `BTfTuT6W` (live-verified against `https://mcp.trello.com/v1`: `https://trello.com/b/BTfTuT6W/ai-specs-cli`, ARI `ari:cloud:trello::board/workspace/6123c16ae54d893947d6b267/69ec097f13e2d38ecd89a557`), and `ai-specs.env.example` no longer lists `TRELLO_API_KEY` or `TRELLO_TOKEN`.

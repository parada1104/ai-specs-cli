# Task: everything ai-specs configures works without direnv

- **Branch**: `feat/env-sin-direnv` → stacked on `feat/gateway-metamcp-only` → `epic/host-deps-sin-direnv` (block C of 3)
- **Card**: https://trello.com/c/Wg35x0zH
- **Delta**: `odd/changes/env-sin-direnv/specs/` (mcp-env-rendering, harness-env-scaffold, project-doctor, recipe-cli-deps, jinna-mcp-recipe, vault-canonical-store, mcp-gateway, sync-output-verbosity)

## Decisions

- Precedence stays: process environment > `ai-specs.env` (worktree, then primary) > `ai-specs credentials`.
- An MCP entry that references variables, or configures an OAuth client, is rendered for every agent as a stdio server: `<ai-specs> mcp run <name> --root <project>`. The generated file never holds a value. Entries without variables render as before.
- Local servers: the binary resolves the variables and replaces itself with the server.
- HTTP servers: the binary bridges stdio to Streamable HTTP, with headers or OAuth. Login is explicit (`ai-specs mcp login <name>`); tokens live encrypted beside the global credentials. A `tools/call` is never sent twice.
- Not bridged, with a notice: secret-looking variables in the command line (never put a secret in process arguments) and the retired SSE transport.
- New projects get no `.envrc`. An existing `.envrc` is never edited nor removed: its managed block also loads the application's `.env`, and doctor says so.

## Checklist

- [x] T1 bridge and launcher prototype against mock servers (header key, local stdio, OAuth with a confidential client).
- [x] T2 matrix with the real agent CLIs, clean environment (Linux container; the interactive screens and a macOS Dock launch were not run).
- [x] T3 sync, wizard, doctor, messages and docs stop asking for direnv; per-runtime OAuth/env rendering removed.
- [x] T4 bridge tests (sessions, renewals, streams, OAuth, no secret in output).
- [x] T5 validate in containers; new and existing project; SHA256SUMS; specs promoted.
- [x] T6 follow-ups of the review of #822: `glab` login behind an SSH alias; an own older copy in `~/.local/bin` that would hide the apt one. And of #823: a failed close of MetaMCP registration is retried by the next `gateway up`.
- [x] T7 `sync` on Alpine/BusyBox (`mktemp` templates), found while reviewing #823; already present in 1.0.0.

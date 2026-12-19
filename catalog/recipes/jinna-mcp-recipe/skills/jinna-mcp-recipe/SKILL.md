---
name: jinna-mcp-recipe
description: Use OpenProject's native streamable MCP endpoint through ai-specs; configure the OAuth client environment references and keep the no-replay boundary explicit.
license: MIT
metadata:
  author: ai-specs
  version: "2.0"
  scope: runtime
  auto_invoke:
    - "Using the OpenProject MCP"
    - "Configuring jinna-mcp-recipe"
    - "Troubleshooting the OpenProject OAuth login"
---

# OpenProject MCP (native, HTTP + OAuth)

## Boundary

- **OpenProject:** the Self-Hosted instance at `OPENPROJECT_BASE_URL`. Its own streamable MCP endpoint is `${OPENPROJECT_BASE_URL}/mcp` (OpenProject 17.2+ Enterprise add-on, 18.0+ Community; enabled under Administration > AI > MCP).
- **MCP server:** `jinna`, an HTTP entry. No local executable, no stdio server, no transport mode.
- **Auth:** OAuth with the client ID and secret of a confidential application the person created (scope `mcp`, redirect URI `http://localhost:8787/callback`).

## Rules

- Never assume OpenProject or a `jinna` binary is installed locally. Do not look for one.
- Environment values are references only: `OPENPROJECT_BASE_URL`, `OPENPROJECT_OAUTH_CLIENT_ID`, `OPENPROJECT_OAUTH_CLIENT_SECRET`. Never write real values into the manifest, generated runtime files, MCP arguments, documentation, or logs.
- Claude Code, Codex and Pi get no `jinna` entry from `ai-specs sync` (one warning each). Claude Code is registered once with `claude mcp add-json --client-secret` (the command is in the README); Pi and Codex need the entry added by hand with a literal URL and client ID. Cursor, OpenCode and Oh My Pi read the `${...}`/`{env:...}` references that `ai-specs sync` renders.
- The `jinna` server's tool calls go once through the OpenProject endpoint. Do not automatically proxy, switch, or replay writes. There is one endpoint: no endpoint switching, no write replay and no automatic retries.
- A `mode` key left in `[recipes.jinna-mcp-recipe.config]` is ignored.

## Diagnostics

`ai-specs sync` and `ai-specs doctor` are local materialization checks; they do not contact OpenProject. The MCP timeout (30 seconds) bounds the HTTP session. It is not the remote OpenProject API SLA: a slow self-hosted instance can still exceed it.

When the server is unavailable or login fails, report the exact runtime error and the missing setting (base URL, client ID, client secret, or the OAuth application's scope or redirect URI). A Claude Code login made with a wrong client ID stays stored: have the person run `claude mcp logout jinna`, then register again. Do not work around it through another endpoint.

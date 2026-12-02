---
name: mcp-gateway
description: >
  Use and troubleshoot the opt-in MCP gateway entry (Executor or Composio)
  that the mcp-gateway recipe materializes.
license: MIT
metadata:
  author: ai-specs
  version: "1.0"
  scope: runtime
  auto_invoke:
    - "Configuring or debugging the MCP gateway (Executor, Composio)"
---

# MCP Gateway

The `mcp-gateway` recipe generates one `[mcp.<server_name>]` http entry
(default name `gateway`) from `[recipes.mcp-gateway.config]`. Nothing is enabled
by default.

## Config

- `provider`: `executor` (local), `executor-cloud`, `composio` or `custom`.
- `url`: optional endpoint; mandatory for `custom`.
- `auth_env`: the **name** of the env variable holding the credential. The value
  lives in `ai-specs.env`, never in `ai-specs.toml`.
- `server_name`: entry name, default `gateway`.

## Credentials (names only, never values)

- Executor Cloud / self-host: personal access token (PAT). Local: the Local
  server key. Endpoints: `https://mcp.executor.sh/mcp` (cloud),
  `http://127.0.0.1:4312/mcp` (local default), `<host>/mcp` (self-host, use
  `custom`). Header: `Authorization: Bearer`.
- Composio: consumer key `ck_...` from Dashboard → For You → AI Clients.
  Endpoint `https://connect.composio.dev/mcp`, header `x-consumer-api-key`.
  Browser OAuth is also possible.

## Troubleshooting

- `ai-specs doctor` WARN on `auth_env`: add the variable to `ai-specs.env`, then
  run `ai-specs configure-recipes`.
- The entry is missing: a hand-written `[mcp.<server_name>]` in the manifest
  wins; sync reports the skip.
- Never paste a credential into the manifest, chat, or generated files.

## Manual equivalent

```toml
[mcp.gateway]
type = "http"
url = "https://mcp.executor.sh/mcp"
headers = { Authorization = "Bearer ${EXECUTOR_TOKEN}" }
```

# OpenProject Provider MCP

`jinna-mcp-recipe` connects AI Specs to **OpenProject's own streamable MCP endpoint** over HTTP. It no longer installs or runs a local CLI: there is no `jinna` binary, no stdio server, and no transport mode.

The recipe registers one MCP server, `jinna`, that points at `${OPENPROJECT_BASE_URL}/mcp` and authenticates with OAuth.

## Requirements

- OpenProject 17.2 or later with the Enterprise add-on, or 18.0 or later (Community). An administrator enables the MCP server under **Administration > AI > MCP**.
- An OAuth application that each person creates in their own OpenProject under **Administration > Authentication > OAuth applications**:
  - confidential client;
  - scope `mcp`;
  - redirect URI `http://localhost:8787/callback`.

OpenProject does not support dynamic client registration yet, so the client ID and secret must be pre-registered.

## Environment

Configure these in `ai-specs.env` (or the equivalent local environment mechanism). Never commit real values.

```sh
export OPENPROJECT_BASE_URL="https://openproject.example.com"
export OPENPROJECT_OAUTH_CLIENT_ID="<client-id>"
export OPENPROJECT_OAUTH_CLIENT_SECRET="<client-secret>"
```

`OPENPROJECT_BASE_URL` names the instance; the client ID and secret are the only credentials. The generated `ai-specs.env.example` lists exactly these three variables.

## Setup

```sh
ai-specs recipe add jinna-mcp-recipe
ai-specs sync
```

Then, for Claude Code, register the server once with the secret (Claude Code reads it only from the command line, not from `.mcp.json`):

```sh
claude mcp add --transport http --scope local --client-id "$OPENPROJECT_OAUTH_CLIENT_ID" --client-secret --callback-port 8787 jinna "$OPENPROJECT_BASE_URL/mcp"
```

The first use of the `jinna` server opens the browser to log in to OpenProject. Other runtimes receive their OAuth settings from `ai-specs sync`, which reads the same variables.

## Generated configuration

Each runtime's MCP file gets one `jinna` entry with an HTTP URL and its OAuth settings, with no command, environment block or token:

| Runtime | File | OAuth settings |
| --- | --- | --- |
| Claude Code | `.mcp.json` | `oauth.clientId`, `oauth.callbackPort` |
| Cursor | `.cursor/mcp.json` | `auth` with `CLIENT_ID`, `CLIENT_SECRET`, `scopes` |
| OpenCode | `opencode.json` | `oauth` with `clientId`, `clientSecret`, `scope`, `callbackPort`, `redirectUri` |
| Pi | `.pi/mcp.json` | `auth: "oauth"` and `oauth` with `clientId`, `clientSecret`, `scope`, `redirectUri` |
| Oh My Pi | `.omp/mcp.json` | `oauth` with `clientId`, `clientSecret`, `scope`, `redirectUri`, `callbackPort`, `callbackPath` |

Every runtime uses the one redirect URI, `http://localhost:8787/callback`.

Codex gets no `jinna` entry: Codex does not expand environment variables in `url`, so `${OPENPROJECT_BASE_URL}/mcp` would be an invalid URL there. `ai-specs sync` leaves it out of `.codex/config.toml` and prints a warning; if it is your only MCP server, no `.codex/config.toml` is written and `ai-specs doctor` does not require one. To use the server from Codex, add it by hand with your instance's literal URL.

## Behavior and limits

- The recipe is not a proxy: it never proxies, automatically switches, or replays failed writes; a failed write is reported to the user. There is one endpoint: no endpoint switching, no write replay and no automatic retries.
- If the server is unavailable or login fails, report the exact error. Do not work around it through another endpoint.
- `ai-specs sync` and `ai-specs doctor` are local materialization checks. They do not contact OpenProject.
- A `mode` key left in `[recipes.jinna-mcp-recipe.config]` by an older manifest is ignored.
- The MCP timeout is 30 seconds. It is not the remote OpenProject API SLA; a slow self-hosted instance can still exceed it.

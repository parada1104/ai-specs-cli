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

For Claude Code, register the server once with the secret. `ai-specs sync` writes no `jinna` entry to `.mcp.json`: Claude Code would send `${OPENPROJECT_OAUTH_CLIENT_ID}` unexpanded inside `oauth`, OpenProject would reject the unknown client, and the failed login would stay stored.

```sh
MCP_CLIENT_SECRET="$OPENPROJECT_OAUTH_CLIENT_SECRET" claude mcp add-json --scope local --client-secret jinna \
  "{\"type\":\"http\",\"url\":\"$OPENPROJECT_BASE_URL/mcp\",\"oauth\":{\"clientId\":\"$OPENPROJECT_OAUTH_CLIENT_ID\",\"callbackPort\":8787,\"scopes\":\"mcp\"}}"
```

- `scopes` is pinned to `mcp`: otherwise Claude Code requests every scope OpenProject advertises, and the `mcp`-only application rejects the login.
- If you already logged in with a wrong client ID (for example through an entry an earlier `ai-specs sync` wrote), run `claude mcp logout jinna` before or after registering again.

Then log in through `/mcp` in Claude Code. The first use of the `jinna` server opens the browser to log in to OpenProject. Cursor, OpenCode and Oh My Pi receive their OAuth settings from `ai-specs sync`, which reads the same variables.

## Generated configuration

Cursor, OpenCode and Oh My Pi get one `jinna` entry with an HTTP URL and its OAuth settings, with no command, environment block or token:

| Runtime | File | OAuth settings |
| --- | --- | --- |
| Cursor | `.cursor/mcp.json` | `auth` with `CLIENT_ID`, `CLIENT_SECRET`, `scopes` |
| OpenCode | `opencode.json` | `oauth` with `clientId`, `clientSecret`, `scope`, `callbackPort`, `redirectUri` |
| Oh My Pi | `.omp/mcp.json` | `oauth` with `clientId`, `clientSecret`, `scope`, `redirectUri`, `callbackPort`, `callbackPath` |

Every one of these runtimes uses the redirect URI `http://localhost:8787/callback`.

Claude Code, Codex and Pi get no `jinna` entry. `ai-specs sync` omits it from `.mcp.json`, `.codex/config.toml` and `.pi/mcp.json` and prints one warning per target, because those runtimes do not expand environment references where the entry needs them: Codex in `url`, Claude Code in `oauth`, Pi in `url` and `oauth`. If `jinna` is your only MCP server, sync writes none of those files and `ai-specs doctor` does not require them.

- Claude Code: register the server with the command in [Setup](#setup).
- Pi: add the block below by hand.
- Codex: add the entry by hand with your instance's literal URL.

### Pi: add the entry by hand

Add this to the `mcpServers` object of `.pi/mcp.json`, with your own instance URL and client ID in place of the placeholders:

```json
"jinna": {
  "type": "http",
  "url": "https://your-instance/mcp",
  "timeout": 30,
  "oauth": {
    "clientId": "<client-id literal>",
    "clientSecret": "${OPENPROJECT_OAUTH_CLIENT_SECRET}",
    "callbackUrl": "http://localhost:8787/callback",
    "scope": "mcp"
  }
}
```

Pi (tested with Pi 1.10.0 and a full login) does not expand `${VAR}` in `url` or in `oauth.clientId`, so both are literals here; only `clientSecret` stays a reference. It reads `timeout` in seconds, uses `callbackUrl` (it ignores `redirectUri`), and rejects `auth: "oauth"`, so that key is left out.

Do not commit the real instance URL or client ID. Run `ai-specs sync` before adding the block, so that a later sync does not remove an entry an earlier sync wrote.

## Behavior and limits

- The recipe is not a proxy: it never proxies, automatically switches, or replays failed writes; a failed write is reported to the user. There is one endpoint: no endpoint switching, no write replay and no automatic retries.
- If the server is unavailable or login fails, report the exact error. Do not work around it through another endpoint.
- `ai-specs sync` and `ai-specs doctor` are local materialization checks. They do not contact OpenProject.
- A `mode` key left in `[recipes.jinna-mcp-recipe.config]` by an older manifest is ignored.
- The MCP timeout is 30 seconds. It is not the remote OpenProject API SLA; a slow self-hosted instance can still exceed it.

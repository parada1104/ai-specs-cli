# OpenProject MCP setup

This recipe connects AI Specs to OpenProject's native streamable MCP endpoint over HTTP, with OAuth. No local CLI is installed.

## What gets configured

- **OpenProject:** the Self-Hosted instance addressed by `OPENPROJECT_BASE_URL`; the MCP endpoint is `${OPENPROJECT_BASE_URL}/mcp`.
- **MCP server:** `jinna`, an HTTP entry with its OAuth settings (no command, no token) for Cursor, OpenCode and Oh My Pi. `ai-specs sync` writes no entry for Claude Code, Codex or Pi.

## Steps

1. Run `ai-specs recipe add jinna-mcp-recipe <project>` if the recipe is not enabled.
2. Ask the person to confirm that OpenProject has its MCP server enabled (Administration > AI > MCP; OpenProject 17.2+ Enterprise add-on or 18.0+ Community).
3. Ask the person to create a confidential OAuth application in their OpenProject (Administration > Authentication > OAuth applications) with scope `mcp` and redirect URI `http://localhost:8787/callback`.
4. Configure the three environment values in `ai-specs.env` through the existing environment flow:
   - `OPENPROJECT_BASE_URL`
   - `OPENPROJECT_OAUTH_CLIENT_ID`
   - `OPENPROJECT_OAUTH_CLIENT_SECRET`
5. Run `ai-specs sync`, then `ai-specs doctor`.
6. For Claude Code, register the server once with the secret. `ai-specs sync` writes no `jinna` entry to `.mcp.json`, so use this command (`scopes` must stay `mcp`):

   ```sh
   MCP_CLIENT_SECRET="$OPENPROJECT_OAUTH_CLIENT_SECRET" claude mcp add-json --scope local --client-secret jinna \
     "{\"type\":\"http\",\"url\":\"$OPENPROJECT_BASE_URL/mcp\",\"oauth\":{\"clientId\":\"$OPENPROJECT_OAUTH_CLIENT_ID\",\"callbackPort\":8787,\"scopes\":\"mcp\"}}"
   ```

   If the person already logged in with a wrong client ID, run `claude mcp logout jinna` before or after registering again. Then log in through `/mcp`; the first use opens the browser login.
7. For Pi and Codex, `ai-specs sync` writes no entry, so add it by hand with the instance's literal URL and client ID. For Pi, add this to the `mcpServers` object of `.pi/mcp.json` after running `ai-specs sync` (Pi does not expand `${VAR}` in `url` or `oauth.clientId`, reads `timeout` in seconds, uses `callbackUrl` and rejects `auth: "oauth"`):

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

## Notes

The recipe configures only the native `jinna` HTTP server. It never proxies, automatically switches, or replays failed writes. Sync and doctor do not contact OpenProject.

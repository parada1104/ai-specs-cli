# OpenProject MCP setup

This recipe connects AI Specs to OpenProject's native streamable MCP endpoint over HTTP, with OAuth. No local CLI is installed.

## What gets configured

- **OpenProject:** the Self-Hosted instance addressed by `OPENPROJECT_BASE_URL`; the MCP endpoint is `${OPENPROJECT_BASE_URL}/mcp`.
- **MCP server:** `jinna`, one HTTP entry per runtime with its OAuth settings (no command, no token).

## Steps

1. Run `ai-specs recipe add jinna-mcp-recipe <project>` if the recipe is not enabled.
2. Ask the person to confirm that OpenProject has its MCP server enabled (Administration > AI > MCP; OpenProject 17.2+ Enterprise add-on or 18.0+ Community).
3. Ask the person to create a confidential OAuth application in their OpenProject (Administration > Authentication > OAuth applications) with scope `mcp` and redirect URI `http://localhost:8787/callback`.
4. Configure the three environment values in `ai-specs.env` through the existing environment flow:
   - `OPENPROJECT_BASE_URL`
   - `OPENPROJECT_OAUTH_CLIENT_ID`
   - `OPENPROJECT_OAUTH_CLIENT_SECRET`
5. Run `ai-specs sync`, then `ai-specs doctor`.
6. For Claude Code, register the secret once: `claude mcp add --transport http --scope local --client-id "$OPENPROJECT_OAUTH_CLIENT_ID" --client-secret --callback-port 8787 jinna "$OPENPROJECT_BASE_URL/mcp"`. The first use opens the browser login.

## Notes

The recipe configures only the native `jinna` HTTP server. It never proxies, automatically switches, or replays failed writes. Sync and doctor do not contact OpenProject.

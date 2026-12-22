## MODIFIED Requirements

### Requirement: Declare the native OpenProject MCP server

The recipe MUST declare exactly one MCP preset, `jinna`, that points at the MCP server OpenProject
ships natively (OpenProject 17.2+ as an Enterprise add-on, Community edition from 18.0) instead of a
local executable. The preset MUST use the HTTP transport with url `${OPENPROJECT_BASE_URL}/mcp` and
MUST authenticate with OAuth through a pre-registered client, because OpenProject offers no dynamic
client registration:

```toml
[[provides.mcp]]
id = "jinna"
type = "http"
url = "${OPENPROJECT_BASE_URL}/mcp"
oauth = { client_id = "$OPENPROJECT_OAUTH_CLIENT_ID", client_secret = "$OPENPROJECT_OAUTH_CLIENT_SECRET", scope = "mcp", redirect_uri = "http://localhost:8787/callback" }
```

The recipe MUST NOT declare a CLI dependency other than `git`, a `{dep:jinna}` command marker, a stdio command, or a
`mode` config field, and MUST NOT register a second `jinna-remote` server. The server id stays `jinna`
so `tracker-flow` with `provider = "jinna"` keeps reusing it.

A manifest that still carries the retired `[recipes.jinna-mcp-recipe.config] mode` key MUST keep
syncing with exit 0 and MUST get the HTTP `jinna` server.

#### Scenario: Recipe renders the native HTTP server

- **Given** a project with `jinna-mcp-recipe` enabled
- **When** `ai-specs sync` runs
- **Then** every enabled runtime config MUST carry a `jinna` entry whose url is the instance `/mcp` endpoint and whose OAuth client is the configured one
- **And** no entry MUST carry a command, an `env` table, or an API token
- **And** no jinna CLI install MUST be attempted or required.

#### Scenario: Retired mode key still syncs

- **Given** `ai-specs.toml` declares `[recipes.jinna-mcp-recipe.config] mode = "remote"`
- **When** `ai-specs sync` runs
- **Then** it MUST exit 0
- **And** the runtime configs MUST carry the HTTP `jinna` server and no `jinna-remote` server.

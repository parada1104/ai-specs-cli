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
- **Then** every enabled runtime config MUST carry a `jinna` entry that runs `ai-specs mcp run jinna`, which connects to the instance `/mcp` endpoint with the configured OAuth client
- **And** no entry MUST carry a value or an API token
- **And** no jinna CLI install MUST be attempted or required.

#### Scenario: Retired mode key still syncs

- **Given** `ai-specs.toml` declares `[recipes.jinna-mcp-recipe.config] mode = "remote"`
- **When** `ai-specs sync` runs
- **Then** it MUST exit 0
- **And** the runtime configs MUST carry the HTTP `jinna` server and no `jinna-remote` server.

### Requirement: Render pre-registered OAuth per runtime

A recipe HTTP preset MAY declare a runtime-neutral `oauth` table with `client_id`, `client_secret`,
`scope` and `redirect_uri`. `client_id` and `client_secret` MUST be environment references, never
literals; `redirect_uri` MUST be a literal loopback URL. The server MUST render the same way for every
runtime with an MCP file, as an entry launched by ai-specs (see mcp-env-rendering), and no runtime
receives an `oauth` block. The user logs in once with `ai-specs mcp login jinna`, for all runtimes.

The managed gateway MUST NOT register the server: a personal login cannot run there. An `oauth` table
naming none of the four neutral keys MUST be discarded with a warning. A `client_secret` that is not an
environment reference MUST NOT be written to any config, and the warning MUST NOT echo it.

#### Scenario: One preset, every runtime

- **Given** the `jinna` preset and all supported agents enabled
- **When** `ai-specs sync` runs
- **Then** every generated MCP file MUST carry a `jinna` entry that runs `ai-specs mcp run jinna`
- **And** no file MUST carry the instance URL, the client id, the client secret or an OAuth block.

#### Scenario: Unrecognized or literal OAuth values are not written

- **Given** an `oauth` table holding only runtime-specific keys such as `clientId`, or a literal `client_secret`
- **When** `sync` renders the runtime configs
- **Then** no `oauth` or `auth` block and no literal secret MUST be written
- **And** `sync` MUST warn without echoing the secret.

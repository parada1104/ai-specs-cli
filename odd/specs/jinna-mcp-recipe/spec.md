# jinna-mcp-recipe Specification

## Purpose

Define how the `jinna-mcp-recipe` catalog recipe declares and materializes the MCP server that
OpenProject ships natively, reached over HTTP and authenticated with a pre-registered OAuth client, for
AI runtimes. Requirement text uses RFC 2119 terminology, and the scenario examples are normative
acceptance examples. In this specification `OpenProject` means the remote Self-Hosted service and its
`/mcp` endpoint, and `MCP host` means an AI runtime that connects to that endpoint.

## Requirements

### Requirement: Configure OpenProject safely

The recipe MUST configure OpenProject with environment references only. The required variables are:

```text
OPENPROJECT_BASE_URL=$OPENPROJECT_BASE_URL
OPENPROJECT_OAUTH_CLIENT_ID=$OPENPROJECT_OAUTH_CLIENT_ID
OPENPROJECT_OAUTH_CLIENT_SECRET=$OPENPROJECT_OAUTH_CLIENT_SECRET
```

The client id and secret are those of the confidential OAuth application each user creates in their
OpenProject (Administration > Authentication > OAuth applications, scope `mcp`, redirect URI
`http://localhost:8787/callback`). The base URL is required because the endpoint lives on each
instance. `OPENPROJECT_API_TOKEN` and `OPENPROJECT_AUTH` are no longer declared.

The recipe MAY scaffold names and help text through the existing env flow, but it MUST NOT persist
credential values in `ai-specs.toml`, generated runtime configuration, command arguments, docs,
receipts, logs, or committed `.env` files.

#### Scenario: Environment example is generated

- **Given** the recipe is enabled
- **When** ai-specs generates its environment example
- **Then** `OPENPROJECT_BASE_URL`, `OPENPROJECT_OAUTH_CLIENT_ID` and `OPENPROJECT_OAUTH_CLIENT_SECRET` MUST appear with safe placeholders/help
- **And** `OPENPROJECT_API_TOKEN` and `OPENPROJECT_AUTH` MUST NOT appear for this recipe
- **And** no secret value MUST be copied from the process into a committed artifact.

### Requirement: Preserve compatibility and explain recovery

The change MUST preserve existing recipes, manifest keys, and runtime configuration outside the owned
MCP namespace.

The recipe README, init prompt, and bundled skill MUST document the OpenProject version and edition
that ship the MCP server, how an administrator enables it, how a user creates the OAuth application,
the redirect URI, the environment setup, the Claude Code registration step (`claude mcp add-json` with
the client secret, and `claude mcp logout jinna` for a login made with a wrong client ID), the manual
Pi entry, and troubleshooting.

#### Scenario: Existing runtime settings survive materialization

- **Given** a runtime config contains unrelated user-owned keys
- **When** the recipe MCP namespace is rendered
- **Then** unrelated keys MUST remain unchanged
- **And** only the owned MCP namespace may be replaced according to existing renderer rules.

### Requirement: Validate declared environment values

A recipe MAY declare an accepted value set for an environment reference it materializes, keyed by the
same declaration key as `env` and expressed as `env_allowed` inside the `[[provides.mcp]]` preset.
Declared values are compared case-insensitively because providers accept their enumerated values in any
case.

The interactive configuration flow MUST NOT accept a value outside a declared set: a constrained
variable is prompted as a closed choice. `doctor` MUST report an out-of-set configured value as an early
warning instead of leaving the failure to the provider at runtime. Neither path MAY echo the configured
value, which may be a credential.

A malformed declaration MUST NOT raise an error. It is read entry by entry: what is valid keeps
constraining the variable, and only a variable with nothing valid left stays unconstrained.

- an `env_allowed` value that is not a table, a key that matches no declared environment reference, or a
  value that is not a list leaves that variable unconstrained;
- inside a list, entries that are not non-empty strings are dropped, and the variable stays constrained
  to the entries that remain;
- a list with no valid entry left leaves the variable unconstrained.

#### Scenario: Constrained variable cannot take an out-of-set value

- **Given** an enabled recipe that declares `env_allowed` for one environment reference
- **When** the interactive configuration flow prompts for that variable
- **Then** the flow MUST offer only the declared values
- **And** the persisted value MUST be one of them.

#### Scenario: Out-of-set configured value is reported early

- **Given** `ai-specs.env` holds a value outside the declared set for a constrained variable
- **When** `ai-specs doctor` runs
- **Then** the report MUST include a warning naming the variable and its allowed values
- **And** the warning MUST NOT contain the configured value.

#### Scenario: Unreadable declaration leaves the variable unconstrained

- **Given** a recipe whose `env_allowed` value for a variable is not a list, or is a list with no non-empty string
- **When** the harness collects declared values
- **Then** the variable MUST remain unconstrained
- **And** no error MUST be raised in the configuration or doctor path.

#### Scenario: Bad entries are dropped and the allow-list stays constrained

- **Given** a recipe whose `env_allowed` list for a variable holds `"a"`, an empty string, and a non-string entry
- **When** the harness collects declared values
- **Then** the variable MUST be constrained to `a` alone
- **And** a configured value other than `a` MUST be reported by `doctor`
- **And** no error MUST be raised in the configuration or doctor path.

### Requirement: tracker-flow provider jinna uses this MCP

`tracker-flow` with `provider = "jinna"` ships no MCP preset of its own. The `jinna` MCP server
that this recipe provisions is its transport (S4: "`jinna-tracker` (`#30`) queda cubierto bajo
este mismo contrato."; no `jinna-tracker` recipe id exists). This recipe stays a standalone MCP
recipe, enabled separately: it declares no `tracker` capability, is not renamed or rewritten by
the `tracker-flow` migration, and its requirements above are unchanged.

#### Scenario: Jinna tracker project keeps the standalone recipe
- **GIVEN** `tracker-flow` with `provider = "jinna"` and `jinna-mcp-recipe` enabled
- **WHEN** `ai-specs sync` runs
- **THEN** `ai-specs.toml` MUST still declare `[recipes.jinna-mcp-recipe]` and no `[recipes.tracker-flow]` rename of it
- **AND** `tracker-flow` MUST contribute no `trello` or `linear` server

Pinned: `TestJinnaStandaloneRemainsMCPOnly`, `TestJinnaStandaloneDoesNotDeclareTrackerCapability`
(`internal/blackbox/capability_baseline_test.go`), `TestMigrateTrackerRecipeNeverMigratesJinnaMCPRecipe`
(`internal/config/migrate_tracker_test.go`) and `TestTrackerFlowCatalogPresetsPerProvider`
(`internal/schema/tracker_flow_catalog_test.go`).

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

### Requirement: Render pre-registered OAuth per runtime

A recipe HTTP preset MAY declare a runtime-neutral `oauth` table with `client_id`, `client_secret`,
`scope` and `redirect_uri`. `client_id` and `client_secret` MUST be environment references (`$VAR`),
never literals; `scope` and `redirect_uri` are literals, and `redirect_uri` MUST be a literal URL because
`callbackPort` and `callbackPath` are read from it. `sync` MUST render it in each runtime's own
pre-registered OAuth client keys and environment-reference syntax:

| Runtime | Rendered keys |
|---|---|
| cursor (`.cursor/mcp.json`) | `auth.CLIENT_ID`, `auth.CLIENT_SECRET` (`${env:VAR}`), `auth.scopes`; url references as `${env:VAR}` |
| opencode (`opencode.json`) | `oauth.clientId`, `oauth.clientSecret` (`{env:VAR}`), `oauth.scope`, `oauth.callbackPort`, `oauth.redirectUri`; url references as `{env:VAR}` |
| omp (`.omp/mcp.json`) | `oauth.clientId`, `oauth.clientSecret` (`${VAR}`), `oauth.scope`, `oauth.redirectUri`, `oauth.callbackPort`, `oauth.callbackPath` |
| claude (`.mcp.json`) | no entry: Claude Code does not expand environment references in `oauth`; the server is omitted with a warning |
| pi (`.pi/mcp.json`) | no entry: Pi does not expand environment references in `url` or `oauth`; the server is omitted with a warning |
| codex (`.codex/config.toml`) | no entry: Codex does not expand environment references in `url`; the server is omitted with a warning |

For claude, pi and codex, `sync` MUST omit the server from that target and print one warning per server
and target, with these texts (`<path>` is the target file):

- codex: `server "jinna" uses OAuth; not written to <path>: Codex does not expand environment references in url`
- claude: `server "jinna" uses OAuth; not written to <path>: Claude Code does not expand environment references in oauth; register it with `claude mcp add-json``
- pi: `server "jinna" uses OAuth; not written to <path>: Pi does not expand environment references in url or oauth; add it by hand`

Cursor, OpenCode and Oh My Pi still render the entry.

`ai-specs doctor` MUST NOT require `.mcp.json`, `.pi/mcp.json` or `.codex/config.toml` when the only MCP
servers that `sync` would write to that file are OAuth servers. It MUST count MCP servers once per id, using
the merged `oauth`, so that a partial `[mcp.jinna]` without `oauth` plus the recipe preset is one OAuth server.

An HTTP entry without `oauth` MUST render exactly as before. An `oauth` table naming none of the four
neutral keys MUST be discarded, as before this support, and `sync` MUST warn; it MUST NOT write an empty
block, and the managed gateway MUST NOT treat it as OAuth. A `client_secret` that is not an environment
reference MUST NOT be written to any runtime config, and the warning MUST NOT echo it.

#### Scenario: One preset, three runtime shapes

- **Given** the `jinna` preset above
- **When** `sync` renders cursor, opencode and omp
- **Then** each config MUST carry its runtime's keys from the table with references, never values
- **And** every rendering runtime MUST use the redirect URI `http://localhost:8787/callback`.

#### Scenario: OAuth server is omitted from Codex, Claude Code and Pi

- **Given** the `jinna` preset above and Codex, Claude Code and Pi enabled
- **When** `sync` renders `.codex/config.toml`, `.mcp.json` and `.pi/mcp.json`
- **Then** none of those files MUST carry a `jinna` entry
- **And** `sync` MUST warn once for each target with the warning text given above.

#### Scenario: Doctor does not require a config file with only OAuth servers

- **Given** Codex, Claude Code or Pi enabled and the `jinna` preset as the only MCP server for that runtime, so `sync` writes no `.codex/config.toml`, `.mcp.json` or `.pi/mcp.json`
- **When** `ai-specs doctor` runs
- **Then** it MUST NOT report `ERROR mcp-codex`, `ERROR mcp-claude` or `ERROR mcp-pi` for the missing file and MUST exit 0 for those checks
- **And** with another MCP server without `oauth` for that runtime, a missing file MUST still be an error.

#### Scenario: Unrecognized or literal OAuth values are not written

- **Given** an `oauth` table holding only runtime-specific keys such as `clientId`, or a literal `client_secret`
- **When** `sync` renders the runtime configs
- **Then** no empty `oauth` or `auth` block and no literal secret MUST be written
- **And** `sync` MUST warn without echoing the secret.

Pinned: `TestMCPRenderOAuthPerRuntime`, `TestMCPRenderOAuthOmittedRuntimes`,
`TestMCPRenderOAuthWithoutNeutralKeysDiscarded`, `TestMCPRenderOAuthLiteralSecretNotWritten`,
`TestMCPOAuthClientRecognizesNeutralKeys` (`internal/sync/mcpoauth_test.go`),
`TestCheckEnabledAgentsOmittedRuntimesSkipOAuthOnlyMcp` (`internal/doctor/checks_agents_test.go`), and
`TestJinnaOpenProjectMcpRendersHTTPOAuthPerRuntime`, `TestJinnaOpenProjectMcpNeedsNoJinnaCLI`
(`internal/blackbox/jinna_openproject_mcp_test.go`).

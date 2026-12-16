## MODIFIED Requirements

### Requirement: Render pre-registered OAuth per runtime

A recipe HTTP preset MAY declare a runtime-neutral `oauth` table with `client_id`, `client_secret`,
`scope` and `redirect_uri`. `client_id` and `client_secret` MUST be environment references (`$VAR`),
never literals; `scope` and `redirect_uri` are literals, and `redirect_uri` MUST be a literal URL because
`callbackPort` and `callbackPath` are read from it. `sync` MUST render it in each runtime's own
pre-registered OAuth client keys and environment-reference syntax:

| Runtime | Rendered keys |
|---|---|
| claude (`.mcp.json`) | `oauth.clientId` (`${VAR}`), `oauth.callbackPort`; Claude Code reads the secret only from `claude mcp add --client-secret` |
| cursor (`.cursor/mcp.json`) | `auth.CLIENT_ID`, `auth.CLIENT_SECRET` (`${env:VAR}`), `auth.scopes`; url references as `${env:VAR}` |
| opencode (`opencode.json`) | `oauth.clientId`, `oauth.clientSecret` (`{env:VAR}`), `oauth.scope`, `oauth.callbackPort`, `oauth.redirectUri`; url references as `{env:VAR}` |
| pi (`.pi/mcp.json`) | `auth = "oauth"`, `oauth.clientId`, `oauth.clientSecret` (`${VAR}`), `oauth.scope`, `oauth.redirectUri` |
| omp (`.omp/mcp.json`) | `oauth.clientId`, `oauth.clientSecret` (`${VAR}`), `oauth.scope`, `oauth.redirectUri`, `oauth.callbackPort`, `oauth.callbackPath` |
| codex (`.codex/config.toml`) | no entry: Codex does not expand environment references in `url`, so the server is omitted with a warning |

An HTTP entry without `oauth` MUST render exactly as before. An `oauth` table naming none of the four
neutral keys MUST be discarded, as before this support, and `sync` MUST warn; it MUST NOT write an empty
block, and the managed gateway MUST NOT treat it as OAuth. A `client_secret` that is not an environment
reference MUST NOT be written to any runtime config, and the warning MUST NOT echo it.

#### Scenario: One preset, five runtime shapes

- **Given** the `jinna` preset above
- **When** `sync` renders claude, cursor, opencode, pi and omp
- **Then** each config MUST carry its runtime's keys from the table with references, never values
- **And** every runtime MUST use the redirect URI `http://localhost:8787/callback`.

#### Scenario: Codex omits the OAuth server

- **Given** the `jinna` preset above and Codex enabled
- **When** `sync` renders `.codex/config.toml`
- **Then** the file MUST NOT carry a `jinna` entry
- **And** `sync` MUST warn that the server was not written because Codex does not expand environment references in url.

#### Scenario: Doctor does not require a Codex config with only OAuth servers

- **Given** Codex enabled and the `jinna` preset as the only MCP server, so `sync` writes no `.codex/config.toml`
- **When** `ai-specs doctor` runs
- **Then** it MUST NOT report `ERROR mcp-codex .codex/config.toml missing` and MUST exit 0 for that check
- **And** with another MCP server without `oauth`, a missing `.codex/config.toml` MUST still be an error.

#### Scenario: Unrecognized or literal OAuth values are not written

- **Given** an `oauth` table holding only runtime-specific keys such as `clientId`, or a literal `client_secret`
- **When** `sync` renders the runtime configs
- **Then** no empty `oauth` or `auth` block and no literal secret MUST be written
- **And** `sync` MUST warn without echoing the secret.

Pinned: `TestMCPRenderOAuthPerRuntime`, `TestMCPRenderOAuthCodexOmitsEntry`,
`TestMCPRenderOAuthWithoutNeutralKeysDiscarded`, `TestMCPRenderOAuthLiteralSecretNotWritten`,
`TestMCPOAuthClientRecognizesNeutralKeys` (`internal/sync/mcpoauth_test.go`) and
`TestCheckEnabledAgentsCodexSkipsOAuthOnlyMcp` (`internal/doctor/checks_agents_test.go`).

# Delta for jinna-mcp-recipe

## MODIFIED Requirements

### Requirement: Configure OpenProject safely

The recipe MUST configure OpenProject with environment references only. The variables are:

```text
OPENPROJECT_BASE_URL=$OPENPROJECT_BASE_URL
OPENPROJECT_OAUTH_CLIENT_ID=$OPENPROJECT_OAUTH_CLIENT_ID
OPENPROJECT_OAUTH_CLIENT_SECRET=$OPENPROJECT_OAUTH_CLIENT_SECRET
```

The client id and secret are those of the OAuth application created in OpenProject (Administration >
Authentication > OAuth applications, scope `mcp`, redirect URI `http://localhost:8787/callback`). The
base URL and the client id are required. The client secret is optional, because only a confidential
application has to send it: the preset MUST list it in `env_optional`, it MUST be sent when it has a
value, and no command may fail or warn because it has none. The base URL is required because the endpoint lives on each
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

#### Scenario: Public application without a client secret

- **Given** `OPENPROJECT_BASE_URL` and `OPENPROJECT_OAUTH_CLIENT_ID` have a value and `OPENPROJECT_OAUTH_CLIENT_SECRET` has none
- **When** `ai-specs sync`, `ai-specs doctor`, `ai-specs mcp login jinna` and `ai-specs mcp run jinna` run
- **Then** none of them MUST report the secret as missing
- **And** the login MUST use the client id and PKCE alone.

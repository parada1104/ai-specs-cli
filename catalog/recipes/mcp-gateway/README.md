# MCP Gateway

Opt-in recipe that materializes **one** standard `[mcp.<server_name>]` http
entry for an MCP gateway: [Executor](https://executor.sh) or
[Composio](https://composio.dev). Nothing is enabled by default; a project that
does not enable `[recipes.mcp-gateway]` gets no gateway entry and unchanged
generated files.

The entry is computed by the CLI from the recipe config (there is no
`[[provides.mcp]]` preset) and rendered by the normal per-agent MCP renderer.

## Enable

```toml
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
provider = "composio"
auth_env = "COMPOSIO_CONSUMER_KEY"
```

Put the value in `ai-specs.env` (never in `ai-specs.toml`), then run
`ai-specs configure-recipes` and `ai-specs sync`.

## Config

| Key | Required | Default | Meaning |
| --- | --- | --- | --- |
| `provider` | yes | `executor` | `executor`, `executor-cloud`, `composio` or `custom` |
| `url` | no | per provider | MCP endpoint; mandatory for `custom` |
| `auth_env` | no | none | **Name** of the environment variable holding the credential (value in `ai-specs.env`) |
| `server_name` | no | `gateway` | Name of the generated `[mcp.<server_name>]` entry |

| Provider | Default URL | Header written |
| --- | --- | --- |
| `executor` (local) | `http://127.0.0.1:4312/mcp` | `Authorization: Bearer ${<auth_env>}` (optional) |
| `executor-cloud` | `https://mcp.executor.sh/mcp` | `Authorization: Bearer ${<auth_env>}` (required) |
| `composio` | `https://connect.composio.dev/mcp` | `x-consumer-api-key: ${<auth_env>}` (required) |
| `custom` | none (set `url`) | `Authorization: Bearer ${<auth_env>}` (optional) |

The header value is an environment reference; the credential itself is never
written to the manifest or to generated files. A self-hosted Executor uses
`provider = "custom"` with `url = "<host>/mcp"`.

## Obtaining the credential

- **Executor Cloud / self-host:** create a personal access token (PAT) in your
  Executor account.
- **Executor Local:** use the Local server key; the default endpoint is
  `http://127.0.0.1:4312/mcp`.
- **Composio:** copy the consumer key (`ck_...`) from Dashboard → For You → AI
  Clients. Browser OAuth is also possible for clients that support it.

## Behavior

- A manifest-declared `[mcp.<server_name>]` always wins; the recipe skips it and
  says so.
- Disabling the recipe removes only the entry sync manages; other servers and a
  user-owned entry of the same name are untouched.
- `ai-specs doctor` warns when `auth_env` is declared but missing or empty in
  `ai-specs.env`.

## Manual equivalent (without the recipe)

```toml
[mcp.gateway]
type = "http"
url = "https://connect.composio.dev/mcp"
headers = { "x-consumer-api-key" = "${COMPOSIO_CONSUMER_KEY}" }
```

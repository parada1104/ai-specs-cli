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

## Managed mode (MetaMCP)

`mode = "managed"` turns the recipe into a reconciler: every sync registers this
project's MCP servers in a [MetaMCP](https://github.com/metatool-ai/metamcp)
gateway and leaves each agent with **one** connection.

```toml
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
mode = "managed"
provider = "metamcp"
url = "http://127.0.0.1:12010"     # gateway base
auth_env = "METAMCP_ENDPOINT_KEY"  # endpoint API key, value in ai-specs.env
# admin_email_env    = "METAMCP_ADMIN_EMAIL"
# admin_password_env = "METAMCP_ADMIN_PASSWORD"
```

| Key | Default | Meaning |
| --- | --- | --- |
| `mode` | `endpoint` | `managed` activates the reconciler |
| `provider` | `executor` | must be `metamcp` in managed mode |
| `url` | `http://127.0.0.1:12010` | MetaMCP base URL |
| `auth_env` | none | name of the variable holding the **endpoint** API key |
| `admin_email_env` / `admin_password_env` | `METAMCP_ADMIN_EMAIL` / `METAMCP_ADMIN_PASSWORD` | names of the variables holding the administrator session credentials |

### What a sync does

1. Signs in to the gateway with the administrator session (the management API is
   cookie-session only: an `sk_mt_...` key does **not** authenticate it).
2. Reconciles each `[mcp.<name>]` as `<project>-<name>`: STDIO with command, args
   and env, HTTP with url and headers.
3. Resolves every `${VAR}` in `env` to its **value** from `ai-specs.env` (falling
   back to the process environment) and stores it in the gateway, so the MCP runs
   inside the gateway with the right environment even when the agent UI loads no
   env. The values therefore live in the gateway's database — this is deliberate,
   and it is why the gateway should be one you control.
4. Reconciles the namespace `<project>` (the project's servers plus whatever the
   operator added there) and the endpoint `<project>` with API-key auth.
5. Deletes the servers this project no longer declares, so no orphans accumulate.
6. Leaves the agents with only `{url}/metamcp/<project>/mcp` and the
   `x-api-key: ${<auth_env>}` header.

Global servers are the operator's: register them in the gateway and add them to
the project namespace **once** in the UI. Reconciliation only owns
`<project>-<name>` servers, so it never creates, modifies, removes or deletes any
other member — and every namespace update carries the foreign members back.

### Bring up a disposable gateway

```bash
docker run -d --name metamcp-pg -e POSTGRES_USER=metamcp_user \
  -e POSTGRES_PASSWORD=metamcp_pw -e POSTGRES_DB=metamcp_db postgres:16-alpine
docker run -d --name metamcp --link metamcp-pg:postgres -p 12010:12008 \
  -e DATABASE_URL=postgresql://metamcp_user:metamcp_pw@postgres:5432/metamcp_db \
  -e APP_URL=http://localhost:12010 -e BETTER_AUTH_SECRET=change-me \
  ghcr.io/metatool-ai/metamcp:latest
```

Sign up once (the web UI or `POST /api/auth/sign-up/email`), put the admin email
and password in `ai-specs.env` under the declared variable names, create the
endpoint API key in the UI and put its value under `auth_env`.

### Limitations

- No reverse import: what you change in the gateway UI does not flow back into
  `ai-specs.toml`. The manifest stays the source of truth for this project's
  servers.
- Global servers are the operator's: the CLI never touches them, not even their
  namespace membership.

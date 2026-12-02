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

### Bring the gateway up with the CLI

```bash
ai-specs gateway up            # asks before it installs anything
ai-specs gateway up --yes      # install, then run the first sync unattended
```

When nothing answers at the configured local URL, the command installs and starts
a MetaMCP the CLI manages itself: its own compose file under
`<AI_SPECS_HOME>/metamcp/` (**pinned image version**, generated database and auth
credentials kept in that 0600 file), no MetaMCP checkout to clone. It then waits
until the gateway answers, creates the administrator through the MetaMCP API
(`POST /api/auth/sign-up/email`; MetaMCP's own env bootstrap is unreliable),
creates the endpoint API key, and writes the values into `ai-specs.env` — **only
the keys the project does not already set**, and never into the manifest, a
generated file or the terminal.

- A gateway that already answers is left untouched: the command says so and exits 0.
- A URL that is not local (`https://mcp.example.com`) is never installed over: the
  command explains it and stops, so a shared gateway stays where it runs.
- `--no-sync` stops after the install; `--root <dir>` targets another project.
- Re-running is safe: the compose credentials persist, so the database keeps its data.

The wizard offers the same command right after `mcp-gateway` is configured with
`mode = "managed"`, and `ai-specs doctor` names it when the gateway is unreachable.

### Manual fallback

If you run MetaMCP yourself, start it however you like and put the admin email,
password and endpoint API key in `ai-specs.env` under the recipe's variable names.
`ai-specs gateway up` then reports the gateway as already running and does nothing.

### Limitations

- No reverse import: what you change in the gateway UI does not flow back into
  `ai-specs.toml`. The manifest stays the source of truth for this project's
  servers.
- Global servers are the operator's: the CLI never touches them, not even their
  namespace membership.

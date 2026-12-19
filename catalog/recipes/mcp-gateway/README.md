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
| `runtime` | `container` | managed only: `local`, `container` or `remote` — where the gateway runs (see "Runtime and the server matrix") |
| `image` | pinned `ghcr.io/parada1104/metamcp:ai-dev-5520bd3` | managed only: optional override for the CLI-managed container image; empty/absent uses the pinned fork image (currently `linux/arm64`, includes system-browser OAuth UI support; see "Running a locally built MetaMCP image") |
| `admin_email_env` / `admin_password_env` | `METAMCP_ADMIN_EMAIL` / `METAMCP_ADMIN_PASSWORD` | names of the variables holding the administrator session credentials; the values live in the global `ai-specs credentials` store (a process or `ai-specs.env` value of the same name overrides it) |

### Runtime and the server matrix

`runtime` says where the MetaMCP gateway runs, so a stdio server is only
registered when it can actually execute there. Absent means `container` (the
safe default: it refuses host paths it cannot mount). `runtime` only applies
to `mode = "managed"`.

| Server kind | `local` (gateway on this host) | `container` (CLI-managed dockerized MetaMCP) | `remote` (gateway elsewhere) |
| --- | --- | --- | --- |
| Host binary (command with a path, e.g. a managed `jinna`) | must exist on disk | needs a **verified linux artifact** mounted over the host path by the generated compose (`platform: linux/<arch>`, `- <linux>:<host>:ro`); `ai-specs gateway up` installs a missing linux artifact for the host's release tag and refuses (without touching the compose) while an existing one is unverified, e.g. no `install.json` | never registers (a host path does not exist on a remote gateway) |
| Portable `npx` / `uvx` | must be on this host's `PATH` | must exist in the MetaMCP image (`node`, `npx`, `npm`, `uv`, `uvx`, `python3`) | registers unchecked |
| Other bare command (e.g. `foo`) | must be on `PATH` | **held** — not in the image | registers unchecked |
| Managed CLI (`ai-specs`, e.g. `ai-specs mcp vault-fs` from `vault-canonical-store`) | must be on `PATH` | needs the **verified linux CLI artifact** of the running version mounted ro at `/usr/local/bin/ai-specs`; a `vault-fs` server also needs its `CANONICAL_VAULT_PATH` directory mounted rw at the same path. `ai-specs gateway up` installs the artifact and refuses (without touching the compose) when it cannot install/verify it or the vault directory does not exist; sync holds the server until both mount lines are in the compose | registers unchecked |
| `docker run` | must be on `PATH` | **held** — the image has no docker CLI and no socket | registers unchecked |
| HTTP (`url`) | registers | registers | registers |

An incompatible server is **held**: sync warns naming the server, its kind and
the runtime (`mcp-gateway: server … is incompatible with runtime "…": …; not
registered (an existing registration is left untouched)`), does not create or
update it, and leaves an existing registration untouched in the namespace —
nothing live is deleted. Fix the cause (install the missing linux artifact
with `ai-specs gateway up`, put the command on `PATH`, or pick the runtime
that matches where the gateway runs) and re-sync.

`ai-specs gateway up` follows the same runtime: `local` refuses (ai-specs
does not install a host MetaMCP), `remote` installs nothing, and `container`
installs a missing verified linux artifact (the host binary's own release
tag) before writing the compose; an existing but unverified linux artifact
(no `install.json` receipt) makes it refuse without rewriting the compose:
remove that directory and run it again. For a managed CLI server
(`ai-specs mcp vault-fs`) it likewise installs the missing verified linux CLI
artifact of the running version, mounts it read-only at
`/usr/local/bin/ai-specs`, and mounts the server's `CANONICAL_VAULT_PATH`
directory read-write at the same path — refusing without touching the compose
when the artifact cannot be installed or verified, an existing cached one is
unverified, or the vault directory does not exist.

### What a sync does

1. Signs in to the gateway with the administrator session (the management API is
   cookie-session only: an `sk_mt_...` key does **not** authenticate it).
2. Reconciles each `[mcp.<name>]` as `<project>-<name>`: STDIO with command, args
   and env, HTTP with url and headers.
3. Resolves every `${VAR}` in `env` to its **value** (process environment, then
   `ai-specs.env`, then the global credentials store) and stores it in the gateway, so the MCP runs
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
ai-specs gateway up --recreate --yes  # regenerate the compose and restart a live gateway
```

When nothing answers at the configured local URL, the command installs and starts
a MetaMCP the CLI manages itself: its own compose file under
`<AI_SPECS_HOME>/metamcp/` (**pinned image version**, generated database and auth
credentials kept in that 0600 file), no MetaMCP checkout to clone. It then waits
until the gateway answers, creates the administrator through the MetaMCP API
(`POST /api/auth/sign-up/email`; MetaMCP's own env bootstrap is unreliable),
creates the endpoint API key, stores the administrator email and password in the
global `ai-specs credentials` store, and writes only the endpoint API key into
`ai-specs.env` — **only the keys nothing already sets**, and never into the manifest,
a generated file or the terminal. A stored or resolvable value is never overwritten.
Existing projects whose secrets come from CI/CD environment variables are not
migrated: the process environment still wins.

- A gateway that already answers is left untouched: the command says so and exits 0 —
  unless `--recreate` is given. `--recreate` skips that early return, re-runs every
  validation/installation step (a refusal leaves the compose untouched and runs no
  docker), then regenerates the compose and runs `docker compose … up -d`, which
  recreates only changed services: the named `pgdata` volume and the persisted
  compose secrets are kept. A live gateway already has its administrator and
  endpoint key, so the first-boot bootstrap does not run: no key is created and
  `ai-specs.env` is not written.
- A configured URL without a port publishes the scheme's default port (`http` 80,
  `https` 443) and `APP_URL`/`NEXT_PUBLIC_APP_URL` omit port 80 (`http://localhost`);
  an explicit non-80 port renders exactly as before (the default
  `http://127.0.0.1:12010` keeps `APP_URL: http://localhost:12010`).
- A URL that is not local (`https://mcp.example.com`) is never installed over: the
  command explains it and stops, so a shared gateway stays where it runs.
- `--no-sync` stops after the install; `--root <dir>` targets another project.
- Re-running is safe: the compose credentials persist, so the database keeps its data.

The wizard offers the same command right after `mcp-gateway` is configured with
`mode = "managed"`, and `ai-specs doctor` names it when the gateway is unreachable.

### Running a locally built MetaMCP image

The pinned image (`ghcr.io/parada1104/metamcp:ai-dev-5520bd3`, currently
published as `linux/arm64`) already includes the OAuth UI authorization fixes
for the system browser, so most users do not need to override `image`. To test
a custom or locally built MetaMCP (for example on another architecture), build
it for this host's architecture (matching the compose `platform: linux/<arch>`),
point `image` at the tag, and restart the gateway:

```bash
docker build -t metamcp:ai-dev-$(git rev-parse --short HEAD) .
```

```toml
[recipes.mcp-gateway.config]
image = "metamcp:ai-dev-<sha>"
```

Then, with the gateway stopped (or on a live one with `--recreate`), run
`ai-specs gateway up`. Only a configured
image gets the availability check: `gateway up` runs `docker image inspect`,
pulls the image when it is absent locally, and fails naming the image when the
pull fails. Leave `image` empty to go back to the pinned image.

### Manual fallback

If you run MetaMCP yourself, start it however you like and put the endpoint API key in
`ai-specs.env`, and the admin email and password in `ai-specs credentials set <NAME>`
(or in the process environment or `ai-specs.env` under the recipe's variable names).
`ai-specs gateway up` then reports the gateway as already running and does nothing
(unless `--recreate` regenerates its compose sources and restarts it).

### Limitations

- No reverse import: what you change in the gateway UI does not flow back into
  `ai-specs.toml`. The manifest stays the source of truth for this project's
  servers.
- Global servers are the operator's: the CLI never touches them, not even their
  namespace membership.

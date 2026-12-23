# MCP Gateway

Opt-in recipe that puts a [MetaMCP](https://github.com/parada1104/metamcp)
gateway in front of this project's MCP servers: every sync registers each
`[mcp.*]` server in the gateway and leaves every agent with **one** connection,
the project endpoint. MetaMCP is the only provider. Nothing is enabled by
default.

## Enable

```toml
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
provider = "metamcp"
# auth_env = "METAMCP_ENDPOINT_KEY"  # default; endpoint API key, value in ai-specs.env
# url = "http://127.0.0.1:12010"   # gateway base
# runtime = "container"            # or "local", "remote"
```

Then run `ai-specs gateway up`, which installs and starts the gateway and runs
the first sync.

To connect agents to one MCP URL without a gateway, you do not need this recipe:
write a normal entry.

```toml
[mcp.gateway]
type = "http"
url = "https://mcp.example.com/mcp"
headers = { Authorization = "Bearer ${EXAMPLE_TOKEN}" }
```

## Config

| Key | Default | Meaning |
| --- | --- | --- |
| `provider` | `metamcp` | the only provider |
| `mode` | `managed` | the only mode |
| `url` | `http://127.0.0.1:12010` | MetaMCP base URL |
| `auth_env` | `METAMCP_ENDPOINT_KEY` | **name** of the variable holding the endpoint API key |
| `runtime` | `container` | `local`, `container` or `remote`: where the gateway runs |
| `image` | pinned `ghcr.io/parada1104/metamcp:2.6.0` | container image override (the pin is a release of the fork; see "Running a locally built MetaMCP image") |
| `server_name` | `gateway` | name of the generated `[mcp.<server_name>]` entry |
| `admin_email_env` / `admin_password_env` | `METAMCP_ADMIN_EMAIL` / `METAMCP_ADMIN_PASSWORD` | names of the variables holding the administrator session credentials; the values live in the global `ai-specs credentials` store (a process or `ai-specs.env` value of the same name overrides it) |

Requirements, by runtime: `container` needs Docker with `docker compose`;
`local` needs Node 20.19+, pnpm 10, git and a running Postgres 13+. ai-specs
installs none of them.

## Coming from executor or composio

The `executor`, `executor-cloud`, `composio` and `custom` providers were
retired. If your project used one (including the old default, `executor`),
`ai-specs sync` writes the same connection as a normal `[mcp.<server_name>]`
entry, removes `[recipes.mcp-gateway]` and tells you. Agents keep connecting to
the same URL with the same header; there is nothing else to do.

## Managed gateway

### Runtime and the server matrix

`runtime` says where the MetaMCP gateway runs, so a stdio server is only
registered when it can actually execute there. Absent means `container` (the
safe default: it refuses host paths it cannot mount).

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

`ai-specs gateway up` follows the same runtime: `local` installs and starts
MetaMCP on this host (see "Local runtime"), `remote` installs nothing, and `container`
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
5. Deletes the servers this project no longer declares, so no orphans
   accumulate, and names each one it deletes.
6. Leaves the agents with only `{url}/metamcp/<project>/mcp` and the
   `x-api-key: ${<auth_env>}` header.
7. When `auth_env` has no value (process environment, `ai-specs.env` or
   credentials), copies the gateway's `ai-specs-endpoint` key into
   `ai-specs.env`. Sync never creates a key: without one it warns, and you create
   it in the MetaMCP UI and run `ai-specs credentials set <auth_env>`.

Everything a project registers is named after `[project].name`, so the
description of each server also records which project wrote it, as two short
hashes and never as a path or URL: the `origin` remote, shared by clones, and the
repository location, shared by linked worktrees. Each includes the project's path
inside the repository. With an `origin` on both sides, the project is the same one
when they match; otherwise, when the location does. Without an `origin`, another
project created later at the same path is taken for the first one.

When the name already belongs to another project, sync stops before writing
anything to the gateway, and `ai-specs doctor` warns. The same happens when a
server name collides, such as project `demo` with server `a-b` and project
`demo-a` with server `b`. Either set a different `[project].name` and sync again,
or, if nobody else uses the name any more (the project was moved or changed its
`origin`, or the other one was renamed or removed), delete in MetaMCP the servers
the message lists and sync again. Renaming a project keeps its old servers, and
sync names them so that you can delete them.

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
closes registration (the form and SSO) and restarts the container with it closed,
because MetaMCP sets registration from its environment on every start. If you open
it in the MetaMCP settings, the next restart closes it again. The command also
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
  `ai-specs.env` is not written. If its database has no user yet, because a first
  boot was cut short, the bootstrap does run.
- A configured URL without a port publishes the scheme's default port (`http` 80,
  `https` 443) and `APP_URL`/`NEXT_PUBLIC_APP_URL` omit port 80 (`http://localhost`);
  an explicit non-80 port renders exactly as before (the default
  `http://127.0.0.1:12010` keeps `APP_URL: http://localhost:12010`).
- A URL that is not local (`https://mcp.example.com`) is never installed over: the
  command explains it and stops, so a shared gateway stays where it runs.
- `--no-sync` stops after the install; `--root <dir>` targets another project.
- Re-running is safe: the compose credentials persist, so the database keeps its data.

The wizard offers the same command right after `mcp-gateway` is configured,
and `ai-specs doctor` names it when the gateway is unreachable.

### Running a locally built MetaMCP image

The pinned image (`ghcr.io/parada1104/metamcp:2.6.0`, pinned by digest,
published for `linux/amd64` and `linux/arm64`) already includes the OAuth UI authorization fixes
for the system browser, so most users do not need to override `image`. To test
a custom or locally built MetaMCP (for example on another architecture), build
it for this host's architecture (matching the compose `platform: linux/<arch>`),
point `image` at the tag, and restart the gateway:

```bash
docker build -t metamcp:local https://github.com/parada1104/metamcp.git#664d234312f2d97c1607237fa821d70978242393
```

```toml
[recipes.mcp-gateway.config]
image = "metamcp:local"
```

Then, with the gateway stopped (or on a live one with `--recreate`), run
`ai-specs gateway up`. Only a configured
image gets the availability check: `gateway up` runs `docker image inspect`,
pulls the image when it is absent locally, and fails naming the image when the
pull fails. Leave `image` empty to go back to the pinned image.

### Other architectures

The pinned image is published for `linux/amd64` and `linux/arm64`. On a Docker server of
another architecture, `ai-specs gateway up` stops before writing, installing or
pulling anything. Docker itself is fine: build the image from the fork and set
`image` (above), or use `runtime = "local"`.

### Local runtime

With `runtime = "local"`, `ai-specs gateway up` installs MetaMCP on this host
from https://github.com/parada1104/metamcp, pinned to commit
`664d234312f2d97c1607237fa821d70978242393`, into
`<AI_SPECS_HOME>/metamcp/local/664d234/`. It asks first (or takes `--yes`).

You provide these; ai-specs installs and starts none of them:

- Linux or macOS
- Node 20.19 or newer
- pnpm 10
- git
- a running PostgreSQL 13 or newer, with an empty database and a user for it

Store the connection URL once:

```bash
ai-specs credentials set METAMCP_DATABASE_URL   # postgresql://USER:PASSWORD@HOST:5432/DATABASE
ai-specs gateway up
```

The port in `url` (default 12010) and MetaMCP's backend port, 12009 (not
configurable), are both served on 127.0.0.1 only.

Any signed-in MetaMCP user can add stdio servers, which run commands where MetaMCP
runs. So once the administrator exists, `gateway up` closes registration, both
the form and SSO. To add another person, open it in the MetaMCP settings and close
it again afterwards.

- Running it again while it is up does nothing; when it is installed but
  stopped, it starts it.
- `ai-specs gateway up --recreate` rebuilds and restarts it.
- It does not start by itself after a restart of the machine: run
  `ai-specs gateway up` again.
- `ai-specs gateway down` stops it.
- Logs: `<AI_SPECS_HOME>/metamcp/local/metamcp.log` and `build.log`.
- MetaMCP does not inherit your shell's variables, only the basic ones (`PATH`,
  `HOME`, locale, proxy and CA certificates). A stdio server that needs another one
  must declare it in the `env` of its own `[mcp.<name>]`.

### Manual fallback

If you run MetaMCP yourself, start it however you like. `ai-specs sync` copies the
endpoint API key when the gateway has one named `ai-specs-endpoint`; otherwise
store yours with `ai-specs credentials set METAMCP_ENDPOINT_KEY`. Put the admin email and password in `ai-specs credentials set <NAME>`
(or in the process environment or `ai-specs.env` under the recipe's variable names).
`ai-specs gateway up` then reports the gateway as already running and does nothing
(unless `--recreate` regenerates its compose sources and restarts it).

### Limitations

- No reverse import: what you change in the gateway UI does not flow back into
  `ai-specs.toml`. The manifest stays the source of truth for this project's
  servers.
- Servers registered by an earlier version carry no project identity. One whose
  name this project declares is taken over and stamped. Any other stays in the
  namespace and is never deleted: sync warns, and you delete it in MetaMCP if
  nobody uses it.
- While someone still syncs the project with ai-specs 1.0.0, that version removes
  the identity from its servers and the next sync adds it again.
- A project whose servers all stay outside the gateway leaves no record of who
  owns its name, so another project with that name is not detected.
- Global servers are the operator's: the CLI never touches them, not even their
  namespace membership.

---
name: mcp-gateway
description: >
  Use and troubleshoot the opt-in MetaMCP gateway that the mcp-gateway recipe
  manages.
license: MIT
metadata:
  author: ai-specs
  version: "1.0"
  scope: runtime
  auto_invoke:
    - "Configuring or debugging the MCP gateway (MetaMCP)"
---

# MCP Gateway

The `mcp-gateway` recipe puts a MetaMCP gateway in front of this project's MCP
servers and gives every agent one http entry (default name `gateway`). MetaMCP
is the only provider. Nothing is enabled by default. For a plain URL connection,
write a normal `[mcp.<name>]` entry instead.

## Config

- `provider`: `metamcp` (the only value). `mode`: `managed` (the only value).
- `url`: MetaMCP base URL, default `http://127.0.0.1:12010`.
- `auth_env`: the **name** of the env variable holding the endpoint API key,
  default `METAMCP_ENDPOINT_KEY`. The value lives in `ai-specs.env` (or the
  process environment or credentials), never in `ai-specs.toml`.
- `runtime`: `container` (default), `local` or `remote`.
- `server_name`: entry name, default `gateway`.

## Credentials (names only, never values)

- MetaMCP administrator: the values of `admin_email_env` / `admin_password_env`
  live in the global `ai-specs credentials` store
  (`ai-specs credentials set <NAME>`). Precedence: process env > `ai-specs.env` >
  credentials. Projects whose secrets come from CI/CD env vars are not migrated.

## Coming from executor or composio

Those providers, and `custom`, were retired. `ai-specs sync` turns the old
connection into a normal `[mcp.<server_name>]` entry and removes the recipe
section; agents keep the same URL and header.

## Troubleshooting

- `ai-specs doctor` says a provider was retired: run `ai-specs sync`.
- `ai-specs doctor` WARN on `auth_env`: run `ai-specs sync`, which copies the
  gateway's `ai-specs-endpoint` key into `ai-specs.env` (`ai-specs gateway up`
  first if the gateway is not running). If sync says there is no key, create one
  in the MetaMCP UI and run `ai-specs credentials set <auth_env>`.
- Never paste a credential into the manifest, chat, or generated files.

## Sync

Sync reconciles this project's
MCP servers into a MetaMCP gateway and hands every agent one endpoint.

- Run `ai-specs sync` with `ai-specs.env` loaded: the `${VAR}` values in each
  server's `env` are resolved and **stored in the gateway**, so the MCP runs with
  the right environment regardless of the agent UI.
- The agent files then contain only `{url}/metamcp/<project>/mcp` with
  `x-api-key: ${<auth_env>}`; the individual `[mcp.*]` entries disappear from
  them.
- `runtime` (`local` | `container` | `remote`, default `container`) says where
  the gateway runs and gates registration per server kind: host binaries
  (path commands) need to exist on disk under `local`, a verified linux
  artifact (the host binary's release tag, installed and mounted by
  `ai-specs gateway up`, which refuses while an existing one lacks its
  `install.json` receipt) under `container`, and never
  register under `remote`; portable commands (`npx`/`uvx`) need `PATH` under
  `local`, must exist in the MetaMCP image under `container`, and register
  unchecked under `remote`; `docker run` never works under `container` (no
  docker CLI/socket in the image); HTTP registers everywhere. Incompatible
  servers are **held** — warned, not created/updated, existing registration
  kept — never silently registered with a host path inside a container.
  A bare `ai-specs` command is the managed CLI kind: under `container` it
  needs the verified linux CLI artifact of the running version mounted ro at
  `/usr/local/bin/ai-specs` (installed by `ai-specs gateway up`, which refuses
  without rewriting the compose when it cannot install/verify it or an
  existing cached artifact is unverified); an `ai-specs mcp vault-fs` server
  also needs its `CANONICAL_VAULT_PATH` directory mounted rw at the same path,
  and sync holds it until both mount lines are in the compose.
- `image` (default: the pinned `ghcr.io/parada1104/metamcp:2.6.0`):
  optional docker image override for the CLI-managed container; empty means the
  pin. The pinned fork image (a release, for `linux/amd64` and `linux/arm64`; on another
  architecture build it or use `runtime = "local"`) already
  includes system-browser OAuth UI authorization support, so no override is
  needed for OAuth servers. To test a custom or locally built MetaMCP (for
  example on another architecture), run
  `docker build -t metamcp:local https://github.com/parada1104/metamcp.git#664d234312f2d97c1607237fa821d70978242393`,
  set `[recipes.mcp-gateway.config] image = "metamcp:local"`, then (gateway
  stopped, or live with `--recreate`) `ai-specs gateway up`. Only a configured
  image is inspected/pulled when absent; a failed pull errors naming the image
  (build it or clear `image`). No launcher scripts.
- Removing an `[mcp.<name>]` from the manifest removes it from the namespace and
  deletes the server on the next sync. Never delete a project server by hand in
  the UI: the next sync will recreate it.
- Global servers are registered in the gateway and added to the project
  namespace **by hand, once**. Reconciliation owns only `<project>-<name>`
  servers: it never creates, modifies or deletes any other member, and a foreign
  member survives every re-sync and every project-server deletion.
- The management API needs a session, not an API key: store the values named by
  `admin_email_env` / `admin_password_env` with `ai-specs credentials set <NAME>`
  (a process or `ai-specs.env` value of the same name overrides them). An `sk_mt_...` key
  is only good for MCP endpoints.
- Troubleshooting: `ai-specs doctor` reports an unreachable gateway, missing
  administrator credentials or a missing project endpoint. There is no reverse
  import — the gateway UI never edits the manifest.

## Guided install

- `ai-specs gateway up` is the one command: it installs and starts a local MetaMCP
  when nothing answers (pinned image, CLI-managed compose), creates the
  administrator and the endpoint API key, stores the administrator values in the
  global credentials store, writes the endpoint API key into `ai-specs.env`, and
  offers the first sync. `--yes` for unattended, `--no-sync` to stop after the
  install, `--root <dir>` for another project. A configured URL without a port
  publishes the scheme's default port (`http` 80, `https` 443) and
  `APP_URL`/`NEXT_PUBLIC_APP_URL` omit port 80 (`http://localhost`); an explicit
  non-80 port (default `http://127.0.0.1:12010`) renders unchanged.
- It is idempotent: a gateway that answers is left untouched, and re-running keeps
  the generated compose credentials so the database survives. To apply new
  compose content (mounts, image) to a live gateway, `gateway up --recreate`
  re-runs every validation (a refusal leaves the compose untouched, no docker
  call), regenerates the compose and runs `docker compose … up -d` — the named
  pgdata volume and persisted secrets are kept, only changed services recreate.
- It never installs over a remote URL. For a shared gateway, start it where it runs
  and set `[recipes.mcp-gateway.config] url` accordingly; the command then reports
  it as already running.
- Runtime matters: `local` installs MetaMCP from the pinned commit of the fork's
  `main` on this host (needs Node 20.19+, pnpm 10, git and a Postgres whose URL is
  in `METAMCP_DATABASE_URL`; `ai-specs gateway down` stops it), `remote` installs
  nothing, and `container` installs a missing verified linux artifact for host
  managed binaries (e.g. `jinna`) and mounts it read-only over the host path in
  the compose (`platform: linux/<arch>`), so regenerating the compose keeps it.
- It writes the administrator values only to the credentials store and the endpoint
  API key only to `ai-specs.env`, under the recipe's variable names (`auth_env` for
  the key). It fills only what is missing, so an operator value always wins.

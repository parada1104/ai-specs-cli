# Recipe catalog

The recipes `ai-specs` ships in its catalog, what each one is for, and the
config it expects in `ai-specs/ai-specs.toml`. Enable a recipe with
`[recipes.<id>] enabled = true`, set any config under
`[recipes.<id>.config]`, then run `ai-specs sync` to materialize its skills,
commands, templates, and docs. Catalog `version` in `recipe list` is
informational only — no per-recipe pin is required.

- For the **full documentation map**, see [`docs/README.md`](README.md).
- For the **schema** of `recipe.toml` and `[config]` fields, see
  [`docs/recipe-schema.md`](recipe-schema.md).
- For the **manifest** side (`[recipes.<id>]`, `[recipes.<id>.config]`,
  `[[bindings]]`), see [`docs/ai-specs-toml.md`](ai-specs-toml.md).
- For the **capability model** (how recipes compose), see
  [`docs/capabilities.md`](capabilities.md).

Run `ai-specs recipe list` to see which catalog recipes are installed vs.
available in a project.

## Agent-assisted configuration

For a non-interactive, reviewable setup flow, an agent can use the additive
helper `ai-specs recipe configure <id> [path]`:

1. Inspect with `--inspect --json` and ground the recommendation in the schema,
   existing config, repository topology, MCP state, and CLI dependencies.
2. Show proposed keys, preserved keys, assumptions, and planned verification;
   wait for explicit user approval before applying.
3. Apply approved values with repeatable `--set KEY=VALUE`; add `--sync` to run
   synchronization and doctor verification. `--dry-run` never writes.
4. Report `status`, changed/unchanged/preserved keys, preflight, sync, verify,
   assumptions, drift, and version gaps. Exit 3 rejects input; exit 4 blocks a
   CLI-version preflight before any write. Partial sync failures are not
   reported as complete.

The helper preserves unmentioned manifest keys, comments, and project override
files. It never accepts secret-shaped literals; use `${env:VAR}` references or
redaction. The interactive `ai-specs configure-recipes` wizard remains
unchanged, and `ai-specs recipe init` remains read-only and does not sync.

The broader evidence MVP covers `worktree-flow` topology grounding without an
`init.md`, `tracker-flow` MCP/secrets/init guidance, and
`plan-build-flow` plain config. Runtime evidence lives in the existing
`tests/evals/` system as an additive client; deterministic helper tests remain
the merge gate. An optional Orca/OMP orchestration skill may invoke the
existing live runners across runtimes and aggregate per-runtime results, but it
is not a runtime, runner, scoring service, or prerequisite. Running the shell
runner directly produces the same scenario semantics and verdicts.

## Two tiers

Recipes come in two tiers (see [`docs/capabilities.md`](capabilities.md)):

- **Foundational** — a reusable, tool-agnostic *pattern*. Speaks in terms of
  capabilities, never a vendor. Configurable.
- **Specific** — a concrete integration that *provides* a capability for a named
  tool/service.

A project assembles its harness by picking foundational recipes plus a concrete
provider per capability; swapping the provider (Trello → Jira, GitHub → GitLab)
never touches the foundational layer.

## At a glance

| Recipe | Tier | Focus | Provides capability | Installs MCP | Key config |
|--------|------|-------|---------------------|--------------|------------|
| [`playwright-ui-flow`](#playwright-ui-flow) | Specific | Playwright UI test/smoke discipline + CLI surface; optional Playwright MCP (`mcp = true`) | `ui-browser-testing` | `playwright` | `ui_test_command`, `ui_smoke_command`, `playwright_config`, `mcp` |
| [`mcp-gateway`](#mcp-gateway) | Specific | Opt-in MetaMCP gateway in front of the project's MCP servers (off by default) | — | `gateway` (computed from config) | `url`, `auth_env`, `runtime`, `server_name` |
| [`plan-build-flow`](#plan-build-flow) | Foundational | Ambient skill-only plan/build workflow (no slash commands) | `plan-build-flow` | — | `artifact_store_default`, `mode` |
| [`worktree-flow`](#worktree-flow) | Foundational | Isolated `.worktrees/` + safe post-merge cleanup (standalone / monorepo-apps / monorepo-submodules) | `worktree-isolation`, `worktree-cleanup` | — | `worktrees_dir`, `integration_branch`, `auto_remove_merged`, `repo_topology` (deprecated alias of `[project].repo_topology`), `gate_mode`, `gate_scope`, `WORKTREE_GATE_PROTECTED` |
| [`vcs-flow`](#vcs-flow) | Specific | Branch → PR/MR → approval-gated merge (GitHub, GitLab or Bitbucket via `provider`) | `vcs-pr-flow` | — | `provider`, `base_branch`, `expected_owner`, `auto_switch_account`, `pr_template` |
| [`tracker-flow`](#tracker-flow) | Specific | Provider-neutral tracker integration (Trello, Linear, jinna/OpenProject or Jira via `provider`) + item-per-change gate | `tracker` | `trello`, `linear`, `jinna`, `jira` (per provider) | **`provider`**, `board_id` (trello), `team_key` (linear), `project` (jinna), `project_key` (jira), `item_template`, `default_list`, `epic_list`, `gate_mode` |
| [`vault-canonical-store`](#vault-canonical-store) | Specific | Durable decisions/handoffs in your Obsidian vault through the Obsidian CLI; optional filesystem MCP (`mcp = true`) | `canonical-store` | `vault-canonical` (off by default) | `vault_scope`, `mcp`, `decisions_folder`, `sessions_folder` |
| [`engram-memory`](#engram-memory) | Specific | Engram memory through its own integration in Claude Code, Pi, Codex and OpenCode, installed once per user by `ai-specs setup` | `memory` | — | — |

---


## CLI prerequisites

Recipes that shell out to external CLIs declare them via `[[deps.cli]]` in
`recipe.toml`. `ai-specs doctor` emits WARN (required) / INFO (optional) when a
binary is missing; the config wizard shows the same guidance. Nothing is installed
without a yes; the table says which tools ai-specs can install and which you bring.

| Recipe | Host needs | When | Who installs it |
|--------|------------|------|-----------------|
| `worktree-flow`, `plan-build-flow`, `tracker-flow`, `vcs-flow` | `git` >= 2.31 | always | you |
| `vcs-flow` | `gh` >= 2.40.0 | `provider = github` | ai-specs, after a yes |
| `vcs-flow` | `glab` >= 1.37.0 and `jq` | `provider = gitlab` | ai-specs, after a yes |
| `vcs-flow` | no CLI (Atlassian Remote MCP v2 over HTTP with OAuth 2.1 DCR) | `provider = bitbucket` | nothing to install |
| `mcp-gateway` | Docker + Compose | managed `container` runtime only | you |
| `playwright-ui-flow` | Node >= 20 (`npx`) | always | you |
| `playwright-ui-flow` | Chromium | running UI tests or the Playwright MCP | ai-specs, after a yes |
| `vault-canonical-store` | `obsidian`, the command line interface of the Obsidian desktop app | `mcp = false` (default) | you |
| `vault-canonical-store` | `npx` | `mcp = true` | you |
| `engram-memory` | `engram` >= 3.9.0; `jq` for the hooks of Claude Code and Codex | always | ai-specs, after a yes |

`tracker-flow` needs no CLI for its providers: all four use a remote HTTP OAuth MCP
(`https://mcp.trello.com/v1`, `https://mcp.linear.app/mcp`,
`${OPENPROJECT_BASE_URL}/mcp`, `https://mcp.atlassian.com/v2/mcp`).

Run `ai-specs deps install` to install `gh`, `glab`, `jq`, `engram` and Chromium; it asks
before installing anything.


## jinna-mcp-recipe (retired — folded into `tracker-flow`)

`jinna-mcp-recipe` has been folded into [`tracker-flow`](#tracker-flow) under
`provider = "jinna"`. `ai-specs sync` automatically migrates legacy
`[recipes.jinna-mcp-recipe]` manifests into `[recipes.tracker-flow]`.
Until synced, `ai-specs doctor` warns on unmigrated `[recipes.jinna-mcp-recipe]`.


## session-context (retired)

`session-context` was retired into the core bundled skills (ROB-7). `session-bootstrap` and
`context-precedence` now ship with every project on `ai-specs sync`, without enabling a recipe.
`ai-specs sync` removes a leftover `[recipes.session-context]` segment from
`ai-specs/ai-specs.toml` and prints `  ✓ recipe 'session-context' is retired (now core: session-bootstrap, context-precedence); removed it from ai-specs/ai-specs.toml`.
Drop any `ai-specs recipe add session-context` from your scripts: it is no longer a catalog recipe.

## tdd-flow (retired)

`tdd-flow` was removed from the catalog without a replacement recipe. What it needed is part of the
CLI: declare the test command in `[project].test_command` (see
[`ai-specs-toml.md`](ai-specs-toml.md#project)) and run it with
[`ai-specs verify`](verify-receipt.md).

On a project that still enables it, `ai-specs sync`:

- first moves an old `[recipes.tdd-flow.config].test_command` to `[project].test_command`. If
  `[project].test_command` already holds a different value, sync stops with
  `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value`
  and leaves `ai-specs.toml` untouched: keep one of the two values and run it again;
- removes `[recipes.tdd-flow]` and any `[[bindings]]` entry naming it, keeps your comments, and prints
  `  ✓ recipe 'tdd-flow' is retired (use [project].test_command and ai-specs verify); removed it from ai-specs/ai-specs.toml`;
- removes the skill, the `/tdd` command and the README older versions materialized. A README you edited
  stays where it is; an edited `/tdd` command is saved to the project cache and sync prints its path.

Drop any `ai-specs recipe add tdd-flow` from your scripts: it is no longer a catalog recipe.

## playwright-ui-flow

**Playwright UI test/smoke discipline + CLI surface, with an optional Playwright
MCP.** Canonical `ui-browser-testing` capability: when to run suites/smokes,
CLI-first precedence, and evidence before merge. Complements the project's
non-UI tests (`[project].test_command`); it does not replace them. Set `mcp = true` to also render the `playwright` MCP preset for
exploratory automation. The former `playwright-mcp` recipe is merged here.

- **Provides:** skills `ui-browser-testing`, `playwright-cli`, `playwright-mcp`,
  command `/ui-smoke`; capability `ui-browser-testing`; MCP preset `playwright`
  (only with `mcp = true`).
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `ui_test_command` | string | no | _(unset)_ | Full UI suite command (e.g. `npx playwright test`). |
  | `ui_smoke_command` | string | no | _(unset)_ | Fast smoke subset (e.g. `npx playwright test --grep @smoke`). |
  | `playwright_config` | string | no | _(unset)_ | Path to `playwright.config.*` when non-standard; rendered as `--config <path>` in AGENTS.md (after `--` for `npm run`; single-quoted when it contains spaces or shell characters). |
  | `mcp` | bool | no | `false` | Render the `playwright` MCP preset (`npx -y @playwright/mcp@latest --headless`). Dropped with a warning when the managed mcp-gateway runs in a container. |

- **Overrides:** tune the MCP with a partial `[mcp.playwright]` in the manifest
  (`command` is inherited from the preset). When the preset is not rendered, a
  partial override without `command` or `url` is skipped with a warning.
- **Environment checks:** on sync, warnings (never fatal) for a missing `node`,
  missing Playwright browsers (`npx playwright install`) and a missing
  `playwright_config` file.
- **Migration:** `[recipes.playwright-mcp]` is migrated on sync to
  `[recipes.playwright-ui-flow]` with `mcp = true`.
- **Full README:** [`catalog/recipes/playwright-ui-flow/README.md`](../catalog/recipes/playwright-ui-flow/README.md)

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
ui_test_command = "npx playwright test"
ui_smoke_command = "npx playwright test --grep @smoke"
mcp = true
```

## engram-memory

**Engram as the agents' memory.** The project only declares that it wants it; each person
runs `ai-specs setup` once, chooses the agents, and Engram installs its own integration for
their user. ai-specs adds no text, skill, hook or MCP server of its own.

- **Provides:** capability `memory`. Nothing is rendered in the project besides its README.
- **Agents:** `claude`, `pi`, `codex` (approve its hooks with `/hooks`) and `opencode`.
  Engram's hooks do not run unchanged in `cursor`, `gemini`, `copilot`, `omp` or
  `antigravity`, so they are left out.
- **Checks:** `ai-specs sync` prints one line while an agent of the project lacks it.
  `ai-specs doctor` shows each agent and warns about a second Engram with the command that
  removes it.
- **Config:** none.
- **Full README:** [`catalog/recipes/engram-memory/README.md`](../catalog/recipes/engram-memory/README.md)

```toml
[recipes.engram-memory]
enabled = true
```

## mcp-gateway

**Opt-in MetaMCP gateway.** Sync registers every `[mcp.*]` server of the project
in a [MetaMCP](https://github.com/parada1104/metamcp) gateway and leaves each
agent with one http entry, `[mcp.<server_name>]`. MetaMCP is the only provider.
**Nothing is enabled by default**: a project that does not enable
`[recipes.mcp-gateway]` gets unchanged generated files. For a plain URL
connection, write a normal `[mcp.<name>]` entry instead.

- **Provides:** skill `mcp-gateway`; the MCP entry is computed, not a preset.
- **Host requirements:** `runtime = "container"`: Docker with `docker compose`.
  `runtime = "local"`: Node 20.19+, pnpm 10, git and a running Postgres 13+.
- **Config:**

| Key | Required | Default | Meaning |
|-----|----------|---------|---------|
| `provider` | no | `metamcp` | the only provider |
| `mode` | no | `managed` | the only mode |
| `runtime` | no | `container` | `local` (gateway on this host), `container` (CLI-managed dockerized MetaMCP) or `remote` (gateway elsewhere) |
| `image` | no | pinned `ghcr.io/parada1104/metamcp:2.6.0` | optional docker image override for the CLI-managed container; empty/absent uses the pinned release of the fork (`linux/amd64` and `linux/arm64`, includes system-browser OAuth UI support) |
| `url` | no | `http://127.0.0.1:12010` | MetaMCP base URL |
| `auth_env` | no | `METAMCP_ENDPOINT_KEY` | **Name** of the env variable holding the endpoint API key (value in `ai-specs.env`, never in the manifest) |
| `server_name` | no | `gateway` | Name of the generated `[mcp.<server_name>]` entry |
| `admin_email_env` | no | `METAMCP_ADMIN_EMAIL` | name of the variable holding the MetaMCP administrator email (the value lives in the global `ai-specs credentials` store) |
| `admin_password_env` | no | `METAMCP_ADMIN_PASSWORD` | name of the variable holding the MetaMCP administrator password (the value lives in the global `ai-specs credentials` store) |

- **Coming from executor or composio:** `executor`, `executor-cloud`,
  `composio` and `custom` were retired. `ai-specs sync` writes the connection a
  project had as a normal `[mcp.<server_name>]` entry (same URL and header),
  removes the recipe section and says so.

### What sync does

- every `[mcp.<name>]` is reconciled in the gateway as `<project>-<name>`, STDIO
  with command/args/env or HTTP with url/headers;
- `env` placeholders (`${VAR}`) are **resolved to their values** and stored in
  the gateway's database, so the MCPs run inside the gateway with the right
  environment even when the agent UI loads no env;
- the namespace `<project>` and the endpoint `<project>` are reconciled; the
  agents receive only `http://<gateway>/metamcp/<project>/mcp` with
  `x-api-key: ${<auth_env>}` and the individual `[mcp.*]` servers stop being
  rendered;
- reconciliation is complete: deleting an `[mcp.*]` from the manifest removes it
  from the namespace and **deletes** the server, so no orphans accumulate, and
  names it;
- each server description records which project wrote it, as hashes of its
  `origin` remote and repository location. When another project already uses the
  name `<project>` in the gateway, sync fails and writes nothing there, and
  `ai-specs doctor` warns: set a different `[project].name`, or, if nobody else
  uses that name any more, delete the listed servers in MetaMCP. Servers registered by an earlier version that the project no
  longer declares are warned about and never deleted;
- servers the operator registered by hand (globals) are untouched: add them to
  the project namespace once in the gateway UI and every later sync keeps them,
  because reconciliation only owns `<project>-*` servers and always carries
  foreign members back.
- `image` optionally overrides the docker image for the CLI-managed container
  (empty means the pinned `ghcr.io/parada1104/metamcp:2.6.0`, published
  for `linux/amd64` and `linux/arm64`; on another architecture `gateway up` stops before
  changing anything). To run your own build:
  `docker build -t metamcp:local https://github.com/parada1104/metamcp.git#664d234312f2d97c1607237fa821d70978242393`,
  set `[recipes.mcp-gateway.config] image = "metamcp:local"`, then (gateway
  stopped, or live with `--recreate`) `ai-specs gateway up`. Only a configured
  image is inspected when `gateway up` starts it and pulled when absent
  locally; a failed pull errors naming the image (build it or clear `image`).
- `runtime` gates which servers may register: host binaries need to exist on
  disk (`local`), a verified linux artifact mounted over the host path by the
  generated compose (`container`, installed by `gateway up` for the host's own
  release tag; an existing linux artifact without its `install.json` receipt
  makes `gateway up` refuse without rewriting the compose), and never
  register for a `remote` gateway; portable `npx`/`uvx` need `PATH` (`local`)
  or image presence (`container`: `node`, `npx`, `npm`, `uv`, `uvx`, `python3`)
  and register unchecked for `remote`; bare portable commands outside the image
  and `docker run` are incompatible under `container` (no
  docker CLI/socket in the image); a bare `ai-specs` is the managed CLI, which
  under `container` runs from the verified linux CLI artifact of the running
  version mounted ro at `/usr/local/bin/ai-specs`, plus — for
  `ai-specs mcp vault-fs` — its `CANONICAL_VAULT_PATH` mounted rw at the same
  path (`gateway up` installs the artifact and refuses without rewriting the
  compose when install/verification fails or the vault directory is missing;
  sync holds the server until both mounts are in the compose). Incompatible servers are **held** — warned
  naming server, kind and runtime, never created/updated, an existing
  registration kept untouched. HTTP servers register in every runtime.

Administration needs a real MetaMCP session: the CLI signs in with the email and
password whose **variable names** the recipe declares (`admin_email_env`,
`admin_password_env`), and the values live in the global `ai-specs credentials` store (`ai-specs credentials set <NAME>`). A process or `ai-specs.env` value of the same name overrides it; projects whose secrets come from CI/CD environment variables are not migrated. An `sk_mt_...` API
key authenticates MCP endpoints, not the management API.

The endpoint API key goes in the variable named by `auth_env`. `ai-specs gateway
up` creates it on the first boot and writes it to `ai-specs.env`. For a gateway
that is already running, `ai-specs sync` copies the existing `ai-specs-endpoint`
key there when the variable has no value. Sync never creates a key: if there is
none, create one in the MetaMCP UI and store it with
`ai-specs credentials set METAMCP_ENDPOINT_KEY`.

```bash
ai-specs gateway up            # asks before installing; --yes for unattended
ai-specs gateway up --recreate --yes  # regenerate the compose and restart a live gateway
```

`gateway up` installs and starts a CLI-managed MetaMCP when the configured local
URL answers nothing (own compose file under `<AI_SPECS_HOME>/metamcp/`, pinned
image, generated credentials), creates the administrator and the endpoint API key
through the API, stores the administrator values in the global `ai-specs credentials`
store and writes only the endpoint API key into `ai-specs.env`, without overwriting what is
already set, and offers the first sync. A gateway that already answers is left
alone, unless `--recreate` is given: it re-runs every validation first (a refusal
leaves the compose untouched and runs no docker), then regenerates the compose and
runs `docker compose … up -d`, recreating only changed services (the named pgdata
volume and persisted compose secrets are kept). A configured URL without a port
publishes the scheme's default port (`http` 80, `https` 443) and
`APP_URL`/`NEXT_PUBLIC_APP_URL` omit port 80 (`http://localhost`); an explicit
non-80 port — the default `http://127.0.0.1:12010` included — renders exactly as
before. A remote URL is never installed over. The recipe wizard offers the same
command, and the doctor names it when the gateway is unreachable.

With `runtime = "local"`, `gateway up` instead installs MetaMCP on this host
from the fork, pinned to commit `664d234`, and starts it on 127.0.0.1
with registration closed (`ai-specs gateway down` stops it). You provide Node 20.19+, pnpm 10, git and a
running Postgres 13+ whose URL is stored as `METAMCP_DATABASE_URL`; see the
recipe README.

There is **no reverse import**: a change made in the gateway UI does not flow back
into `ai-specs.toml`; the manifest stays the only source of truth for this
project's servers.

- **Full README:** [`catalog/recipes/mcp-gateway/README.md`](../catalog/recipes/mcp-gateway/README.md)

```toml
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
provider = "metamcp"
# auth_env = "METAMCP_ENDPOINT_KEY"  # the default
```

## plan-build-flow

**Ambient skill-only change workflow.** The bundled skill auto-invokes on
substantial requests to produce reviewable planning artifacts, waits for human
authorization, then implements, validates, and closes the change — without
`/plan` or `/build` commands. Implementation defers to an isolated-worktree
workflow when one is enabled, without hard-depending on it.

In `openspec` mode, full planning follows `explore -> proposal -> spec/design -> tasks`: spec and
design may run in parallel after proposal, and tasks waits for both. A
host-advertised executor may handle the current phase; absent or unavailable
execution falls back inline, while malformed, partial, or blocked results stop
and preserve state. Standard and Light remain collapsed and unchanged.

One session-level preflight owns execution mode, artifact store, review budget,
delivery strategy, and chain strategy. Plan-build consumes those values without
recollecting or overriding them. Final plan review derives intent, scope, key
decisions, affected areas, risks, open questions, and labeled
recommendations/assumptions from the available artifacts, then requires
explicit accept, adjust, or stop. Automatic mode blocks unresolved product
decisions.

In `openspec` mode it is the sole ceremony/depth classification source (`Light` /
`Standard`), replacing the retired ceremony contract (`Full` was removed); `odd` mode has no
depth or tier — ODD owns the plan, and ai-specs grades only the spec artifacts and
the objective refutations.

Explore, plan, and verify read the promoted specs the request touches first
(`odd/specs/<domain>/spec.md` in `odd` mode, `openspec/specs/<domain>/spec.md` in
`openspec` mode): an orchestrator that delegates exploration passes those spec paths to
the explorer and tells it to read them before scanning code; task logs, evidence and
archives are not bulk-read; code stays ground truth and any drift is reconciled in the
change's delta; verify checks both the delta and the touched promoted invariants.
`ai-specs changes status` lists the promoted specs as `promoted_specs` in `--json`
and as a `specs:` line in text — a report that never blocks or changes the exit.

Delta specifications are promoted before archive by `ai-specs specs promote <slug> --root <root>`:
in `odd` mode each `odd/changes/<slug>/specs/<domain>/spec.md` delta is composed into
`odd/specs/<domain>/spec.md`; in `openspec` mode each
`openspec/changes/<slug>/specs/<domain>/spec.md` delta is composed into
`openspec/specs/<domain>/spec.md`. ADDED
requirements are appended, MODIFIED requirements replace the full canonical block
with the exact same requirement name, unrelated canonical requirements and
sections survive, and a rerun after an interruption is a no-op. A colliding ADDED
requirement, a MODIFIED target that does not exist, an unsupported RENAMED delta,
and a destructive REMOVED delta without explicit approval all block without
writing. Only the promoter writes canonical specs; the guardian only validates
and never mutates them. In `odd` mode any unpromoted delta blocks the pre-merge check, whatever the
change's size; in `openspec` an unpromoted or unresolved Standard delta blocks
the pre-archive and pre-merge checks, and Light and changes without deltas are
unaffected.

`ai-specs migrate --to odd|sdd [--root <dir>] [--dry-run | --apply] [--answer <id>=<option>]... [--answers <file>] [--json]`
migrates a whole project between the OpenSpec layout and the ODD layout, in either direction:
canonical specs, change deltas (a bare `## Requirements` heading can become `## ADDED Requirements`),
plans (`tasks.md` ⇄ `odd/tasks/<change>.md`, `design.md` ⇄ `## Design`, `proposal.md` and other notes
kept verbatim under `## Migrated from OpenSpec`), the archive, and the declared mode. The default is a
dry run. Points it cannot decide alone are printed as `questions[]` (id, context, options,
recommendation); `--apply` exits 3 and writes nothing until each one has an explicit answer. Nothing is
deleted: the previous tree moves into `<git-common-dir>/ai-specs/migrate-backup/<UTC>-to-<target>/`.
It refuses (exit 1) on a mode that does not match the source, uncommitted changes in the paths it
touches, an `abort` answer, or a multi-repo topology; a migrated tree is "nothing to do" (exit 0).
Back to OpenSpec, a missing `proposal.md`/`design.md` is a marked skeleton to complete, never invented
content. `ai-specs guide migrate` has the steps an agent follows with the user. Canonical specs move
byte-identical, so R-a pairs each deletion with its addition in the other tree and the migration
branch passes it; a spec the target tree already held is a deletion with no counterpart, which the
plan names in an `R-a:` warning (the command never fabricates a delta or an archive to silence it).

`ai-specs specs migrate-to-odd [--root <dir>] [--domain <name>]... [--dry-run]` moves canonical
domains from `openspec/specs/<domain>` to `odd/specs/<domain>` as a pure rename (`spec.md` bytes are
never edited). It requires `[recipes.plan-build-flow.config] mode = "odd"`, is idempotent (a domain
already under `odd/specs` is reported as already-migrated), refuses with exit 1 and moves nothing
when a domain exists in both trees, and after a real run lists the remaining references to
`openspec/specs` so the operator can finish the sweep.

OpenSpec archive-tail uses the canonical dated destination
`openspec/changes/archive/YYYY-MM-DD-<slug>/` with a valid ISO calendar date.
The exact undated `archive/<slug>/` form remains a legacy fallback only when no
dated candidate exists. The pre-merge guardian inspects only direct children,
rejects invalid or near-match names, and fails closed for multiple dated or
dated-plus-undated candidates.

This OpenSpec archive is Plan Build's change-folder boundary and is separate from
a tracker recipe's `archive-close` checkpoint: `archive-close` is tracker item
closure recorded by the verified worktree cleanup (`ai-specs worktree-cleanup`)
at the merge boundary, never moving the change folder, never inferring closure
from archive state, and writing nothing. The tracker gate's direct mode grades
`pre-merge` only and refuses the retired `archive-close` host alias, naming
`ai-specs worktree-cleanup` as the replacement. The pre-merge artifact guardian
is tracker-free.

- **Provides:** skill `plan-build-flow`; capability `plan-build-flow`.
- **Config:**

  | Key | Type | Required | Default | Accepted values | Description |
  |-----|------|----------|---------|-----------------|-------------|
  | `artifact_store_default` | string | no | `openspec` | `openspec`, `engram`, `both` | External-session persistence preference for planning artifacts; may be overridden in the project manifest and is materialized into the brief during sync. Plan-build readiness is always proven by file-backed artifacts, never by the store selection. |
  | `mode` | string | no | — (absent means `auto`) | `auto`, `odd`, `openspec` | Execution mode of the flow, resolved once per repository: `auto` derives it from the state directory the harness keeps in the Git common directory, `odd` keeps every planning artifact under `odd/`, and `openspec` keeps the OpenSpec change tree. An explicit `odd` or `openspec` wins over the derivation. |

  The generated rule is repository-declared guidance. An external session runtime may
  consume it when asked where planning artifacts should live, but runtime session behavior
  is outside this recipe. Plan-build readiness is always proven by file-backed artifacts
  under the canonical `openspec/changes/<slug>/` tree (`odd/` in odd mode: `odd/changes/<change>/specs/`
  and `odd/specs/`) — in openspec `tasks.md`, tier minimum planning
  files, and `verify-report.md` — never by the store selection; Engram MAY mirror artifacts
  but never replaces them.

  The composed answer is two read-only verbs: `ai-specs changes status` reports the
  phase, what the change owes and the facts behind it, and `ai-specs changes next`
  prints the one next step with the `target:` it was graded against and the
  `checkpoint:` with its posture (`advise` by default; exit `0`/`2`/`3`).
  `ai-specs changes target` records the branch a worktree integrates into —
  inferred from the branch it was cut from, overridden with `--set <branch>
  --reason <text>` — while the project's `integration_branch` stays the default.
  Two declarations are written by hand in `[recipes.plan-build-flow.config]`, like
  `high_risk_paths` and `product_exclude`, because the recipe schema models
  scalars only: `require = ["merge"]` turns the merge-time rules R3/R4/R5 from
  advice into blockers, and `risk_thresholds = { lines = 1000, modules = 5 }`
  overrides the CLI defaults (a malformed value is a note and is not applied).
  With `[project].artifact_scope = "subrepo"` the ODD artifacts live in the
  repository the session runs in (`--root` is that submodule, the manifest stays
  central); see [`artifact-scope.md`](artifact-scope.md).

- **Full README:** [`catalog/recipes/plan-build-flow/README.md`](../catalog/recipes/plan-build-flow/README.md)

```toml
[recipes.plan-build-flow]
enabled = true
version = "1.8.0"

[recipes.plan-build-flow.config]
artifact_store_default = "both"
mode = "auto"
```

### Cross-repository planning boundaries

For a recognized initialized submodule linked worktree, repository **topology**
derives the containing **superproject** as the **central** planning root. The
central `openspec/changes/` tree is the single planning-artifact location for
that cross-repository change: active plans are looked up there and writes remain
limited to that subtree, never to arbitrary superproject production paths.
**Standalone** and non-submodule worktrees retain nearest-root behavior. An
unresolved relationship is **fail-safe** and does not guess an unrelated parent.
There is **no duplication** and **no orchestration**: the recipe does not copy,
synchronize, or create duplicate repository-local plans, worktrees, branches, or
pull requests.

## worktree-flow

**Isolated git worktrees under `.worktrees/` with safe post-merge cleanup.**
File-writing change work runs in a dedicated worktree; pure exploration stays
outside one. The bundled cleanup command (`ai-specs worktree-cleanup`) removes only merged + clean worktrees
(detecting regular, squash, and rebase merges by patch-id, plus a PR merge commit
proven reachable from a resolved base candidate), preserves dirty and unmerged
ones, and never touches the main worktree. A remote branch is deleted only when the
integration branch of that remote has its current tip in its history, whoever pushed it; after
a squash or a rebase, only when that tip is the commit that was checked and every push to it
came from this clone.

- **Provides:** skill `worktree-flow`, commands `/worktree-new`,
  `/worktree-clean`, the CLI verb `ai-specs worktree-cleanup`, and a
  `worktree-gate` runtime hook (`[[provides.hooks]]`) that blocks writes to the main worktree on
  protected branches, supports `gate_mode` dispatch (`always` / `ask` / `off`),
  and applies the proven-topology `gate_scope` policy — see
  [`docs/runtime-hooks.md`](runtime-hooks.md); capabilities
  `worktree-isolation`, `worktree-cleanup`.
- **Gate implementation:** the gate ships inside the single zero-dependency
  Go CLI. `gate_impl` accepts `auto` (default) or `go`; both use the CLI's
  `worktree-gate` route. No launcher and no `.sh` file is written into the
  project: every harness's runtime hook carries the CLI command, and the gate
  reads its policy from the per-project sync snapshot. There are no separate
  gate release assets, cache acquisitions, or checksum trust root. If no CLI
  resolves, the hook fails open with one stderr warning and `ai-specs doctor`
  reports ERROR. `ai-specs doctor` reports the resolved implementation and
  version; `gate_impl = bash` is rejected at sync.
- **Gate provenance:** sync records, in `ai-specs/.ai-specs.lock`, the exact
  bytes the CLI last rendered for any materialized hook. Because the gate hooks
  are CLI-served, a `worktree-gate.sh` still on disk is a stale pre-migration
  launcher: `ai-specs doctor` reports it as a WARN with `rm <path> && ai-specs
  sync`, and sync itself neither rewrites nor removes it (it holds no record).
  `--refresh-gates` still refreshes a genuinely materialized hook after backing
  up its pre-refresh bytes; it has no gate-hook subject any more.
- **Worktree ledger port (cleanup classification):** cleanup classifies each
  candidate through the pure `ledger.EvaluateWorktree` domain port of the same Go
  binary — a deterministic evaluator over a normalized observation (`detached`,
  `dirty`, `ownCommits`, `localMerged`, `prMergeCommit`, `mergeCommitInBase`) returning `detached`
  / `dirty` / `no commits of its own` / `merged` / `unmerged` in safety order. It reuses no Tracker
  witness/store/checkpoint, and its accepted observations are pinned by a JSON golden
  corpus under
  `catalog/recipes/worktree-flow/gate/ledger/testdata/worktree-ledger-corpus/`.
  Cleanup stays the Go actuator and owns every destructive check; the optional
  provider seam is read-only acquisition — after local proofs are inconclusive it may
  run `gh pr list --head <branch> --state all --json mergeCommit` and accept a merge
  commit only when reachable from an already-resolved local base candidate, failing
  closed otherwise. No provider API mutation is performed.
- **Topologies:** `standalone`, `monorepo-apps` (naming-only), and
  `monorepo-submodules` (per-submodule `git -C` create + cleanup enumeration
  under a shared superproject `worktrees_dir`).
- **Config:**

  | Key | Type | Default | Description |
  |-----|------|---------|-------------|
  | `worktrees_dir` | string | `.worktrees` | Directory holding per-change worktrees. |
  | `integration_branch` | string | `main` | Branch worktrees are created from and merged into. |
  | `auto_remove_merged` | boolean | `true` | `false` turns every removal off: worktrees, local branches and remote branches. |
  | `gate_mode` | string | `always` | Main-worktree gate mode. `always` keeps the current block (+ worktree guidance), `ask` blocks and tells the agent to ask the user for a destination (worktree / feature branch / explicit protected-branch override), and `off` disables the gate. |
  | `gate_scope` | string | `auto` | Scope policy: `auto` / `superrepo` / `subrepo`; only proven canonical `<superrepo>/openspec/changes/**` planning paths are excepted. |
  | `gate_impl` | string | `auto` | Gate implementation: `auto` / `go` (see "Gate implementation" above). |
  | `WORKTREE_GATE_SCOPE` | string | — | Optional invocation override; invalid values warn and fall back to the stamped scope. |
  | `repo_topology` | string | — | **Deprecated alias.** Topology is declared once in `[project].repo_topology` (`auto` / `standalone` / `monorepo-apps` / `monorepo-submodules`); the project field wins, and a recipe-only value still works for one migration window with a deprecation marker. Auto detects initialized submodules; never auto-selects `monorepo-apps`. Shared `<worktrees_dir>/<subrepo>-<slug>` layout under submodules; cleanup enumerates per-module. |
  | `WORKTREE_GATE_PROTECTED` | string | `main development` | Space-separated branch names where the `worktree-gate` hook blocks Edit/Write in the main worktree. Passed to the rendered hook as the `WORKTREE_GATE_PROTECTED` env var. |

- **Full README:** [`catalog/recipes/worktree-flow/README.md`](../catalog/recipes/worktree-flow/README.md)

```toml
[recipes.worktree-flow]
enabled = true
version = "1.6.0"

[recipes.worktree-flow.config]
integration_branch = "development"
gate_mode = "always"
gate_scope = "auto"
```

Declare topology on the project instead (CLI-owned, independent of worktree-flow):

```toml
[project]
repo_topology = "auto"
```

## vcs-flow

**Unified branch → PR/MR → merge flow** for GitHub, GitLab and Bitbucket. One
recipe replaces the retired `git-pr-flow`, `gitlab-mr-flow` and
`bitbucket-pr-flow`: `provider` selects the host transport. Merges happen *only* after
explicit user approval. Long-lived heads (`main` / `development` / `staging` /
configured base) are not deleted after merge; prefer `release/vX.Y.Z` into `main`.
Installs an HTTP MCP server (`bitbucket`, `https://mcp.atlassian.com/v2/mcp`) only when
`provider = "bitbucket"`.

- **Provides:** skill `vcs-merge-workflow` (with per-provider adapters under
  `adapters/`), command `/pr-create`; capability `vcs-pr-flow`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `provider` | enum | no | `github` | `github` (gh), `gitlab` (glab + jq) or `bitbucket` (Atlassian Remote MCP v2 over HTTP with OAuth 2.1). Unknown values are rejected by sync. |
  | `base_branch` | string | no | `main` | Base branch the PR/MR targets. |
  | `expected_owner` | string | no | `""` | Account or owner the remote should belong to; activates the auth and owner checks when set. |
  | `auto_switch_account` | boolean | no | `false` | GitHub only: auto-switch the gh account on mismatch (requires gh ≥ 2.50.0). GitLab and Bitbucket block instead. |
  | `pr_template` | string | no | `""` | Optional path strictly inside the project root overriding the materialized `ai-specs/recipes/vcs-flow/pr-template.md` (GitHub/Bitbucket) or `mr-template.md` (GitLab). |

- **CLI / MCP dependencies:** only the selected provider's transport is required:
  `gh` ≥ 2.0.0 for `github`; `glab` and `jq` for `gitlab`; for `bitbucket`, no
  CLI is required — sync provisions the `bitbucket` HTTP MCP server pointing at
  Atlassian's official Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`) with
  OAuth 2.1 Dynamic Client Registration (browser login on first use; no API keys
  or `client_secret` needed). `ai-specs doctor` checks only the configured
  provider's CLI (`github` / `gitlab`).
- **Delivery record:** the flow records the PR/MR URL, provider, base branch,
  approved head SHA and merged SHA with `ai-specs delivery record`.
- **Full README:** [`catalog/recipes/vcs-flow/README.md`](../catalog/recipes/vcs-flow/README.md)

```toml
[recipes.vcs-flow]
enabled = true
version = "1.0.0"

[recipes.vcs-flow.config]
provider = "github"
base_branch = "main"
expected_owner = ""
auto_switch_account = false

[[bindings]]
capability = "vcs-pr-flow"
recipe = "vcs-flow"
```

Migration: sync rewrites an existing `[recipes.git-pr-flow]`,
`[recipes.gitlab-mr-flow]` or `[recipes.bitbucket-pr-flow]` entry to
`[recipes.vcs-flow]` with `provider` set to the old host, keeping `base_branch`
and `expected_owner`.

## tracker-flow

**Provider-neutral tracker integration for the `tracker` capability.** One recipe
serves four providers through `provider`: `trello` (default, a Trello card),
`linear` (a Linear issue through the official Linear remote MCP, OAuth), `jinna`
(an OpenProject work package through the folded `jinna` HTTP OAuth MCP), and `jira`
(a Jira issue through Atlassian Remote MCP v2, OAuth 2.1 DCR). The workflow, the tags
and the tracker ledger are the same for every provider: session bootstrap, item linking,
state sync, progress comments and ledger checkpoints. Only the adapter changes. Replaces
`trello-mcp-workflow` and `jinna-mcp-recipe`; `ai-specs sync` migrates existing manifests.

- **S5 — no migration between providers.** tracker-flow never migrates or copies
  existing Trello boards or cards to Linear, to OpenProject, to Jira, or to any other
  provider. Switching `provider` starts fresh in the new tracker.
- **Provides:** skill `tracker-flow` (shared workflow plus `adapters/{trello,linear,jinna,jira}.md`),
  command `tracker-workflow`, provider-native body templates (`card-template.md`,
  `issue-template.md`, `work-package-template.md`), 6 type-specific item templates
  (`card-*.md`), dual runtime hooks (`tracker-card-gate` + `tracker-card-gate-shell`,
  both served by `ai-specs tracker-card-gate`), capability `tracker`, and per-provider
  MCP presets (`trello`, `linear`, `jinna`, `jira`).
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `provider` | string | no | `trello` | `trello`, `linear`, `jinna` or `jira`. |
  | `item_template` | string | no | `""` | Optional path strictly inside the project root overriding the materialized provider body template. |
  | `board_id` | string | when `provider = trello` | — | Trello board identifier accepted by `https://mcp.trello.com/v1`: 8-char shortLink, board URL (`https://trello.com/b/<shortLink>/...`), or board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). Bare 24-hex legacy objectIds are rejected. |
  | `team_key` | string | when `provider = linear` | — | Linear team key, uppercase (for example `ROB`). |
  | `project` | string | no | `""` | OpenProject project for `provider = jinna`. |
  | `project_key` | string | when `provider = jira` | — | Jira project key, uppercase (for example `PROJ`). |
  | `jira_default_status` | string | no | `In Progress` | Jira: workflow status for active work. |
  | `jira_review_status` | string | no | `In Review` | Jira: workflow status for the review lifecycle event. |
  | `jira_done_status` | string | no | `Done` | Jira: workflow status for the merge lifecycle event. |
  | `default_list` | string | no | `In Progress` | Trello: list where new cards are created. |
  | `epic_list` | string | no | `Epic` | Trello: list where epic-type cards are placed. |
  | `review_list` | string | no | `Review` | Trello: list for the review lifecycle event. |
  | `done_list` | string | no | `Done` | Trello: list for the merge lifecycle event. |
  | `published_list` | string | no | — | Trello: optional list meaning released. |
  | `gate_mode` | string | no | `warn` | Deprecated: consulted only when `ledger_mode` is unset. |
  | `ledger_mode` | string | no | `ask` | Canonical tracker mode, `always|ask|off|warn`. Checkpoints never block. |

- **`required_when`.** `board_id` is required when `provider = trello`, `team_key`
  when `provider = linear`, and `project_key` when `provider = jira`. The rule is
  enforced by `ai-specs sync` and by the merge-config check.
- **OpenProject OAuth (`provider = jinna`).** The folded `jinna` preset connects to
  `${OPENPROJECT_BASE_URL}/mcp` with `OPENPROJECT_BASE_URL`,
  `OPENPROJECT_OAUTH_CLIENT_ID` and, only when the OAuth app is confidential,
  `OPENPROJECT_OAUTH_CLIENT_SECRET` (scope `mcp`, redirect URI
  `http://localhost:8787/callback`). Every
  agent gets it: put the values in `ai-specs.env` or `ai-specs credentials`, then
  run `ai-specs mcp login jinna` once.
- **Board isolation** (Trello, declared in `recipe.toml`): `forbidden_tools` =
  `trelloReadWorkspace`, `trelloReadInbox`, `trelloWriteInbox`, `trelloReadPlanner`,
  `trelloWritePlanner`; `restricted_tools` = `trelloReadBoard`, `trelloSearch`,
  `trelloWriteBoard`, `trelloWriteCard` (action restrictions in `adapters/trello.md`);
  `card_validation_required` = `true` (cards must belong to the configured board's
  canonical ARI). See `adapters/trello.md`.
- **Reconcile.** Per-provider mappings ship under `[config.reconcile_providers.{trello,linear,jinna}]`.
- **Setup:** `ai-specs recipe add tracker-flow` then
  `ai-specs recipe init tracker-flow` (read-only brief), then set `provider` and its
  key, and run `ai-specs sync`.
- **Full README:** [`catalog/recipes/tracker-flow/README.md`](../catalog/recipes/tracker-flow/README.md)

```toml
[recipes.tracker-flow]
enabled = true
version = "2.0.0"

[recipes.tracker-flow.config]
provider = "linear"
team_key = "ROB"
```

A Trello project keeps its existing keys and sets `provider = "trello"`:

```toml
[recipes.tracker-flow.config]
provider = "trello"
board_id = "7WKHD7dO"
gate_mode = "warn"
```

## vault-canonical-store

**Concrete provider for the `canonical-store` capability.** Durable decisions
and handoffs in your Obsidian vault. Defines when to read/write canonical
context, plus decision- and handoff-note shapes. The rule: Vault holds the
deliberate, human-auditable record; operational memory holds searchable
continuity.

Agents use `ai-specs vault search|list|read|create`, which runs the official
[`obsidian` command](https://help.obsidian.md/cli) against the user's vault and
this project's folder. It needs the Obsidian desktop app, installed by the user,
with Settings → General → Command line interface turned on, and no environment
variables. `ai-specs vault status` tells apart a missing app, a version without the
CLI, the CLI turned off, the app closed and an unknown vault. The vault name is
stored per clone, outside git.

The `obsidian` command reaches the whole vault: staying in the project folder is a
rule in the `vault-context` skill, not a technical limit.

`mcp = true` also renders the `vault-canonical` filesystem MCP
(`@modelcontextprotocol/server-filesystem`, pinned `2025.7.1`, served by
`ai-specs mcp vault-fs`). It is the option for machines without a desktop app
(server, container, CI) and the only case that needs `npx` and an absolute
`CANONICAL_VAULT_PATH`, set in `ai-specs.env` or with `ai-specs credentials set
CANONICAL_VAULT_PATH`. A project that already used this MCP keeps it: the first
`sync` writes `mcp = true`.

- **Provides:** skill `vault-context`; the kepano Obsidian skills
  (`obsidian-markdown`, `obsidian-bases`, `json-canvas`, `obsidian-cli`,
  `defuddle`), pinned to one commit and downloaded once per machine; capability
  `canonical-store`; MCP preset `vault-canonical` when `mcp = true`.
- **Config:**

  | Key | Type | Default | Description |
  |-----|------|---------|-------------|
  | `vault_scope` | string | — | This project's folder, relative to the vault. |
  | `mcp` | bool | `false` | Also render the `vault-canonical` filesystem MCP. |
  | `decisions_folder` | string | `decisiones` | Folder for decisions and conventions. |
  | `sessions_folder` | string | `sessions` | Folder for session summaries and handoffs. |

- **Full README:** [`catalog/recipes/vault-canonical-store/README.md`](../catalog/recipes/vault-canonical-store/README.md)

```toml
[recipes.vault-canonical-store]
enabled = true

[recipes.vault-canonical-store.config]
vault_scope = "work/projects/my-app"
```

# Recipe catalog

The recipes `ai-specs` ships in its catalog, what each one is for, and the
config it expects in `ai-specs/ai-specs.toml`. Enable a recipe with
`[recipes.<id>] enabled = true`, set any config under
`[recipes.<id>.config]`, then run `ai-specs sync` to materialize its skills,
commands, templates, and docs. Catalog `version` in `recipe list` is
informational only — no per-recipe pin is required.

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
`init.md`, `trello-mcp-workflow` MCP/secrets/init guidance, and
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
| [`session-context`](#session-context) | Foundational | Session-start focus resolution + conflict policy | `session-bootstrap`, `conflict-policy` | — | — (consumes `memory`, `tracker`, `canonical-store`) |
| [`tdd-flow`](#tdd-flow) | Foundational | Red-green-refactor with a configurable test command | `test-runner` | — | `test_command` |
| [`playwright-ui-flow`](#playwright-ui-flow) | Specific | Playwright UI test/smoke discipline + CLI surface | `ui-browser-testing` | — | `ui_test_command`, `ui_smoke_command`, `playwright_config` |
| [`playwright-mcp`](#playwright-mcp) | Specific | Exploratory browser automation via `@playwright/mcp` (add-on) | — (augments base) | `playwright` | — (override via `[mcp.playwright]`) |
| [`mcp-gateway`](#mcp-gateway) | Specific | Opt-in MCP gateway entry for Executor or Composio (off by default) | — | `gateway` (computed from config) | `provider`, `url`, `auth_env`, `server_name` |
| [`jinna-mcp-recipe`](#jinna-mcp-recipe) | Specific | Install and configure the local OpenProject provider | — | `jinna` | OpenProject env references |
| [`plan-build-flow`](#plan-build-flow) | Foundational | Ambient skill-only plan/build workflow (no slash commands) | `plan-build-flow` | — | `artifact_store_default`, `mode` |
| [`worktree-flow`](#worktree-flow) | Foundational | Isolated `.worktrees/` + safe post-merge cleanup (standalone / monorepo-apps / monorepo-submodules) | `worktree-isolation`, `worktree-cleanup` | — | `worktrees_dir`, `integration_branch`, `auto_remove_merged`, `repo_topology` (deprecated alias of `[project].repo_topology`), `gate_mode`, `gate_scope`, `WORKTREE_GATE_PROTECTED` |
| [`git-pr-flow`](#git-pr-flow) | Specific | Branch → PR → approval-gated merge (GitHub) | `vcs-pr-flow` | — | `base_branch`, `expected_owner`, `auto_switch_account` |
| [`gitlab-mr-flow`](#gitlab-mr-flow) | Specific | Branch → MR → approval-gated merge (GitLab) | `vcs-pr-flow` | — | `base_branch`, `expected_owner` |
| [`bitbucket-pr-flow`](#bitbucket-pr-flow) | Specific | Branch → PR → approval-gated merge (Bitbucket) | `vcs-pr-flow` | — | `base_branch`, `expected_owner` |
| [`trello-mcp-workflow`](#trello-mcp-workflow) | Specific | Trello board integration (tracker) + card-per-change gate | `tracker` (+ 4 trello-* capabilities) | `trello` | **`board_id` (required)**, `default_list`, `epic_list`, `gate_mode` |
| [`vault-canonical-store`](#vault-canonical-store) | Specific | Durable decisions/handoffs in a vault MCP | `canonical-store` | `vault-canonical` | `vault_scope`, `decisions_folder`, `sessions_folder` |

---


## CLI prerequisites

Recipes that shell out to external CLIs declare them via `[[deps.cli]]` in
`recipe.toml`. `ai-specs doctor` emits WARN (required) / INFO (optional) when a
binary is missing; the config wizard shows the same guidance. Most dependencies
remain manual, while the provider recipe can offer its verified GitHub Release
installer on an interactive TTY.

| Recipe | Binary | Purpose | Required |
|--------|--------|---------|----------|
| `git-pr-flow` | `gh` | GitHub PR create/merge | yes |
| `gitlab-mr-flow` | `glab`, `jq` | GitLab MR flow + JSON parsing | yes |
| `bitbucket-pr-flow` | `bb` | Bitbucket PR create/merge | yes |
| `trello-mcp-workflow` | `npx` | Trello MCP server runtime | yes |
| `vault-canonical-store` | `npx` | Filesystem MCP server runtime | yes |
| `worktree-flow` | `git` | Worktree add/remove/cleanup | yes |
| `tdd-flow` | — | Test command is config-driven | — |
| `playwright-ui-flow` | `npx` | Playwright UI test/smoke commands | yes |
| `playwright-mcp` | `npx` | `@playwright/mcp` server runtime | yes |
| `jinna-mcp-recipe` | `jinna` | Local OpenProject provider MCP server; interactive GitHub Release installer | yes |


## session-context

**Tool-agnostic session-start discipline.** Resolves the active focus from the
`memory` capability first, then the runtime brief (`AGENTS.md`), and
cross-checks the `tracker` on every session bootstrap. Bundles the
canonical conflict-resolution policy used when context sources disagree. Catches
referential ambiguity ("siguiente card", "continuar", "apply" without a named
change) and asks one concrete question instead of guessing.

- **Provides:** skills `session-bootstrap`, `context-precedence`; capabilities
  `session-bootstrap`, `conflict-policy`.
- **Consumes (by convention):** `memory`, `tracker`, `canonical-store` — bind
  concrete providers in the manifest.
- **Config:** none.
- **Full README:** [`catalog/recipes/session-context/README.md`](../catalog/recipes/session-context/README.md)

```toml
[recipes.session-context]
enabled = true
version = "2.0.0"
```

## tdd-flow

**Red-green-refactor discipline for any project.** Write a failing test (RED),
make it pass minimally (GREEN), refactor — and record RED/GREEN evidence before
merge. The test command is *configuration*: the recipe never hardcodes how your
project runs tests. If `test_command` is unset, the skill asks rather than
guessing.

- **Provides:** skill `tdd-flow`, command `/tdd`; capability `test-runner`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `test_command` | string | no | _(none)_ | Exact command run for every RED/GREEN step. Project-specific — no default. |

- **Full README:** [`catalog/recipes/tdd-flow/README.md`](../catalog/recipes/tdd-flow/README.md)

```toml
[recipes.tdd-flow]
enabled = true
version = "1.0.0"

[recipes.tdd-flow.config]
test_command = "./tests/run.sh"
```

## playwright-ui-flow

**Playwright UI test/smoke discipline + CLI surface.** Canonical
`ui-browser-testing` capability: when to run suites/smokes, CLI-first
precedence, and evidence before merge. Complements `tdd-flow` (does not
replace it). Installs no MCP server — add [`playwright-mcp`](#playwright-mcp)
for exploratory automation.

- **Provides:** skills `ui-browser-testing`, `playwright-cli`, command
  `/ui-smoke`; capability `ui-browser-testing`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `ui_test_command` | string | no | _(unset)_ | Full UI suite command (e.g. `npx playwright test`). |
  | `ui_smoke_command` | string | no | _(unset)_ | Fast smoke subset (e.g. `npx playwright test --grep @smoke`). |
  | `playwright_config` | string | no | _(unset)_ | Path to `playwright.config.*` when non-standard. |

- **Full README:** [`catalog/recipes/playwright-ui-flow/README.md`](../catalog/recipes/playwright-ui-flow/README.md)

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
ui_test_command = "npx playwright test"
ui_smoke_command = "npx playwright test --grep @smoke"
```

## playwright-mcp

**Exploratory browser automation via `@playwright/mcp`.** Add-on to
[`playwright-ui-flow`](#playwright-ui-flow): hybrid = enable both. Declares no
capability of its own (avoids binding ambiguity). Ships MCP preset `playwright`.

- **Provides:** skill `playwright-mcp`, MCP preset `playwright`.
- **Config:** none in v1 — tune browser/headless via `[mcp.playwright]` in the
  project manifest.
- **Full README:** [`catalog/recipes/playwright-mcp/README.md`](../catalog/recipes/playwright-mcp/README.md)

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-mcp]
enabled = true
```

## mcp-gateway

**Opt-in MCP gateway entry for Executor or Composio.** Materializes exactly one
standard `[mcp.<server_name>]` http entry, computed by the CLI from the recipe
config and rendered by the normal per-agent MCP renderer. **Nothing is enabled by
default**: a project that does not enable `[recipes.mcp-gateway]` gets unchanged
generated files.

- **Provides:** skill `mcp-gateway`; the MCP entry is computed, not a preset.
- **Config:**

| Key | Required | Default | Meaning |
|-----|----------|---------|---------|
| `mode` | no | `endpoint` | `endpoint`, or `managed` to register the project's MCPs in a MetaMCP gateway |
| `runtime` | no | `container` | Managed only: `local` (gateway on this host), `container` (CLI-managed dockerized MetaMCP) or `remote` (gateway elsewhere); absent means `container` |
| `image` | no | pinned `ghcr.io/parada1104/metamcp:ai-dev-5520bd3` | Managed only: optional docker image override for the CLI-managed container; empty/absent uses the pinned fork image (currently `linux/arm64`, includes system-browser OAuth UI support) |
| `provider` | yes | `executor` | `executor`, `executor-cloud`, `composio`, `metamcp` (managed only) or `custom` |
| `url` | no | per provider | MCP endpoint (in managed mode, the MetaMCP base URL); mandatory for `custom` |
| `auth_env` | no | — | **Name** of the env variable holding the credential (value in `ai-specs.env`, never in the manifest) |
| `server_name` | no | `gateway` | Name of the generated `[mcp.<server_name>]` entry |
| `admin_email_env` | no | `METAMCP_ADMIN_EMAIL` | Managed mode: name of the variable holding the MetaMCP administrator email (the value lives in the global `ai-specs credentials` store) |
| `admin_password_env` | no | `METAMCP_ADMIN_PASSWORD` | Managed mode: name of the variable holding the MetaMCP administrator password (the value lives in the global `ai-specs credentials` store) |

- **Providers:**

| Provider | Default URL | Header |
|----------|-------------|--------|
| `executor` (local) | `http://127.0.0.1:4312/mcp` | `Authorization: Bearer ${<auth_env>}` (optional) |
| `executor-cloud` | `https://mcp.executor.sh/mcp` | `Authorization: Bearer ${<auth_env>}` (required) |
| `composio` | `https://connect.composio.dev/mcp` | `x-consumer-api-key: ${<auth_env>}` (required) |
| `metamcp` | `http://127.0.0.1:12010` (managed only) | `x-api-key: ${<auth_env>}` (required) |
| `custom` | none (set `url`) | `Authorization: Bearer ${<auth_env>}` (optional) |

- **Credentials (by name only):** Executor — personal access token (Cloud or
  self-host) or the Local server key; self-host endpoint is `<host>/mcp` (use
  `custom`). Composio — consumer key `ck_...` from Dashboard → For You → AI
  Clients (browser OAuth is also possible).
- **Behavior:** a hand-written `[mcp.<server_name>]` in the manifest wins and the
  skip is reported; disabling the recipe removes only the entry sync manages;
  `ai-specs doctor` warns when `auth_env` is missing or empty in `ai-specs.env`.
- **Manual equivalent (no recipe):**

```toml
[mcp.gateway]
type = "http"
url = "https://connect.composio.dev/mcp"
headers = { "x-consumer-api-key" = "${COMPOSIO_CONSUMER_KEY}" }
```

### Managed mode (MetaMCP)

With `mode = "managed"` (and `provider = "metamcp"`) the sync registers the
project's MCP servers in a MetaMCP gateway and leaves the agents with a single
connection:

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
  from the namespace and **deletes** the server, so no orphans accumulate;
- servers the operator registered by hand (globals) are untouched: add them to
  the project namespace once in the gateway UI and every later sync keeps them,
  because reconciliation only owns `<project>-*` servers and always carries
  foreign members back.
- `image` optionally overrides the docker image for the CLI-managed container
  (empty means the pinned `ghcr.io/parada1104/metamcp:ai-dev-5520bd3`,
  currently published as `linux/arm64`). The pinned fork image already includes
  system-browser OAuth UI authorization support, so most users do not need to
  set `image`. To run a custom or locally built MetaMCP (for example on another
  architecture), run
  `docker build -t metamcp:ai-dev-$(git rev-parse --short HEAD) .` (builds for
  the host arch, matching the compose `platform: linux/<arch>`), set
  `[recipes.mcp-gateway.config] image = "metamcp:ai-dev-<sha>"`, then (gateway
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
key authenticates MCP endpoints, not the management API. The endpoint API key is
created in the MetaMCP UI and its value goes into the variable named by
`auth_env`.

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

There is **no reverse import**: a change made in the gateway UI does not flow back
into `ai-specs.toml`; the manifest stays the only source of truth for this
project's servers.

- **Full README:** [`catalog/recipes/mcp-gateway/README.md`](../catalog/recipes/mcp-gateway/README.md)

```toml
[recipes.mcp-gateway]
enabled = true

[recipes.mcp-gateway.config]
provider = "composio"
auth_env = "COMPOSIO_CONSUMER_KEY"
```

## jinna-mcp-recipe

**Install and configure the local OpenProject provider.** Detects the provider
binary `jinna`, offers an explicit verified GitHub Release installation when it
is absent, and materializes the local `jinna mcp` server.

- **Provides:** skill `jinna-mcp-recipe`, local MCP preset `jinna`.
- **Dependency:** provider binary `jinna` from
  [`parada1104/jinna-provider`](https://github.com/parada1104/jinna-provider/releases).
  Existing compatible PATH installations are reused; the interactive dependency
  flow can install the matching release archive and verify `SHA256SUMS`. The
  provider declaration uses the constrained `installer = "github-release"` kind.
- **Configuration:** `mode` (`"local"` default, `"remote"` for the official
  OpenProject `/mcp` HTTP endpoint as `jinna-remote`, or `"both"` for both
  transports explicitly under distinct names); `OPENPROJECT_BASE_URL`,
  `OPENPROJECT_API_TOKEN`, and optional `OPENPROJECT_AUTH` are environment
  references only.
- **Safety:** `doctor`, `recipe init`, and non-interactive sync never install. The
  official OpenProject remote `/mcp` endpoint remains a separate operator choice;
  this recipe never proxies or replays writes between transports.
- **Full README:** [`catalog/recipes/jinna-mcp-recipe/README.md`](../catalog/recipes/jinna-mcp-recipe/README.md)

```toml
[recipes.jinna-mcp-recipe]
enabled = true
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
content. The bundled `harness-migrate` skill drives it with the user. Canonical specs move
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
ones, and never touches the main worktree.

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
  `dirty`, `localMerged`, `prMergeCommit`, `mergeCommitInBase`) returning `detached`
  / `dirty` / `merged` / `unmerged` in safety order. It reuses no Tracker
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
  | `auto_remove_merged` | boolean | `true` | Whether merged worktrees are eligible for cleanup. |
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

## git-pr-flow

**GitHub branch → PR → merge flow.** Pushes the branch, opens a PR against the
configured base, and merges *only* after explicit user approval. Uses the `gh` CLI.
Sibling recipes cover GitLab and Bitbucket; select the host through `[[bindings]]`.
Long-lived heads (`main` / `development` / `staging` / configured base) are not
deleted after merge; prefer `release/vX.Y.Z` into `main`. The skill warns when
repo-wide `delete_branch_on_merge` is enabled.

- **Provides:** skill `git-merge-workflow`, command `/pr-create`; capability
  `vcs-pr-flow`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `base_branch` | string | no | `main` | Base branch the PR targets. |
  | `expected_owner` | string | no | `""` | Account username this repo expects; activates auth preflight when set. |
  | `auto_switch_account` | boolean | no | `false` | gh only: auto-switch CLI account on mismatch (requires gh ≥ 2.50.0). |

- **Full README:** [`catalog/recipes/git-pr-flow/README.md`](../catalog/recipes/git-pr-flow/README.md)

```toml
[recipes.git-pr-flow]
enabled = true
version = "1.3.0"

[recipes.git-pr-flow.config]
base_branch = "development"
expected_owner = ""
auto_switch_account = false

[[bindings]]
capability = "vcs-pr-flow"
recipe = "git-pr-flow"
```

## gitlab-mr-flow

**GitLab branch → MR → merge flow.** Uses the `glab` CLI. Sibling of
[`git-pr-flow`](#git-pr-flow) and [`bitbucket-pr-flow`](#bitbucket-pr-flow).
Installs no MCP server.

- **Provides:** skill `gitlab-merge-workflow`, command `/mr-create`; capability
  `vcs-pr-flow`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `base_branch` | string | no | `development` | Base branch the MR targets. |
  | `expected_owner` | string | no | `""` | Account username this repo expects; activates auth preflight when set. |
  | `auto_switch_account` | boolean | no | `false` | Reserved for API parity; glab has no auth switch — mismatch blocks with guidance. |

- **Full README:** [`catalog/recipes/gitlab-mr-flow/README.md`](../catalog/recipes/gitlab-mr-flow/README.md)

```toml
[recipes.gitlab-mr-flow]
enabled = true
version = "1.2.0"

[recipes.gitlab-mr-flow.config]
base_branch = "development"
expected_owner = ""
auto_switch_account = false

[[bindings]]
capability = "vcs-pr-flow"
recipe = "gitlab-mr-flow"
```

## bitbucket-pr-flow

**Bitbucket branch → PR → merge flow.** Uses PHP [`bb-cli`](https://bb-cli.github.io)
(Homebrew formula `bb-cli`, binary `bb`). Sibling of
[`git-pr-flow`](#git-pr-flow) and [`gitlab-mr-flow`](#gitlab-mr-flow).
Installs no MCP server. On a TTY, missing `bb` may offer `brew install bb-cli`
on macOS (and Linux with Homebrew); apt-only Linux falls back to the install URL.
Never install Homebrew formula or cask `bb` (getbb.app).

- **Provides:** skill `bitbucket-merge-workflow`, command `/bb-pr-create`; capability
  `vcs-pr-flow`.
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `base_branch` | string | no | `development` | Base branch the PR targets. |
  | `expected_owner` | string | no | `""` | Account username this repo expects; activates auth preflight when set. |
  | `auto_switch_account` | boolean | no | `false` | Reserved for API parity; PHP bb-cli has no auth switch — mismatch blocks with `bb auth save` guidance. |

- **Host CLI:** PHP `bb-cli` `1.4.1+` (`version_check = "bb --version"`,
  `min_version = "1.4.1"`). Recipe `version = "1.3.0"` is the catalog recipe
  version, not the host floor.
- **Identity guard:** `command -v bb` is not enough. Preflight runs
  `bb --version` and confirms PHP `bb-cli` (plus the PHP `Username:` /
  redacted `bb auth show` shape). A TypeScript Bitbucket CLI is not PHP
  `bb-cli` and is blocked with `brew install bb-cli` /
  https://bb-cli.github.io guidance.
- **Auth note:** PHP `bb-cli` uses a redacted `bb auth show` capture to
  inspect credentials (emit only `Username`; never print `AppPassword`;
  reject missing, empty, or multiple Username lines) and `bb auth save` to
  remediate (not `bb auth status`, and not a login subcommand).
- **Post-merge cleanup:** delete the feature remote branch
  (`git push $REMOTE --delete`). Never remotely delete protected heads
  (`main`, `master`, `development`, `staging`, configured base/integration).

- **Full README:** [`catalog/recipes/bitbucket-pr-flow/README.md`](../catalog/recipes/bitbucket-pr-flow/README.md)

```toml
[recipes.bitbucket-pr-flow]
enabled = true
version = "1.3.0"

[recipes.bitbucket-pr-flow.config]
base_branch = "development"
expected_owner = ""
auto_switch_account = false

[[bindings]]
capability = "vcs-pr-flow"
recipe = "bitbucket-pr-flow"
```

## trello-mcp-workflow

**Concrete Trello provider for the `tracker` capability.** Board-scoped
integration: card linking, state sync, and progress comments, plus card
templates (feature, bug, spike, epic, handoff, decision). Enforces board
isolation — forbids cross-board tools and requires card validation against the
configured board. Ships an MCP preset for `@delorenj/mcp-server-trello` (needs
`TRELLO_API_KEY` / `TRELLO_TOKEN` in the environment), a read-only
`ai-specs recipe init` brief to confirm setup before sync, and a phased
`tracker-card-gate` (`ledger_mode` = `always|ask|off`, default `ask`; the legacy
`gate_mode` is deprecated) that reports a missing recorded card link before
production/PR work: the link is the ledger row `ai-specs changes tracker --link`
records, never a markdown section.

- **Provides:** skill `trello-mcp-workflow`, command `/trello-workflow`, 6 card
  templates, an MCP preset, dual runtime hooks (`tracker-card-gate` +
  `tracker-card-gate-shell`, both served by `ai-specs tracker-card-gate`); capability `tracker` (+ `trello-session-bootstrap`,
  `trello-card-linking`, `trello-state-sync`, `trello-progress-comment`).
- **Config:**

  | Key | Type | Required | Default | Description |
  |-----|------|----------|---------|-------------|
  | `board_id` | string | **yes** | — | Trello board ID. Validated against `^[0-9a-fA-F]{24}$`. |
  | `default_list` | string | no | `In Progress` | List where new cards are created. |
  | `epic_list` | string | no | `Epic` | List where epic-type cards are placed. |
  | `gate_mode` | string | no | `warn` | Tracker card gate: `off` / `warn` / `always`. |

- **Board isolation** (declared in `recipe.toml`, not overridden per project):
  `forbidden_tools` = `trello_get_my_cards`, `trello_list_boards`;
  `restricted_tools` = `trello_set_active_board`;
  `card_validation_required` = `true` (cards must belong to the configured
  `board_id`).

- **Setup:** `ai-specs recipe add trello-mcp-workflow` then
  `ai-specs recipe init trello-mcp-workflow` (read-only brief), then set
  `board_id` and run `ai-specs sync`.
- **Full README:** [`catalog/recipes/trello-mcp-workflow/README.md`](../catalog/recipes/trello-mcp-workflow/README.md)

```toml
[recipes.trello-mcp-workflow]
enabled = true
version = "1.4.0"

[recipes.trello-mcp-workflow.config]
board_id = "69ec097f13e2d38ecd89a557"
gate_mode = "warn"
```

## vault-canonical-store

**Concrete provider for the `canonical-store` capability.** Durable decisions
and handoffs in a configured vault MCP (e.g. Obsidian over a filesystem MCP
server). Defines when to read/write canonical context, plus decision- and
handoff-note shapes. The rule: Vault holds the deliberate, human-auditable
record; operational memory holds searchable continuity. Ships an MCP preset for
`@modelcontextprotocol/server-filesystem` (pinned `2025.7.1`) served by
`ai-specs mcp vault-fs`, which reads absolute `CANONICAL_VAULT_PATH` from the
environment at run time (not a bare `${VAR}` MCP arg). The generated entry is
`command: ai-specs` with `args: [mcp, vault-fs]`, so no script is materialized
into the project. Also vendors the
kepano Obsidian skills (`obsidian-markdown`, `obsidian-bases`, `json-canvas`,
`obsidian-cli`, `defuddle`) for LLM wiki / second-brain note formats. Set the
path in `.envrc` (shell expansion); quote when the Obsidian path contains
spaces (e.g. iCloud `Mobile Documents/`).

- **Provides:** skill `vault-context`; kepano dep skills above; capability
  `canonical-store`; MCP preset `vault-canonical`.
- **Config:**

  | Key | Type | Default | Description |
  |-----|------|---------|-------------|
  | `vault_scope` | string | — | Optional hint for the vault scope/path to stay within. |
  | `decisions_folder` | string | `decisiones` | Folder for decisions and conventions. |
  | `sessions_folder` | string | `sessions` | Folder for session summaries and handoffs. |

- **Full README:** [`catalog/recipes/vault-canonical-store/README.md`](../catalog/recipes/vault-canonical-store/README.md)

```toml
[recipes.vault-canonical-store]
enabled = true
version = "1.2.0"

[recipes.vault-canonical-store.config]
decisions_folder = "decisiones"
sessions_folder = "sessions"
```

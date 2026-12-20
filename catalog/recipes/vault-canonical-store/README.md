# Vault Canonical Store recipe

Provides the **`canonical-store`** capability: durable decisions and handoffs in
a configured vault MCP (e.g. Obsidian over a filesystem MCP server). This is the
concrete (tier-2) provider that foundational recipes consume when they need a
canonical store.

## What it provides

- **Skill `vault-context`** — when and how to read/write canonical decisions and
  handoffs, note shapes, and the rule of "Vault for durable record, operational
  memory for searchable continuity".
- **Obsidian skills (kepano)** — vendored on enable/sync from
  [`kepano/obsidian-skills`](https://github.com/kepano/obsidian-skills):
  `obsidian-markdown`, `obsidian-bases`, `json-canvas`, `obsidian-cli`, `defuddle`.
- **Capability `canonical-store`** — so a project can bind it wherever a
  canonical store is needed.
- **MCP preset `vault-canonical`** — invokes the built-in CLI server
  `ai-specs mcp vault-fs`, which reads **`CANONICAL_VAULT_PATH` from the
  environment** (not from a `${VAR}` argv) and launches
  `@modelcontextprotocol/server-filesystem@2025.7.1` (with `zod@3`, see below).

## Why `ai-specs mcp vault-fs` (not `${CANONICAL_VAULT_PATH}` in args)

Several agent hosts expand `${VAR}` in `.mcp.json` **only if the variable is
already in the host process environment** when the config is parsed. A bare
argv of `"${CANONICAL_VAULT_PATH}"` then reaches the filesystem server as a
literal string (or empty). Workarounds like `"~/${path}"` can appear to work
for home-relative values, but the durable model is:

1. Set `CANONICAL_VAULT_PATH` to an **absolute** scoped vault directory.
2. Pass that var through MCP `env`.
3. Let `ai-specs mcp vault-fs` resolve it at exec time and pass one argv to the server (no script is materialized into the project).

## Why `zod@3` is pinned, and why not to bump the package

`ai-specs mcp vault-fs` launches two packages, not one:

```bash
npx -y -p "@modelcontextprotocol/server-filesystem@2025.7.1" -p "zod@3" \
  mcp-server-filesystem "$ROOT"
```

`2025.7.1` does not depend on `zod` directly — it inherits it from
`@modelcontextprotocol/sdk`, which now resolves to **zod 4.x**. Its own
`zod-to-json-schema@^3` only understands zod 3 internals, so against zod 4 it emits an
empty `{"$schema": ...}` for every tool: no `type`, no `properties`. Hosts that
validate tool schemas reject the entire `tools/list`:

```text
tools[0].inputSchema.type: Invalid input: expected "object"
```

Only `list_allowed_directories` survives, because its schema is a hand-written object
literal rather than a zod conversion — a useful tell when diagnosing this. Naming
`zod@3` as a second `-p` package hoists it above the SDK copy, so the server converts
its schemas with the zod its converter expects.

Note that nothing here changed to cause the break: `npx -y` re-resolves transitive
dependencies on every launch, so zod 4's release broke a working pin retroactively.
Pinning zod makes the launch reproducible instead of leaving a transitive floating.

**Do not "fix" this by bumping the package.** `2025.7.29+` replaces argv directories
with MCP client **roots** whenever the client advertises that capability, with no
opt-out. A host always advertises its cwd as a root, so bumping gives you one of two
broken outcomes:

| Host roots | Resulting scope |
|---|---|
| workspace only | vault denied — `path outside allowed directories` |
| workspace + vault | **both** — the store is no longer confined to the vault |

Neither expresses this recipe's contract, which is that `CANONICAL_VAULT_PATH` alone
decides the scope. Keeping the pin keeps that guarantee.

## Under the managed gateway (`runtime = "container"`)

When the project registers its servers in the CLI-managed dockerized MetaMCP
(`mcp-gateway` recipe, managed mode, container runtime), this server's
`command = "ai-specs"` entry runs **inside** the gateway container:
`ai-specs gateway up` mounts the verified linux build of the running CLI
read-only at `/usr/local/bin/ai-specs` and mounts this vault directory
read-write at the same absolute path, so the registered
`CANONICAL_VAULT_PATH` env stays valid and the filesystem server can write
notes. If the artifact cannot be installed/verified or the vault directory
does not exist, `gateway up` refuses without rewriting the compose, and sync
holds the server (keeping any existing registration) until both mounts are
present. Under `local`/`remote` runtimes nothing changes.

## Enable

```toml
[recipes.vault-canonical-store]
enabled = true
version = "1.2.0"

[recipes.vault-canonical-store.config]
decisions_folder = "decisiones"
sessions_folder = "sessions"
vault_scope = "nnodes/proyectos/my-project"
```

Prefer **direnv** with harness values in project-root `ai-specs.env` (and
optional app `.env` at the repo root). `ai-specs configure-recipes` writes a
managed block in project-root `.envrc` that loads both via `dotenv_if_exists`.
Quote values that contain spaces (Obsidian iCloud paths under
`Mobile Documents/`):

```bash
# ai-specs.env — good (fully resolved absolute path)
CANONICAL_VAULT_PATH="/Users/you/Library/Mobile Documents/iCloud~md~obsidian/Documents/my-vault/nnodes/proyectos/my-project"
```

Avoid leaving nested `$OBSIDIAN_VAULT_PATH/...` **unexpanded** if the agent is
launched without direnv (IDE / Dock) — `ai-specs mcp vault-fs` rejects paths that still
contain `$`.

Then run `ai-specs sync` and **restart the agent** so it picks up env + MCP.
Sync points every enabled harness at the built-in CLI server (no wrapper script
is materialized into the project; legacy lock-recorded
`ai-specs/recipes/vault-canonical-store/bin/vault-fs-mcp.sh` copies are retired
automatically on sync):

```text
command: ai-specs
args:    ["mcp", "vault-fs"]
env:     CANONICAL_VAULT_PATH=${CANONICAL_VAULT_PATH}
```

### Prove the MCP path without a release / without sync

`ai-specs mcp vault-fs` can be smoke-tested against the real filesystem MCP (no LLM, no
published CLI). From a checkout that contains this recipe (e.g. the feature
worktree):

```bash
# temp scope with spaces in the path
python3 tests/smoke_vault_mcp_fs.py

# or your absolute project scope
python3 tests/smoke_vault_mcp_fs.py --path "$CANONICAL_VAULT_PATH"
```

Success prints `SMOKE_OK` and shows `Allowed directories: [<your path>]`.

Live host connect (Claude Code / Cursor Agent) is opt-in via
`EVALS_SCENARIOS=ac_mcp_live_scope ./tests/evals/run-live-vault.sh`. Obsidian CLI is
**not** a subdirectory sandbox — it can operate on the whole vault.

To sync a consumer project with the **unreleased** recipe, point the CLI home
at the checkout (no GitHub release required):

```bash
AI_SPECS_HOME=/path/to/ai-specs-cli/.worktrees/vault-canonical-reinforce \
  /path/to/ai-specs-cli/.worktrees/vault-canonical-reinforce/bin/ai-specs sync
```

## Config

| Key | Default | Meaning |
|---|---|---|
| `vault_scope` | — | Optional hint for the vault scope/path the agent should stay within. |
| `decisions_folder` | `decisiones` | Folder for decisions and conventions. |
| `sessions_folder` | `sessions` | Folder for session summaries and handoffs. |

## Capability

| Capability | Meaning |
|---|---|
| `canonical-store` | Durable decisions/handoffs store. |

Other providers (Notion, a git-tracked docs folder, etc.) can be future sibling
recipes that also provide `canonical-store`; a project picks one via
`[[bindings]]`.

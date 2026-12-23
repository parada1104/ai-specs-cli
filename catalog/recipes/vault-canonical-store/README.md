# Vault Canonical Store recipe

Keeps a project's durable decisions and handoffs in your Obsidian vault. Provides
the **`canonical-store`** capability.

Agents reach the vault with the official
[`obsidian` command](https://help.obsidian.md/cli), through `ai-specs vault`. No
environment variables and no server. A filesystem MCP is available as an
[option](#optional-the-filesystem-mcp), off by default.

## Set up

1. **Install Obsidian** 1.12.7 or later from <https://obsidian.md/download>. If you
   already have it, run the installer again: updating inside the app does not
   replace the part that carries the command.
2. **Turn the command on**: Settings → General → Command line interface. Accept the
   registration, then open a new terminal.
3. **Enable the recipe**:

   ```bash
   ai-specs recipe add vault-canonical-store
   ```

   It asks for two things: this project's **folder** in the vault, and the **vault**.
4. Run `ai-specs sync`, and check it with `ai-specs vault status`.

By hand, the same two values are:

```toml
# ai-specs/ai-specs.toml
[recipes.vault-canonical-store]
enabled = true

[recipes.vault-canonical-store.config]
vault_scope = "work/projects/my-app"   # relative to the vault; created on first use
```

```bash
ai-specs vault use "My Vault"
```

The folder is the same for the whole team, so it lives in `ai-specs.toml`. The vault
name can differ per person, so it stays on your machine, in the repository's git
directory: every worktree sees it and it is never committed. If Obsidian knows only
one vault, that one is used and there is nothing to choose.

## Use

```bash
ai-specs vault search "rate limit"
ai-specs vault list sessions
ai-specs vault read decisiones/2026-01-31-rate-limit.md
ai-specs vault create decisiones/2026-01-31-rate-limit.md < note.md
```

Paths are relative to the project folder. Agents get the same commands from the
`vault-context` skill, with the shape of decision and handoff notes.

`ai-specs vault` exists because the `obsidian` command leaves four things to the
caller: it exits 0 when it fails, it rewrites `\n` and `\t` inside a note's text, it
stores a second copy (`note 1.md`) when the note exists, and it uses whichever vault
is active unless `vault=` comes first. For everything else, such as editing,
properties or links, use `obsidian` directly.

## If something is missing

`ai-specs vault status` names one cause at a time:

| State | Meaning | What to do |
|---|---|---|
| `app-missing` | Obsidian is not installed | Install it; ai-specs never does |
| `app-without-cli` | The installed version has no command | Run the current installer |
| `cli-off` | The command is not turned on | Settings → General → Command line interface |
| `app-not-running` | Obsidian is closed, or a sandbox blocks its socket | Open Obsidian; run outside the sandbox |
| `not-responding` | Obsidian did not answer in time | Look for a dialog waiting for you |
| `vault-unset` | Obsidian knows several vaults | `ai-specs vault use "<vault name>"` |
| `vault-not-found` | That vault does not exist, or its folder moved | Open it in Obsidian, or choose another |
| `folder-unset` | `vault_scope` is missing or not a relative path | Set it in `ai-specs.toml` |

`ai-specs doctor` reports the ones it can see without starting Obsidian.

The npm package `obsidian-cli` is a different product. Do not install it for this.

## The project folder is a rule, not a lock

The `obsidian` command reaches **your whole vault**. `ai-specs vault` only accepts paths
inside the project folder, but an agent that can run shell commands can also run
`obsidian`, and nothing technical stops it there. What keeps agents in the folder is
an instruction in the `vault-context` skill.

If personal notes in the same vault are a concern, use a separate vault for projects,
restrict `obsidian` in your agent's permission settings, or use the MCP: its tools are
confined to one directory.

## Without a desktop app (server, container, CI)

The command talks to a running Obsidian window, so `ai-specs vault` cannot work there.
`sync` still succeeds and never contacts Obsidian; `doctor` warns without failing. If
agents need the notes on such a machine, copy or mount the vault folder and turn on
the MCP, which needs only Node.js. Otherwise nothing is required.

## Optional: the filesystem MCP

```toml
[recipes.vault-canonical-store.config]
mcp = true
```

This renders the `vault-canonical` server for every enabled agent. Only then are `npx`
and `CANONICAL_VAULT_PATH` required. Set the variable to the **absolute path of the
project folder**, in project-root `ai-specs.env` or with
`ai-specs credentials set CANONICAL_VAULT_PATH`. In `ai-specs.env`, quote values that
contain spaces (Obsidian iCloud paths under `Mobile Documents/`):

```bash
# ai-specs.env (gitignored)
CANONICAL_VAULT_PATH="/Users/you/Library/Mobile Documents/iCloud~md~obsidian/Documents/my-vault/work/projects/my-app"
```

Then run `ai-specs sync` and restart the agent. Do not leave a nested `$OTHER_VAR` in
the value: the server rejects paths that still contain `$`.

**Upgrading a project that already uses this MCP:** `ai-specs sync` writes
`mcp = true` for you and nothing changes. To move to the CLI, set `mcp = false`, set
`vault_scope`, and sync again.

Each agent's config starts the server through ai-specs and never holds the path:

```text
<ai-specs> mcp run vault-canonical --root <project>
```

That command looks the variable up when the agent starts it (process environment, then
`ai-specs.env`, then `ai-specs credentials`) and runs `ai-specs mcp vault-fs` with it, so
it also works in agents opened from the Dock or an IDE.

To test the server without an agent:

```bash
python3 tests/smoke_vault_mcp_fs.py                               # temporary folder
python3 tests/smoke_vault_mcp_fs.py --path "$CANONICAL_VAULT_PATH"
```

### Why `zod@3` is pinned, and why not to bump the package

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

### Under the managed gateway (`runtime = "container"`)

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

## Skills

- `vault-context`: when and how to read and write decisions and handoffs.
- From [`kepano/obsidian-skills`](https://github.com/kepano/obsidian-skills):
  `obsidian-markdown`, `obsidian-bases`, `json-canvas`, `obsidian-cli`, `defuddle`. They
  are pinned to one commit and downloaded once per machine; later syncs, in any
  project, work offline. `defuddle` needs its own command only if you use that skill.

## Config

| Key | Default | Meaning |
|---|---|---|
| `vault_scope` | — | This project's folder, relative to the vault. Needed by `ai-specs vault`. |
| `mcp` | `false` | Also render the `vault-canonical` filesystem MCP. |
| `decisions_folder` | `decisiones` | Folder for decisions and conventions. |
| `sessions_folder` | `sessions` | Folder for session summaries and handoffs. |

## Capability

| Capability | Meaning |
|---|---|
| `canonical-store` | Durable decisions/handoffs store. |

Other providers (Notion, a git-tracked docs folder, etc.) can be future sibling
recipes that also provide `canonical-store`; a project picks one via
`[[bindings]]`.

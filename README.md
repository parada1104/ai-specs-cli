# ai-specs

Per-project harness engineering for existing coding-agent tools.

`ai-specs` manages coding-agent configuration — skills, MCP servers, derived
instructions, recipes, and workflow artifacts — for Claude, Cursor, OpenCode,
Codex, Copilot, Gemini, Pi, Oh My Pi, and Antigravity. Each project owns a manifest at
`ai-specs/ai-specs.toml`; the `ai-specs` CLI distributes it into every enabled
tool's native format.

**Agent orchestration** (multi-phase planning, multi-model sub-agents, profiles) is handled
by [gentle-ai](https://github.com/Gentleman-Programming/gentle-ai). `ai-specs` focuses
on the **spec layer** and **tool integrations** (recipes) — the fan-out across repos and
harnesses.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/parada1104/ai-specs-cli/main/install.sh | bash
```

Requires: `bash`, `git`.

In a terminal the installer then asks which coding agents get the global `ai-specs`
skill. Change that any time with `ai-specs setup`; see
[`docs/machine-setup.md`](docs/machine-setup.md).

## Quick start

```bash
cd my-project
ai-specs init                        # scaffold ai-specs/ + AGENTS.md + .gitignore (asks name and agents)
# or, without a terminal:  ai-specs init --agents claude,codex
# then tell your agent: run `ai-specs guide init` and follow it
ai-specs sync                        # vendor deps + regen AGENTS.md + fan out per agent
ai-specs brief check                  # what only a hand-written AGENTS.md says
ai-specs sync --adopt-brief           # hand that AGENTS.md to ai-specs, once nothing would be lost
```

Your agent configs are now generated from the manifest. Re-run `ai-specs sync`
whenever the manifest changes.

See [`docs/README.md`](docs/README.md) for the complete documentation index, and
[`docs/migration-0x-to-1.0.md`](docs/migration-0x-to-1.0.md) if upgrading from `0.x` to `1.0.0`.


## Interactive hub (`ai-specs` with no subcommand)

Running bare `ai-specs` (or `ai-specs hub [path]`) opens the project hub instead of printing help.
`ai-specs help` remains available and unchanged.

Behavior is a 4-state matrix of **initialized × TTY**:

| State | Condition | Behavior | Exit |
|-------|-----------|----------|------|
| Interactive hub | manifest present + TTY | Status panel + command menu | 0 on Quit |
| Non-interactive status | manifest present + no TTY | Plain-text status + command list (no deps) | 0 |
| Offer init | no manifest + TTY | Confirm → run `ai-specs init` → hub | 0 if declined |
| Uninitialized error | no manifest + no TTY | Stderr guidance to run init | 2 |

Menu actions: Sync, Doctor, Agents, Skills, Recipes, Rules audit, Upgrade, Version, Help, Init wizard, Quit.

Hub UX notes:
- **Status** (interactive panel + non-interactive text) includes a `version` row from the CLI `VERSION` file (`unknown` when missing).
- **Recipes** Add/Remove use pickers over catalog/manifest recipes (no free-text id prompts). Configure stays nested under Recipes.
- **Skills** opens an interactive categorized submenu (Bundled / Local·vendored / Recipes·catalog / Registered deps) with list + inspect.
- **`ai-specs skills list`** labels CLI-shipped skills under **Bundled skills**, not Local.

Missing interactive deps (`rich` + `questionary`) yield exit **3** with install guidance. Non-interactive status needs **no** third-party packages (CI-safe).

## CLI

| Command | Description |
|---------|-------------|
| `ai-specs` / `ai-specs hub [path]` | Interactive status + command menu (see below) |
| `ai-specs setup [--agents <list>\|none] [--memory <list>] [--list]` | Install the global `ai-specs` skill in your coding agents, and Engram memory in the ones you choose |
| `ai-specs configure-recipes [path]` | Configure recipe config fields, check CLI deps, offer `ai-specs.env` values |
| `ai-specs init [path]` | Bootstrap `ai-specs/` (idempotent) |
| `ai-specs sync [path]` | Vendor deps, regen AGENTS.md, fan out (compact output by default) |
| `ai-specs sync [path] [--ignore-cli-version]` | Sync with optional CLI pin bypass |
| `ai-specs sync [path] [-v\|--verbose]` | Sync with full per-step detail instead of the compact summary |
| `ai-specs sync-agent [path] [--all\|--<agent>] [-v\|--verbose]` | Fan out per-agent configs only; `-v` forwards through fan-out |
| `ai-specs doctor [path]` | Read-only health check |
| `ai-specs guide [topic]` | Instructions a coding agent follows: `init`, `brief`, `recipes`, `skills`, `mcp`... |
| `ai-specs brief check [path]` | Who maintains `AGENTS.md`, and the lines only that file has |
| `ai-specs credentials set` / `get` / `unset` / `list` `[NAME]` | Global encrypted secrets shared by every project (process env > `ai-specs.env` > credentials); `set` reads the value from a hidden prompt or stdin |
| `ai-specs rules-audit [path]` | Read-only legacy rules inventory (JSON) |
| `ai-specs refresh-bundled [path]` | Update bundled skills/commands from the CLI |
| `ai-specs skills add <git-url> [path]` | Register a vendored skill (`[[deps]]`) and sync |
| `ai-specs skills list [path]` | List bundled, registered, local, and catalog skills |
| `ai-specs skills remove <id> [path]` | Remove a vendored skill from the manifest |
| `ai-specs add-dep <git-url> [path]` | Alias for `skills add` (backward-compatible) |
| `ai-specs recipe list [path]` | List available recipes |
| `ai-specs recipe add <id> [path]` | Add a recipe declaration |
| `ai-specs recipe init <id> [path]` | View recipe initialization brief |
| `ai-specs recipe files [<id>] [--root <dir>] [--reset <id> [--file <rel>]]` | Inspect or reset declarative `[[provides.user_files]]` |
| `ai-specs delivery sync` / `record` | Sync PR/MR delivery metadata from VCS CLI (`gh`/`glab`) or record approved/merged SHAs |
| `ai-specs worktree-cleanup` | Remove provably merged, clean worktrees and close matching tracker ledger rows |
| `ai-specs migrate --to odd\|sdd [--root <dir>] [--dry-run\|--apply] [--json]` | Migrate planning artifacts between OpenSpec (SDD) and ODD; dry run by default (`ai-specs guide migrate`) |
| `ai-specs upgrade [--dry-run] [--force] [-v]` | Upgrade global installation |
| `ai-specs version` | Print version |

Unknown `help` topics and extra `version` arguments are rejected with exit 2.

Every subcommand accepts an optional `[path]` (defaults to `cwd`) and `--help`.

`sync` and `sync-agent` print one compact `syncing <label>` line per step by
default; warnings, notices, and errors always pass through untouched. Pass
`-v`/`--verbose` to restore full per-step detail. A failing step always prints
its complete, unfiltered stdout+stderr regardless of mode, so compaction never
hides a diagnosis. Note: compact/verbose capture stdout and stderr separately
per step and replay them sequentially, so exact interleaving between the two
streams is not preserved in the summary view — acceptable for a status
overview, not a replacement for verbose output when debugging ordering.

## Key concepts

### Manifest (`ai-specs/ai-specs.toml`)

Single source of truth for the project's AI harness. Declares enabled agents,
MCP servers, skill dependencies, recipes, and optionally a CLI version pin
(`[tool]`). See [`docs/ai-specs-toml.md`](docs/ai-specs-toml.md) for the full
reference. See [`CHANGELOG.md`](CHANGELOG.md) for migration notes between CLI
versions. In a `monorepo-submodules` project, `[project].artifact_scope =
"subrepo"` keeps the manifest central while each subrepo holds its own ODD
artifacts; [`docs/artifact-scope.md`](docs/artifact-scope.md) is the migration
runbook.

### Agents

The `[agents].enabled` list controls which tools receive config. Supported:
`claude`, `cursor`, `opencode`, `codex`, `copilot`, `gemini`, `pi`, `omp`, `antigravity`. Each gets MCP
configs, skills, and commands in its native format (`.claude/commands`, `.cursor/commands`, and
`.omp/commands` use cache-backed symlinks; `.opencode/commands` uses copy mode; `antigravity` uses a
native `.agents/plugins/ai-specs/` bundle).

### MCP servers

Declare `[mcp.<name>]` blocks in the manifest. `ai-specs sync` distributes them
per agent, handling format differences. Entries that need variables or an OAuth
login are started by `ai-specs mcp run`, so no shell hook is needed.
See [`docs/mcp-distribution.md`](docs/mcp-distribution.md).

### Skills

Three tiers with automatic precedence (local > recipe > dependency):

| Source | Location | Committed |
|--------|----------|-----------|
| Local | `ai-specs/skills/<name>/` | Yes |
| Recipe | `.recipe/<recipe-id>/skills/<name>/` | No (gitignored) |
| Dependency | `.deps/<dep-id>/skills/<name>/` | No (gitignored) |

Use the `/skills-as-rules` slash command inside your agent to create local skills
interactively. For batch migration from legacy Cursor rules, run `/rules-audit`.

### Rules migration audit

`ai-specs rules-audit [path]` scans legacy rule sources read-only and emits JSON
inventory to stdout. The `/rules-audit` slash command consumes that JSON and
writes an advisory plan to `ai-specs/plans/rules-migration-<YYYY-MM-DD>.md`.

Classification buckets (suggestions only):

`keep_in_brief` · `enable_recipe` · `use_catalog_dep` · `create_local_skill` ·
`merge_into_skill` · `already_in_atl` · `deprecate_rule_file`

### Recipes

Named bundles of skills, commands, user-editable files (`[[provides.user_files]]`),
and MCP presets from the installed CLI catalog (8 recipes). Declared in
`[recipes.<id>]` with `enabled = true` (no version pin) and materialized by
`ai-specs sync`. Customize declared files under `ai-specs/recipes/<id>/` and inspect
or reset them with `ai-specs recipe files [--reset]`. See the
[recipe catalog](docs/recipes-catalog.md) for what each shipped recipe does and
the config it expects, [`docs/recipe-schema.md`](docs/recipe-schema.md) for
the `recipe.toml` schema, and
[`docs/migration-0x-to-1.0.md`](docs/migration-0x-to-1.0.md) for upgrading from `0.x`.

### Harness engineering

`ai-specs` treats agent configuration as infrastructure: a single manifest fans out
to every enabled tool. The primitives are skills, MCP servers, recipes, runtime
hooks, and derived instructions — versioned, vendored, and reproducible.

Recipes can also declare **agent-runtime hooks** (`[[provides.hooks]]`): one
portable script that `ai-specs sync` distributes to every enabled harness in its
native format (Claude `PreToolUse`, generated Cursor/OpenCode/Pi adapters). See
[`docs/runtime-hooks.md`](docs/runtime-hooks.md).

### Tracker Ledger

When a `tracker` capability is bound, its lifecycle is graded by one Go
predicate — a `--ledger` mode of the same verified `worktree-gate` binary (no
second binary, asset, or trust root). The provider recipe supplies configuration
and the human-facing `## Tracker` section; it is no longer a grader. Core item
fields stay provider-neutral, and no provider vocabulary is promoted into the
artifact contract.

- **Witness**: `ai-specs sync` writes
  `<git-common-dir>/ai-specs/ledger/witness.json` (`bound` / `ambiguous` /
  `unbound` / `declared-not-bound`). Only `bound` activates the ledger; a missing or
  unreadable witness is dormant, never guessed.
- **Store**: one record per work identity (Git common dir + branch, optionally the
  active change slug) at `<git-common-dir>/ai-specs/ledger/state.json` (v2 unified
  store), written atomically; the legacy `ledgers/tracker.json` remains read-only
  as a predecessor during migration.
  A branch reused after its item closed opens a new item; two open items
  are a human conflict.
- **Five checkpoints**: `work-start`, `apply-start`, `pr-review`, `pre-merge`,
  `archive-close` all reach the same predicate and exit `0`/`2` (block only).
- **Modes**: one project `ledger_mode` — `always`, `ask`, or `off` (default `ask`
  once a tracker is enabled; `warn` stays accepted as deprecated report-only;
  promotion is a human edit). `ask` opt-out is checkpoint-scoped.
- **Dormancy is `doctor`-only**: a `tracker-ledger` check reports the witness state
  (INFO/WARN) or infrastructure failure (ERROR); an `unbound` witness while the manifest
  enables a tracker recipe or declares tracking is a WARN (`run ai-specs sync`), and
  `changes status` prints a `warning:` line for it; the runtime brief gains no dormancy
  line.
- **No provider writes in this slice**: the ledger records and reconciles
  evidence — it performs no MCP/API create, update, move, comment, or label call.

See [`docs/capabilities.md`](docs/capabilities.md) for the capability contract and
[`docs/runtime-hooks.md`](docs/runtime-hooks.md) for the checkpoint hosts.

### Updating

```bash
ai-specs upgrade                     # fast-forward global install
ai-specs upgrade --dry-run           # preview only
ai-specs upgrade -v                  # show the full git output
```

The upgrade prints one line per step, then summarizes the versions you crossed.
When a release requires a post-upgrade action, it prints that under
**Action required** — read it, because nothing else will tell you.

After upgrading, run `ai-specs sync` in each project to refresh generated
artifacts. Coming from 1.0.1 or older, the first command in a terminal asks once which
coding agents get the global skill: see [`docs/machine-setup.md`](docs/machine-setup.md).

### Install footprint

`~/.ai-specs` is a partial clone with a sparse checkout: `openspec/`, `tests/`,
`.github/` and `tmp/` are not materialized, since nothing reads them at runtime.
The full commit history is kept — `ai-specs upgrade` needs it to verify your
install has not diverged, which a shallow clone would break.

To restore every file (for example to run the test suite from the install):

```bash
git -C ~/.ai-specs sparse-checkout disable
```

Narrowing is best effort. On a git without sparse-checkout support, or if
anything fails, you keep an ordinary full checkout and the upgrade still
succeeds.

## Project layout (this repo)

```
bin/ai-specs        ← global entrypoint
lib/                ← sync, init, agent config, renderers
bundled-skills/     ← skills shipped with the CLI
bundled-commands/   ← slash commands shipped with the CLI
catalog/recipes/    ← recipe definitions
templates/          ← scaffolding templates
docs/               ← reference documentation (start at docs/README.md)
tests/              ← test suite
```

## Development

Testing foundation exists at `tests/`. Run `./tests/run.sh` to execute the full
Go and shell test suite, or `./tests/validate.sh` for syntax checks followed by
the test suite. The `skill-sync` bundled skill validates and normalises SKILL.md
frontmatter across all project skills.

## License

MIT

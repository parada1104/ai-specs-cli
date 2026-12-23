# recipe.toml Schema

This document is the canonical reference for `recipe.toml` and recipe-level
concepts. For manifest-level bindings and config overrides, see
[`docs/ai-specs-toml.md`](ai-specs-toml.md).

A recipe is a named, versioned bundle of AI agent primitives that `ai-specs sync` can materialize into a project.

For normal consumer projects, `catalog/recipes/` is not part of the project workspace. The directory layout below describes recipe authoring inside the CLI's bundled catalog. Consumer projects declare recipes in `ai-specs/ai-specs.toml`, and the CLI resolves them from its own catalog during `recipe add`, `recipe init`, `recipe list`, and `sync`.

## Directory layout

```
catalog/recipes/<id>/
├── recipe.toml
├── skills/         # optional — bundled skills
├── commands/       # optional — slash commands
├── templates/      # optional — file templates
├── docs/           # optional — documentation files
└── hooks/          # optional — runtime hook scripts ([[provides.hooks]])
```

## `[recipe]` table

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Recipe identifier; matches directory name |
| `name` | string | yes | Human-readable name |
| `description` | string | yes | Short description |
| `version` | string | yes | Exact version string |
| `author` | string | no | Author or organization |
| `license` | string | no | SPDX license identifier |
| `tags` | array of strings | no | Domain/category labels (e.g. `vcs`, `tracker`, `infra`, `quality`, `storage`) used for conflict detection |
| `conflicts_with` | array of strings | no | Recipe IDs this recipe is incompatible with; a recipe may not list itself |

### `tags` and `conflicts_with`

```toml
[recipe]
id = "vcs-flow"
# ...
tags = ["vcs"]
conflicts_with = ["another-vcs-recipe"]
```

During `ai-specs sync`, enabled recipes are checked for tag conflicts:

- **Warning** — two enabled recipes share a tag (same capability category, e.g. two `vcs` flows) but neither lists the other in `conflicts_with`.
- **Fatal** — two enabled recipes share a tag *and* one lists the other in `conflicts_with`. The relationship is symmetric: only one side needs to declare it. Sync fails until one is disabled.

## `[provides]` table

### `skills`

Array of objects:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Skill identifier |
| `source` | string | yes | `"bundled"` or `"dep"` |
| `url` | string | yes for `dep` | Git URL to clone |
| `path` | string | no | Subdirectory inside the repo |
| `ref` | string | no | Full 40-character commit SHA a `dep` skill is pinned to. A pinned source is downloaded once per CLI home (`cache/vendor/`) and shared by every skill and project, so later syncs need no network. Branches, tags and short SHAs are rejected. Without `ref`, the source's default branch is cloned on every sync. |

### `commands`

Array of objects:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Command identifier |
| `path` | string | yes | Relative path to `.md` file inside recipe directory |

### `mcp`

Array of tables with MCP server configuration:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | MCP preset identifier |
| ... | any | no | Any MCP fields (`command`, `args`, `env`, etc.) |

Inside a preset, `env` maps each declaration key to an environment variable
reference (`$VAR`) that the harness resolves at runtime. A preset may also
declare `env_allowed` — an inline table keyed by the same declaration key
whose value is a list of accepted values (case-insensitive), for example
`env_allowed = { OPENPROJECT_AUTH = ["basic", "bearer"] }`. When a var has
declared allowed values the CLI prompts with a constrained select (so an
out-of-set value is unrepresentable) and `doctor` emits a `harness-env-value`
WARN early when the configured value in `ai-specs.env` is outside the set;
unconstrained vars keep the free-text prompt.

A preset may also declare `env_optional`, a list of the variable names (the
`$VAR` the `env` table references) that need no value, for example
`env_optional = ["OPENPROJECT_AUTH"]`. An optional variable with no value in
`ai-specs.env` is silent in `sync` and `doctor`, does not stop `ai-specs mcp run` or
`mcp login`, is never prompted by `configure-recipes` or `recipe add`, and is still listed in `ai-specs.env.example` as
`optional for <preset> (<recipe>)`. Every variable not listed is required;
a variable required by any enabled preset stays required. `env_optional` must be
a list of non-empty strings.

An HTTP preset (`type = "http"`, with a `url`) may declare `oauth`, a neutral
table for a pre-registered OAuth client: `client_id` and `client_secret`, each a `$VAR`
reference to an environment variable, plus `scope` and `redirect_uri` as literals.
`redirect_uri` must be a literal URL because `callbackPort` and `callbackPath` are read
from it. The recipe never holds the secret value: a `client_secret` that is not a `$VAR`
reference is not written to any runtime, and `sync` warns. An `oauth` table with none of
the four keys is discarded with a warning. `ai-specs sync` renders the block in each
runtime's own keys and reference syntax:

- cursor (`.cursor/mcp.json`): `auth` with `CLIENT_ID` and `CLIENT_SECRET` as `${env:VAR}`,
  and `scopes` split from `scope`.
- opencode (`opencode.json`): `oauth` with `clientId`, `clientSecret`, `scope`,
  `callbackPort` and `redirectUri`, the references as `{env:VAR}`.
- omp (`.omp/mcp.json`): `oauth` with `clientId`, `clientSecret`, `scope`, `redirectUri`,
  `callbackPort` and `callbackPath`, the references as `${VAR}`.

`callbackPort` and `callbackPath` come from `redirect_uri`. Claude Code (`.mcp.json`), Codex
(`.codex/config.toml`) and Pi (`.pi/mcp.json`) get no entry for a server with `oauth`: `sync`
leaves the server out of each file and prints one warning per server and target, naming the
reference that runtime does not expand (Codex: `url`; Claude Code: `oauth`; Pi: `url` and
`oauth`). When that server is the only one a file would hold, `sync` writes no such file and
`ai-specs doctor` does not require it.
An HTTP entry is written without `env`: its `env` table only declares the variables
listed in `ai-specs.env.example`.

### `templates`

Array of tables:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `source` | string | yes | Relative path inside recipe directory |
| `target` | string | yes | Relative path inside project root |
| `condition` | string | no | `"not_exists"` (default) — skip if target already exists |

> **#104 note:** Managed templates with `condition = "not_exists"` are written once
> and are **not** refreshed on later syncs. After a CLI upgrade, existing on-disk
> template targets keep their current content. Expect a WARN/docs note only —
> full managed-template refresh is a separate follow-up.


### `docs`

Array of tables:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `source` | string | yes | Relative path inside recipe directory |
| `target` | string | yes | Relative path inside project root |

Only `source` and `target` are part of the supported docs contract. Extra keys
may be tolerated by parsing, but doc materialization currently copies declared
files unconditionally and does not apply template-style conditions.

### `[provides.brief]`

A recipe may contribute prose fragments to the agent runtime brief via the optional
`[provides.brief]` table. When enabled, the harness collects fragments from all enabled
recipes (in `enabled` declaration order), deduplicates them, applies `{config.KEY}`
placeholder substitution, and merges the result with the project's own `[brief]` entries
before generating `AGENTS.md`.

When `[provides.brief]` is absent, the recipe contributes no fragments and produces
no change in the renderer's output.

See [`docs/ai-specs-toml.md`](ai-specs-toml.md) for the manifest-side `[brief]` table,
`<section>_mode` append/replace control, and `mcp_descriptions` override-fills-gap.

#### Contributable sections

Only the following sections may appear under `[provides.brief]`:

| Section | Brief heading rendered |
|---------|------------------------|
| `runtime_flow` | `## Runtime Flow` |
| `context_sources` | `## Context Sources` |
| `conflict_policy` | `## Conflict Policy` |
| `workflow_rules` | `## Workflow Rules` |
| `useful_commands` | `## Useful Commands` |
| `mcp_descriptions` | `## Runtime MCPs` (per-server description) |

> **Project-only sections** — `intro` and `purpose` are exclusively for the project
> manifest `[brief]` table. Declaring them in `[provides.brief]` is a validation error:
>
> ```
> [provides.brief].intro: section is project-only; recipes MUST NOT contribute it
> ```

#### Two supported fragment forms

**Form 1 — simple string array** (use when semantic deduplication by key is not needed):

```toml
[provides.brief]
workflow_rules = [
  "Create a dedicated worktree for changes that write artifacts or modify code.",
  "Do not push to `{config.integration_branch}` without a PR.",
]
```

Each string becomes a bullet with `key = null`. Deduplication uses exact text matching.

**Form 2 — array of inline-tables with explicit `key`** (enables stable semantic deduplication
across recipes when multiple recipes might contribute the same concept):

```toml
[[provides.brief.context_sources]]
key  = "trello-source-of-truth"
text = "Trello is the source of truth for work state and dependencies."

[[provides.brief.context_sources]]
key  = "vault-canonical"
text = "Vault is the canonical note-taker for decisions and handoffs."
```

Both `key` and `text` are required for the inline-table form. If either is missing, parsing
raises a validation error naming the missing field.

A single section MUST use one form consistently — mixing string values and inline-table
entries in the same section is a validation error.

#### `{config.KEY}` substitution

Fragment text strings support `{config.KEY}` placeholder substitution. The namespace is
the recipe's own merged config (default values from `[config]` plus any `[recipes.<id>.config]`
overrides from the project manifest).

```toml
[provides.brief]
workflow_rules = [
  "Do not push to `{config.integration_branch}` without a PR.",
  "Run `{config.test_command}` before opening a PR.",
]
```

With `integration_branch = "development"` and `test_command = "./tests/run.sh"` in the
resolved recipe config, the rendered bullets become:

```
- Do not push to `development` without a PR.
- Run `./tests/run.sh` before opening a PR.
```

**Substitution rules:**

- Only `{config.KEY}` placeholders are substituted (the `config.` prefix is required).
- Bare `{KEY}` references (without the `config.` prefix) are left verbatim.
- If a key is referenced but absent from the recipe's merged config, the placeholder is
  preserved verbatim in the output — the render never fails due to a missing key.
- `{{` renders as a literal `{`; `}}` renders as a literal `}`. Use these escapes when
  you need literal curly braces in prose or code examples.

**Escape example:**

```toml
[provides.brief]
workflow_rules = [
  "Run `{config.test_command}` (do not use {{skip}} to bypass hooks).",
]
```

With `test_command = "./tests/run.sh"`, the rendered output is:

```
- Run `./tests/run.sh` (do not use {skip} to bypass hooks).
```

> **Authoring guidance** — always write generic, placeholder-based prose in recipe
> `[provides.brief]` declarations. Use `{config.KEY}` for any project-specific value
> (branches, commands, board IDs). Hard-coding project-specific literals defeats the
> purpose of reusable recipes and makes deduplication unpredictable.

#### `key` field and deduplication

When two enabled recipes declare a fragment with the same `key`, the **first** recipe in
the `enabled` list wins and the later one is silently discarded. This makes recipe ordering
meaningful for semantic deduplication.

When `key` is `null` (simple string array form), deduplication falls back to exact-string
matching: if a fragment with the same resolved text already appears in the output (from a
previous recipe or from the manifest itself), the duplicate is discarded.

#### `mcp_descriptions` section

The `mcp_descriptions` section follows the inline-table form exclusively. Use `key` to
name the MCP server and `text` to provide the description:

```toml
[[provides.brief.mcp_descriptions]]
key  = "trello"
text = "Project tracking through the Trello board."

[[provides.brief.mcp_descriptions]]
key  = "engram"
text = "Operational/session memory (global MCP)."
```

The project manifest `[brief].mcp_descriptions` overrides on a per-server basis. See
[`docs/ai-specs-toml.md`](ai-specs-toml.md) for the precedence rule.

### `hooks` (agent-runtime lifecycle hooks)

Array of tables declaring **agent-runtime** lifecycle hooks (distinct from the
sync-time `[[hooks]]` table below). Each hook is a single portable script that
`ai-specs sync` distributes to every enabled harness in its native format.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Hook identifier; unique within the recipe |
| `event` | string | yes | Abstract event: `pre-tool-use`, `post-tool-use`, `session-start`, `stop` |
| `script` | string | yes | Path inside the recipe directory (no `../`, no absolute paths) |
| `matcher` | string | no | Tool-name pattern (e.g. `Edit\|Write`) |
| `blocking` | boolean | no | Whether the hook can block the action (default `false`) |
| `description` | string | no | Human-readable description |

```toml
[[provides.hooks]]
id          = "worktree-gate"
event       = "pre-tool-use"
script      = "hooks/worktree-gate.sh"
matcher     = "Edit|Write|MultiEdit|NotebookEdit"
blocking    = true
description = "Block writes to the main worktree on a protected branch"
```

Runtime hooks are declared **only** in `recipe.toml`, never in the project
manifest. Tunable values ride the existing `[config.*]` → `[recipes.<id>.config]`
override path and reach the rendered hook as environment variables. See
[`docs/runtime-hooks.md`](runtime-hooks.md) for the normalized script contract,
the abstract→native event map, and per-harness distribution details.

## Manifest declaration

In `ai-specs/ai-specs.toml`:

```toml
[recipes.<id>]
enabled = true
```

- `enabled` (boolean, required): must be `true` for the recipe to materialize
- `version` (string, optional legacy): ignored with a WARN when present; sync always uses the installed CLI catalog

## Version pins (legacy)

Per-recipe `version` pins are no longer required. If a legacy `version` key remains in the manifest, sync emits a WARN and continues with the catalog shipped by the installed CLI. After `ai-specs upgrade`, run `ai-specs sync` — no toml pin bump is needed.

## Conflict detection

If two enabled recipes declare the same primitive ID (skill, command, or MCP), sync fails with an explicit error naming both recipes and the conflicting ID.

---

# Recipe V2 Additions

V2 tables are **strictly optional**. A V1 recipe requires zero changes to continue working.

## `[[capabilities]]` table

Declares capabilities that this recipe provides. Capabilities are abstract identifiers that other recipes or the manifest can bind to.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | yes | Capability identifier; must be non-empty kebab-case |

Example:

```toml
[[capabilities]]
id = "tracker"

[[capabilities]]
id = "canonical-memory"
```

Duplicate capability IDs within the same recipe cause a validation error.

## `[[deps.cli]]` table

Declares CLI binaries the recipe needs on `PATH`. Purely additive — recipes without
`[deps]` parse unchanged. Checked by `ai-specs doctor` (WARN for missing required
deps; exit code unchanged) and by the config wizard before prompting.

Placement convention: after `[[capabilities]]` / `[[hooks]]`, before the first
`[config.*]` table.

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `binary` | yes | — | Executable name checked via `PATH` |
| `purpose` | yes | — | Human label shown in doctor / wizard panels |
| `required` | no | `true` | `false` → INFO when missing (never WARN) |
| `install_url` | no | `""` | Guidance link when no installer map entry / user declines |
| `version_check` | no | `""` | Shell command whose output is scanned for a version |
| `min_version` | no | `""` | Minimum version; unparseable versions never block for legacy dependencies |
| `installer` | no | `""` | Constrained installer kind; currently `github-release` for the OpenProject provider |
| `repository` | no | `""` | Allowlisted source repository required by `github-release` |
| `release_policy` | no | `""` | Release selection policy; currently `latest-stable` |
| `when_config` | no | `{}` | Inline table of `<config key> = "<value>"`. The dep is in force only when every listed config key equals its value; a key missing from the manifest takes the field default. Each key must be a declared `[config]` field and each value a string, or (for `[[deps.cli]]` only) a list of accepted strings, where `""` also matches a key that is unset and has no default: `{ mode = "managed", runtime = ["", "container"] }`. Doctor and the config gate probe only the deps in force. |

```toml
[[deps.cli]]
binary = "gh"
purpose = "Create and manage GitHub pull requests"
required = true
install_url = "https://cli.github.com/"
version_check = "gh --version"
min_version = "2.40.0"
when_config = { provider = "github" }
```

`when_config` lets one recipe declare per-provider CLIs. With `provider` set to
`gitlab`, doctor checks `glab` and `jq` and skips `gh` (`bitbucket` uses
Atlassian Remote MCP v2 over HTTP with OAuth 2.1 DCR and declares no CLI dep).
The golden projection includes `when_config` only for deps that declare it.

Unknown keys raise `RecipeValidationError`. Detection is always safe: doctor and
non-TTY paths never install. On an interactive TTY, configure may **offer** opt-in
installation for known package-manager binaries and for a validated
`github-release` dependency. GitHub release
installation is restricted to the recipe's allowlisted repository, target/archive
contract, checksum verification, and atomic managed cache. Nothing is installed
without an explicit Yes; `npx` remains guidance-only and `recipe init` remains read-only.

## `[config]` schema declaration

Defines configuration fields that the recipe expects. Values can be overridden per-project in the manifest under `[recipes.<id>.config]` (see [`docs/ai-specs-toml.md`](ai-specs-toml.md)).

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `required` | boolean | yes | Whether the field must be provided |
| `type` | string | no | Optional hint for the expected type (`string`, `integer`, `boolean` by convention) |
| `default` | any | no | Default value when not overridden |
| `enum` | array of strings | no | Closed set of allowed values. When present, sync rejects any manifest override outside the list. |
| `validation` | table | no | Validation rules. Currently supports `validation.regex` for string pattern matching. |
| `help_text` | string | no | Contextual help shown to the user during interactive config prompts (e.g., where to find a value, link to docs). Displayed by the TUI config wizard. |
| `prompt` | boolean | no | `false` keeps the interactive wizards from asking for the field; it stays at its manifest value or default. Defaults to `true`. |
Example:

```toml
[config.timeout]
required = false
type = "integer"
default = 30

[config.board_id]
required = true
type = "string"
validation.regex = '^[0-9a-fA-F]{24}$'
help_text = "Find your board ID in the Trello URL (24 hex chars). This is NOT the 8-char shortLink."

[config.gate_mode]
required = false
type = "string"
default = "always"
enum = ["always", "ask", "off"]
```

Missing `required` causes a validation error. The current validator treats
`type` as descriptive metadata, but `enum` is enforced as a closed set at sync
time.

## `[[hooks]]` lifecycle events

Hooks run after all primitives are materialized.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `event` | string | yes | Lifecycle event name (`on-sync`) |
| `action` | string | yes | Action to execute (`validate-config`) |

Example:

```toml
[[hooks]]
event = "on-sync"
action = "validate-config"
```

Unknown actions emit a warning and are skipped; sync continues.

## `[init]` workflow declaration

Declares an optional, agent-facing initialization workflow for project-specific setup. Init is **read-only and reviewable by default**: it prints a setup brief, proposed config targets, MCP guidance, and template/override preview, but it does not mutate files or run `sync`.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `prompt` | string | yes | Relative path to an init prompt file inside the recipe directory |
| `description` | string | no | Human-readable setup summary |
| `needs_manifest` | boolean | no | Whether the workflow expects manifest context in the brief |
| `needs_mcp` | array of strings | no | MCP server IDs relevant to setup/discovery |

Example:

```toml
[init]
prompt = "docs/init.md"
description = "Configure tracker board and list mappings"
needs_manifest = true
needs_mcp = ["trello"]
```

Prompt path rules:

- `prompt` must be relative to the recipe directory.
- Absolute paths and parent traversal outside the recipe directory are invalid.
- The prompt target must exist and must be a file.
- Unknown `[init]` fields are rejected so the contract stays small and explicit.

### `ai-specs recipe init <id> [path]`

The command prints an agent-readable initialization brief for a recipe that declares `[init]`.

The brief includes:

- Recipe identity, install state, and init metadata.
- Prompt content from the recipe.
- Project manifest context when relevant.
- Existing `[recipes.<id>.config]` keys and schema-aligned setup targets.
- MCP discovery for configured servers and recipe-provided presets.
- Template/override target preview with create/update/skip guidance.
- Reviewable next actions for the human or agent.

The command is intentionally separate from `ai-specs sync`:

- It does not add recipe declarations to the manifest.
- It does not write `[recipes.<id>.config]` values.
- It does not copy bundled skills, commands, templates, or docs.
- It does not generate `.recipe-mcp.json`, agent configs, or registries.

Durable setup values that a human approves should be written under `[recipes.<id>.config]` unless another existing manifest section owns the value. For example, a Trello board ID belongs in recipe config, while MCP command/env declarations belong under `[mcp.<name>]`.

MCP discovery output must redact secret-like literal values. Env references such as `$TOKEN` are displayed as references rather than resolved. Init guidance preserves the sync-time rule that project manifest MCP values take precedence over recipe defaults.

Init is idempotent: rerunning it detects existing `[recipes.<id>]`, existing config keys, and existing template/override targets, then proposes updates or skips instead of duplicate declarations, duplicate keys, or silent overwrites.

---

## Conditional config: `required_when`, `when_config` and `[[provides.mcp]] when_config`

Three keys make a declaration depend on the effective config (the declared defaults
plus the manifest's `[recipes.<id>.config]` overrides). Both are validated like
`[[deps.cli]].when_config`: every key must be a declared `[config]` field, and every
value must be a string.

- **`[config.<field>].required_when = { <key> = "<value>" }`.** The field is required
  when every pair matches the effective config. A required-when field is reported
  missing exactly like `required = true`, by `ai-specs sync`'s `validate-config` hook
  and by the merge-config check. Example: `team_key` is required when `provider = "linear"`.
- **`[config.<field>].when_config = { <key> = "<value>" }`.** The field belongs to that
  branch without being required there. Example: trello's `done_list` declares
  `when_config = { provider = "trello" }`.

A field whose `required_when` or `when_config` does not hold for the effective config
belongs to another branch: the `recipe add` tree does not ask it, neither the
`validate-config` hook nor the merge-config check requires it (even with
`required = true`), and the hook skips its value (a stale `board_id = ""` under
`provider = "linear"` is not matched against trello's pattern).
- **`[[provides.mcp]] when_config = { <key> = "<value>" }`.** The preset is in force
  only when the condition holds. A preset that is not in force is not rendered, is not
  counted by `ai-specs doctor`, and its env vars are neither scaffolded nor required.
  The key is never rendered into the agent MCP config.

```toml
[config.provider]
required = false
type = "string"
default = "trello"
enum = ["trello", "linear", "jinna"]

[config.team_key]
required = false
type = "string"
required_when = { provider = "linear" }

[[provides.mcp]]
id = "linear"
type = "http"
url = "https://mcp.linear.app/mcp"
timeout = 30000
when_config = { provider = "linear" }
```

## Reference recipe: `tracker-flow`

`catalog/recipes/tracker-flow/recipe.toml` is the most complete current
example in this repo. It replaces `trello-mcp-workflow` and demonstrates the
`provider` enum, `required_when` and `when_config` above. It demonstrates:

- `[recipe]` metadata and version pinning
- `[[capabilities]]` declarations
- `[[hooks]]` declarations for sync-time and runtime-deferred actions
- `[config.<field>]` schema entries
- `[provides]` primitives for bundled skills, commands, templates, and docs

Use it as a reference recipe for V2 structure, but treat this document as the
canonical contract when example details and implementation ergonomics diverge.

## Managed templates (#104)

Templates with `condition = "not_exists"` are copied once when the target is absent.
Sync does **not** refresh those targets after a CLI upgrade. If you need the newer
catalog template, update the project file manually (or remove it and re-sync).
This is WARN/docs-only — there is no automatic template refresh path.

## Declarative user files (`[[provides.user_files]]`, v1.0.0)

In `v1.0.0`, `[[provides.user_files]]` replaces legacy `overrides/` with
declarative, user-editable, committable files materialized under
`ai-specs/recipes/<recipe>/`:

```toml
[[provides.user_files]]
source = "templates/github-pr.md"
target = "ai-specs/recipes/vcs-flow/pr-template.md"
when_config = { provider = "github" }
description = "GitHub pull request body template"
```

- `sync` tracks each materialized file's SHA-256 in the lock and classifies it
  as `current`, `modified`, `missing`, or `untracked`. User edits (`modified`)
  are never overwritten by `sync`.
- `when_config` scopes materialization to the matching config value (for
  example `pr-template.md` vs `mr-template.md`, or `card-template.md` vs
  `issue-template.md` vs `work-package-template.md`).
- Inspect or restore defaults with `ai-specs recipe files [<id>] [--root <dir>]`
  and `ai-specs recipe files --reset <id> [--file <rel>] [--root <dir>]`.
  Resetting a modified file saves an immutable backup preserving its original
  extension.


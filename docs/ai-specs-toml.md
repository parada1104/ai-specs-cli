# ai-specs.toml Reference

`ai-specs/ai-specs.toml` in the project root is the ONLY V1 source of truth.

This document is the canonical manifest reference for the current `ai-specs`
runtime. It documents only fields and behaviors that are already implemented by
the current runtime, sync pipeline, and current specs.

## Canonical V1 surface

The manifest surface supported today is:

- `[project]`
- `[agents]`
- `[[deps]]`
- `[mcp.<name>]`
- `[recipes.<id>]`
- `[recipes.<id>.config]`
- `[[bindings]]`
- `[brief]`
- `[brief.mcp_descriptions]`
- `[tool]`
Recipe-specific schema details live in [`docs/recipe-schema.md`](recipe-schema.md).

## Compatibility rules

Conservative compatibility rules in V1:

- Missing `[agents]`, `[[deps]]`, and `[mcp]` remain valid and normalize to stable defaults.
- `project.subrepos` remains validated by the existing root target resolver.
- MCP `env` is the canonical field name.
- MCP `environment` is still accepted as a tolerated input alias and normalizes to `env`.
- `env = ["VAR"]` is treated as an env-reference form and normalizes to `{ VAR = "$VAR" }`.
- `env = { VAR = "literal" }` is preserved as a literal mapping.
- Env reference values accept both `$VARIABLE_NAME` (canonical) and `${VARIABLE_NAME}` (tolerated fallback). An entry with references is rendered as `ai-specs mcp run` (see [Environment variables](#environment-variables-harness-env)); only the entries listed there as not launched keep the agent's own syntax (`{env:VAR}` for OpenCode, `${VAR}` for Claude/Cursor). Variable names must follow shell convention (`[A-Z_][A-Z0-9_]*`); other strings pass through as literals.
- A manifest without `[recipes.*]`, `[recipes.<id>.config]`, or `[[bindings]]` remains valid.

## Field classification

| Surface | Fields | Status |
|---------|--------|--------|
| `[project]` | `name` | optional, default `""` |
| `[project]` | `subrepos` | optional, default `[]`, validated as root-relative target paths |
| `[project]` | `repo_topology` | optional, default `auto`; `auto` / `standalone` / `monorepo-apps` / `monorepo-submodules` |
| `[project]` | `artifact_scope` | optional, default `"root"`; `root` / `subrepo`; an unknown value resolves to `root` and is reported by `doctor` |
| `[project]` | `test_command` | optional; a string or an array of non-empty strings, run at the repository root |
| `[project.test_commands]` | `<subrepo>` | optional; one string or array per key; each key must be listed in `[project].subrepos` |
| `[agents]` | `enabled` | optional, default `[]` |
| `[[deps]]` | `id`, `source` | only required minimum fields |
| `[[deps]]` | `path`, `scope`, `auto_invoke`, `license`, `vendor_attribution`, `version` | optional passthrough fields consumed by vendoring/rendering |
| `[mcp.<name>]` | `command` | optional |
| `[mcp.<name>]` | `args` | optional, default `[]` |
| `[mcp.<name>]` | `env` | optional canonical field, default `{}` |
| `[mcp.<name>]` | `environment` | tolerated input alias of `env` |
| `[mcp.<name>]` | `timeout` | optional |
| `[mcp.<name>]` | `enabled` | tolerated passthrough field |
| `[recipes.<id>]` | `enabled` | required; boolean — must be `true` to materialize |
| `[recipes.<id>]` | `version` | optional legacy; ignored with WARN — sync uses CLI catalog |
| `[recipes.<id>.config]` | `<key> = <value>` | optional per-recipe overrides; unknown keys warn and are ignored |
| `[[bindings]]` | `capability`, `recipe` | optional explicit capability binding |
| `[brief]` | `render` | optional; boolean; default `true` — when `false`, `ai-specs sync`/`init` do not write `AGENTS.md` (manual brief; recipe fragments not merged) |
| CLI | `--adopt-brief` | explicit one-time handoff of an existing `AGENTS.md`; refused while the file has a line the generated brief lacks |
| `[brief]` | `intro` | optional; multi-line string; rendered as a `>` blockquote after H1 |
| `[brief]` | `purpose` | optional; string; one-line project description in `## Project` |
| `[brief]` | `runtime_flow` | optional; array of strings; bullets **appended after** recipe-contributed fragments in `## Runtime Flow` |
| `[brief]` | `context_sources` | optional; array of strings; bullets **appended after** recipe-contributed fragments in `## Context Sources` |
| `[brief]` | `conflict_policy` | optional; array of strings; bullets **appended after** recipe-contributed fragments in `## Conflict Policy` |
| `[brief]` | `workflow_rules` | optional; array of strings; bullets **appended after** recipe-contributed fragments in `## Workflow Rules` |
| `[brief]` | `useful_commands` | optional; array of strings; extra bullets **appended after** recipe-contributed fragments in `## Useful Commands` |
| `[brief]` | `runtime_flow_mode` | optional; `"append"` (default) or `"replace"` — suppress all recipe fragments for `runtime_flow` when `"replace"` |
| `[brief]` | `context_sources_mode` | optional; `"append"` (default) or `"replace"` — suppress all recipe fragments for `context_sources` when `"replace"` |
| `[brief]` | `conflict_policy_mode` | optional; `"append"` (default) or `"replace"` — suppress all recipe fragments for `conflict_policy` when `"replace"` |
| `[brief]` | `workflow_rules_mode` | optional; `"append"` (default) or `"replace"` — suppress all recipe fragments for `workflow_rules` when `"replace"` |
| `[brief]` | `useful_commands_mode` | optional; `"append"` (default) or `"replace"` — suppress all recipe fragments for `useful_commands` when `"replace"` |
| `[brief.mcp_descriptions]` | `<server-name>` | optional; overrides the recipe-provided default description per server; entries not covered by the project fall back to the recipe-declared value |
| `[tool]` | `version` | optional; exact CLI version pin (semver) |
| `[tool]` | `min_version` | optional; minimum acceptable CLI version (semver); mutually exclusive with `version` |
| `[tool]` | `policy` | optional; `exact` or `min` (inferred from which version field is set) |

## Manifest sections

### `[project]`

Project metadata owned by the repo.

```toml
[project]
name = "my-project"
subrepos = ["packages/app", "packages/docs"]
repo_topology = "auto"   # auto | standalone | monorepo-apps | monorepo-submodules
artifact_scope = "root"  # root | subrepo
```

`test_command` declares how the project runs its tests. It is a string, or an array
of non-empty strings for a polyglot root (the commands run in order). A monorepo
adds one command per declared subrepo under `[project.test_commands]`:

```toml
[project]
subrepos = ["web", "api"]
test_command = "./tests/validate.sh"   # or ["go test ./...", "npm test"]

[project.test_commands]
"web" = "npm test"
"api" = ["go test ./...", "golangci-lint run"]
```

`ai-specs sync` renders these into the runtime brief's Useful Commands section,
labelled with their scope (`- Tests (web): ...`). An empty value, a wrong type or
a subrepo key that is not in `subrepos` is an invalid declaration and renders no
command line. `ai-specs sync` also moves the `[recipes.tdd-flow.config].test_command`
of old manifests here before it removes the retired `tdd-flow` recipe.

`repo_topology` is CLI-owned: planning, materialization/stamping, brief
rendering, `doctor`, `status`, recipe-configure grounding, and the init TUI all
read this one value. `auto` detects initialized `.gitmodules` entries →
`monorepo-submodules`, else `standalone`; it never auto-selects
`monorepo-apps` (naming-only, same mechanics as `standalone`).

`repo_topology` is independent of worktree-flow: it keeps resolving even when
that recipe is disabled.

`recipes.worktree-flow.config.repo_topology` remains readable as a deprecated
compatibility alias for one migration window — the project field wins when both
are present, and a recipe-only value is reported with a deprecation marker
(`doctor` WARN). New flows write the project field only.

`artifact_scope` decides which repository holds the ODD artifacts (`odd/specs`,
`odd/tasks/<change>.md`, `odd/changes/<change>/`). It is optional and
retrocompatible: the default `"root"` keeps the artifact root at the repository
root a command was given, exactly as before.

- `"subrepo"` makes the artifact root the repository the session runs in. Only a
  session inside a subrepo of a `monorepo-submodules` project (declared in
  `[project].subrepos`, registered as a Git submodule, or both) splits the roots;
  a standalone repository, a `monorepo-apps` project and the superproject itself
  keep manifest and artifacts together.
- The manifest stays central. A session inside a submodule discovers
  `ai-specs/ai-specs.toml` from the superproject, so mode, posture, tracker and
  recipes keep one source; discovering it never moves the artifacts back to the
  superproject.
- With the key active the superproject owes no ODD artifact: a transversal docs or
  config session there needs no plan and no change, and no artifact is synthesized
  for it. Its own planning tree, if it holds one, is still graded when you run the
  gates against it.
- `ai-specs sync` keeps fanning derived configuration out of the superproject and
  also scaffolds an empty `odd/{specs,tasks,changes}` in each subrepo target that
  lacks one. It never copies the superproject's specs and never rewrites an existing
  `odd/` tree.
- An unknown value (for example `"workspace"`) resolves to `root` and is reported as
  an `ERROR` by `ai-specs doctor` (`artifact-scope`), never silently applied.
- A change spanning two repositories is two changes with the same name, one per
  repository. `ai-specs changes status` reports the same name found in a sibling
  subrepo as a note (and in its JSON report) without changing the exit code.

To move a project whose artifacts still live in the superproject root, follow
[`artifact-scope.md`](artifact-scope.md).

### `[tool]`

Optional CLI version policy for the project. When set, `ai-specs sync` validates
the running CLI before writing files. Lock metadata (`ai-specs/.ai-specs.lock`
`[meta]`) records the CLI version on each successful sync.

```toml
[tool]
version = "0.12.2"
policy = "exact"
```

Minimum version instead of exact pin:

```toml
[tool]
min_version = "0.11.0"
policy = "min"
```

Use `ai-specs doctor` to compare installed, pinned, and last-synced CLI versions.
Pass `ai-specs sync --ignore-cli-version` to bypass enforcement in emergencies.

### `[agents]`

Controls which agent-specific derived files are generated. Supported values:
`claude`, `cursor`, `opencode`, `codex`, `copilot`, `gemini`, `pi`, `omp`,
`antigravity`.

```toml
[agents]
enabled = ["claude", "cursor", "opencode"]
```

### `[[deps]]`

Declares vendored external skills.

```toml
[[deps]]
id = "code-review"
source = "https://github.com/example/skills"
path = "skills/code-review"
scope = ["root"]
version = "1.0.0"
```

### `[mcp.<name>]`

Declares MCP server config that will be rendered into agent-native files.

```toml
[mcp.openmemory]
command = "npx"
args = ["-y", "@openmemory/mcp"]
env = ["OPENMEMORY_API_KEY"]
timeout = 30000
```

### `[recipes.<id>]`

Enables a named recipe. Sync materializes the catalog version shipped with the
installed CLI; no per-recipe pin is required. A legacy `version` key is ignored
with a WARN.

```toml
[recipes.tracker-flow]
enabled = true
```

### `[recipes.<id>.config]`

Overrides defaults from the recipe's `[config]` schema. See
[`docs/recipe-schema.md`](recipe-schema.md) for the recipe-level `[config]` contract.

```toml
[recipes.tracker-flow.config]
provider = "trello"
board_id = "abc123"
default_list = "In Progress"
```

`provider` selects the tracker: `trello` (default), `linear` or `jinna`. `board_id`
is required when `provider = "trello"`, and `team_key` when `provider = "linear"`.
`ai-specs sync` migrates an existing `[recipes.trello-mcp-workflow]` table to
`[recipes.tracker-flow]` with `provider = "trello"`, keeping every other key. It
never copies Trello boards or cards to another provider.

`worktree-flow` also supports gated write modes:

```toml
[recipes.worktree-flow.config]
gate_mode = "ask"
gate_scope = "auto"     # auto | superrepo | subrepo
```

`gate_scope` is independent from `gate_mode` and `repo_topology` and controls
which proven repository owners the worktree gate protects:

| `gate_scope` | Protected owner | Superrepo behavior |
|---|---|---|
| `auto` | Superrepo and initialized subrepos | Protects both; canonical superrepo `openspec/changes/**` is allowed |
| `superrepo` | Proven superrepo | Protects superrepo; allows subrepo writes |
| `subrepo` | Proven initialized subrepos | Protects subrepos; allows superrepo writes for the central workflow |

The `superrepo`/`subrepo` classifications require `repo_topology = "monorepo-submodules"` (or `auto` resolving to it); standalone and monorepo-apps retain the original protected-primary behavior. `WORKTREE_GATE_SCOPE` may override the stamped value for one invocation; invalid values warn and fall back safely.

Repository topology is declared once in `[project].repo_topology` (see above).
The legacy `recipes.worktree-flow.config.repo_topology` key is still read for
one migration window and is never written by new flows.

For config fields that define an `enum`, sync validates that the manifest value
is one of the allowed entries before materializing the recipe.

### `[[bindings]]`

Explicitly binds a capability to one recipe when multiple enabled recipes could
provide it.

```toml
[[bindings]]
capability = "tracker"
recipe = "tracker-flow"
```

If exactly one enabled recipe declares a capability and no explicit binding is
present, sync auto-binds it. If multiple enabled recipes declare the same
capability and no binding is present, sync warns and leaves it unbound.

## Example manifest

```toml
[project]
name = "my-project"

[agents]
enabled = ["claude", "cursor", "opencode"]

[[deps]]
id = "code-review"
source = "https://github.com/example/skills"
version = "1.0.0"

[mcp.openmemory]
command = "npx"
args = ["-y", "@openmemory/mcp"]
env = ["OPENMEMORY_API_KEY"]

[recipes.tracker-flow]
enabled = true

[recipes.tracker-flow.config]
provider = "trello"
board_id = "abc123"

[[bindings]]
capability = "tracker"
recipe = "tracker-flow"
```

### `[brief]`

`[brief]` is where this project extends the generated `AGENTS.md`; the enabled recipes
extend it with their own rules. An entry added in either place reaches the file on the
next `ai-specs sync`, so nobody needs to edit `AGENTS.md`. Structured
values — board ID, integration branch, test command, vault scope — come from
recipe configs; only prose with no structured home goes here.

All keys are optional. Sections are omitted from the rendered brief when the
corresponding key is absent **and** no enabled recipe contributes fragments for
that section.

**`intro` and `purpose` are project-only.** They are always written here and are
never contributed by recipes.

**Contributable sections** (`runtime_flow`, `context_sources`, `conflict_policy`,
`workflow_rules`, `useful_commands`) can be populated entirely by recipe fragments.
A manifest with only `intro` and `purpose` in `[brief]` is fully valid when enabled
recipes supply the behavioral prose. The project `[brief]` entries for these sections
are **appended after** recipe fragments (exact-string duplicates are silently discarded).

Minimal `[brief]` for a project that relies on recipe fragments for behavioral sections:

```toml
[brief]
intro = """
Canonical runtime context for agents: project identity, MCPs,
context sources, safety rules, and workflow conventions.
"""
purpose = "per-project AI harness for configuration, MCPs, recipes, memory, and tracker integration."
# Contributable sections (runtime_flow, context_sources, etc.) are supplied
# by enabled recipes. Add entries here only for project-specific additions.
# Use <section>_mode = "replace" to suppress recipe fragments for a section.
```

Full example with project-specific additions:

```toml
[brief]
intro = """
Canonical runtime context for agents: project identity, MCPs,
context sources, safety rules, and workflow conventions.
"""
purpose = "per-project AI harness for configuration, MCPs, recipes, memory, and tracker integration."
runtime_flow = [
  "A session works on one explicit user request or Trello card.",
]
context_sources = [
  "Trello is the source of truth for work state and dependencies.",
  "Vault is the canonical note-taker for decisions and handoffs.",
]
conflict_policy = [
  "Current explicit human instruction controls immediate scope unless it conflicts with safety or secrets.",
  "Proposed agent plans are lowest authority until accepted and recorded in Trello, Vault, docs, or code.",
]
workflow_rules = [
  "Do not merge or push to the integration branch without explicit human instruction.",
  # The protected-branch worktree requirement is contributed by the
  # worktree-flow recipe and is config-aware via
  # [recipes.worktree-flow.config].gate_mode (`always` / `ask` / `off`).
]
useful_commands = [
  "Inspect the active Trello card before resuming work.",
]
```

#### `<section>_mode` — append vs. replace

By default (`"append"`), recipe fragments for a section appear first, and project
`[brief]` entries for that same section are appended after (with exact-string dedup).

Set `<section>_mode = "replace"` to suppress all recipe-contributed fragments for
that section and use only the project's own entries:

```toml
[brief]
# Suppress recipe fragments for workflow_rules; only local entries appear.
workflow_rules_mode = "replace"
workflow_rules = [
  "Follow project-specific deployment checklist before merging.",
  "All PRs must be reviewed by two team members.",
]
```

Replace mode for one section does not affect other sections — each section's mode
is independent. Any `_mode` value other than `"append"` or `"replace"` is a
validation error at render time.

#### Key contract and unknown keys

`[brief]` is a closed, typed contract. These are the only keys the brief reads:

| Key | Type | Notes |
|-----|------|-------|
| `intro` | string | Project-only blockquote at the top of the brief. |
| `purpose` | string | Project-only; shown in `## Project`. |
| `render` | boolean | `false` opts out of the managed `AGENTS.md` (see below). |
| `runtime_flow` | list | Contributable section. |
| `context_sources` | list | Contributable section. |
| `conflict_policy` | list | Contributable section. |
| `workflow_rules` | list | Contributable section. |
| `useful_commands` | list | Contributable section. |
| `<section>_mode` | `"append"` \| `"replace"` | Only for the five list sections above. |
| `mcp_descriptions` | table of strings | See [`[brief.mcp_descriptions]`](#briefmcp_descriptions). |

Custom sections are not supported: the brief's section set is fixed. Anything
outside the contract is still ignored by the renderer, but it is no longer ignored
in silence. `ai-specs sync` prints one warning per key on stderr and
`ai-specs doctor` reports one `WARN brief-keys` line per key; neither changes the
exit code, so an existing project keeps syncing while it migrates:

| Manifest | Diagnostic |
|----------|------------|
| `language = "es"` | `[brief].language: unknown key (ignored); valid keys: intro, purpose, render, runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions, <section>_mode` |
| `glossary_mode = "append"` | `[brief].glossary_mode: unknown key (ignored); valid keys: …` |
| `workflow_rule = ["…"]` or `[brief.glossary]` | `[brief].workflow_rule: custom brief sections are not supported (ignored); valid sections: runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions` |
| `runtime_flow = "one line"` | `[brief].runtime_flow must be a list; got str (ignored)` |
| `mcp_descriptions = ["…"]` | `[brief].mcp_descriptions must be a table; got list (ignored)` |
| `intro = ["…"]` | `[brief].intro must be a string; got list` |

To migrate, rename a misspelled key to its contract name, move a would-be custom
section's lines into the closest contract section (usually `workflow_rules`), or
delete the key. A non-boolean `render` and an invalid `_mode` value keep their own
diagnostics described in this section.

### `[brief.mcp_descriptions]`

Keyed by MCP server name. Each value is the description shown for that server's
entry in the `## Runtime MCPs` section of the generated brief.

**Override-fills-gap rule:** A project entry for a server **overrides** any
recipe-provided default for that server. When the project has no entry for a server
but an enabled recipe declares one via `[provides.brief].mcp_descriptions`, the
recipe value fills the gap automatically. No project entry is required.

```toml
[brief.mcp_descriptions]
trello = "project tracking through the Roadmap board."
engram = "operational/session memory (global MCP)."
```

Project entries listed here take precedence over any value contributed by a recipe
for the same server name. Servers not covered by the project fall back to the
recipe-declared description, if any.

For example, if a `tracker-flow` recipe declares a default description for
the `trello` server, and the project manifest also declares `[brief.mcp_descriptions].trello`,
the project value wins. If the project has no `trello` entry, the recipe default is used.

#### Migration note for existing projects with a full hand-written `[brief]`

If your project was set up before this feature and `[brief]` contains a complete set
of behavioral sections (runtime_flow, context_sources, etc.), you may see **duplicate
bullets** once recipes start contributing `[provides.brief]` fragments — recipe
fragments appear first, and identical manifest entries are deduplicated by exact-string
match, but near-identical entries may both appear.

**Cleanup options:**

1. **Remove duplicate entries from `[brief]`** — if the recipe fragment covers the same
   content as your existing bullet, delete the manifest entry.

2. **Use `<section>_mode = "replace"`** — add `workflow_rules_mode = "replace"` (or the
   relevant section key) to keep your existing manifest entries and suppress recipe
   contributions for that section entirely.

3. **Use `[brief] render = false`** — manifest-level opt-out; sync/init/subrepos skip
   managed `AGENTS.md` generation entirely. Preferred when the project curates the brief
   in version control and does not want recipe fragments merged on each sync.

4. **Use `ai-specs sync --adopt-brief`** — explicit one-time handoff when an existing
   `AGENTS.md` should become managed. It stops, and shows them, while the file has lines
   that are not in `[brief]` or in a recipe (`ai-specs brief check` lists them too), because
   the next sync regenerates the file. See
   [runtime-brief-ownership.md](ai/runtime-brief-ownership.md).

5. **Use the `<!-- ai-specs:runtime-brief -->` marker** — permanent file-level opt-out when
   `render` is not `false`. If the marker is present, `ai-specs sync`, `init`, and
   `sync-agent` preserve that file regardless of its lock state. When `render = false`,
   the marker is redundant because the renderer is not invoked.

A pre-existing `AGENTS.md` without a baseline is never adopted from its shape or headings:
only an exact byte match with the would-be output is adopted silently. A divergent file is
preserved and the command reports both remedies. `ai-specs doctor` reports the ownership
state and the same guidance. `CLAUDE.md` is a relative symlink to `AGENTS.md`; its helper
refuses to replace a regular file, so this ownership policy applies to `AGENTS.md`, not
`CLAUDE.md`.

Subrepos inherit the root manifest's `[brief].render` policy — there is no per-subrepo
override in V1.

## Out of scope

Out of scope for this V1 contract (explicitly deferred to future changes):

- precedence / merge policy beyond the currently implemented runtime behavior

## See also

- [`templates/ai-specs.toml.tmpl`](../templates/ai-specs.toml.tmpl)
- [`docs/recipe-schema.md`](recipe-schema.md)

## Environment variables (harness env)

Enabled recipes (`[[provides.mcp]]`) and your own `[mcp.*]` entries may reference
variables (e.g. `OPENPROJECT_OAUTH_CLIENT_ID = "$OPENPROJECT_OAUTH_CLIENT_ID"`).
Interactive configure / init / `recipe add` collect the values recipes need:

```bash
ai-specs configure-recipes
# or accept the offer after `ai-specs init` / hub "Configure recipes"
```

On a terminal, `ai-specs recipe add <id>` walks a recipe whose config has a
branch key (a key named by a `[[deps.cli]].when_config`, a
`[[provides.mcp]].when_config` or a field's `required_when`, such as the
`provider` of `vcs-flow` and `tracker-flow`) as a tree:

1. `Configure now?`, then the branch key (`provider`).
2. The CLI deps of that provider: a missing one is offered as
   `Install <binary> now?` (for example `gh` for GitHub); declining the gate
   prints `Skipped <id> (CLI deps not ready)` and writes nothing.
3. The remaining fields of that provider only (`board_id` and the list fields
   are asked for `trello`, `team_key` for `linear`, `project` for `jinna`). A
   field the provider requires is asked as `required` and refuses an empty answer.
4. When the provider has an MCP with env vars: `Configure the <id> MCP now?`,
   and on yes the env offer above. An MCP without env vars is reported as
   `✓ MCP <id> needs no environment variables; the next sync renders it`.

Off a terminal (CI, pipes) `recipe add` prompts nothing and prints the same
`Next steps:` block as before; use `ai-specs recipe configure <id> --set k=v`
for explicit values. `recipe add` writes the default provider's initial values
(`board_id = ""` for trello); after switching the provider, `sync` ignores the
fields that belong to another provider, so the leftover `board_id` needs no edit.

### Precedence

A value comes from the first of these that has it:

1. the process environment;
2. `ai-specs.env` at the project root (in a linked worktree, the worktree's file,
   then the primary checkout's);
3. the global store, `ai-specs credentials set <NAME>`.

No shell hook is needed: the values are read when the server starts.

| Path | Role |
|------|------|
| `ai-specs.env` | Harness MCP values at project root (gitignored). Written by the wizard. |
| `ai-specs.env.example` | Committed template (safe to regenerate; backed up to `ai-specs.env.example.bak`). |
| Project-root `.env` | Application-owned, **never** written or read by ai-specs. |

### What the agent configs contain

An MCP entry that references variables, or has an OAuth client, is written into
every agent's config as a stdio server that ai-specs starts:

```
<path to ai-specs> mcp run <name> --root <project>
```

At start, `mcp run` reads the entry from the manifest and the enabled recipes,
resolves the references, and then runs the command or connects to the HTTP server.
The generated files name the server and the project, never a value. Restart the
agent after changing a value. The path is the `ai-specs` on the `PATH`, or
`<AI_SPECS_HOME>/bin/ai-specs` when sync runs without it, as in a Git hook.

For an HTTP server with an OAuth client (`jinna`), log in once:

```bash
ai-specs mcp login <name>    # ai-specs mcp logout <name> forgets it
```

The OAuth redirect URI is `http://localhost:8787/callback` unless the entry sets
`oauth.redirect_uri`. `ai-specs doctor` reports missing values and missing logins.

Two kinds of entry are **not** launched. They are written in the agent's own
reference syntax, work only when the agent already has the variables, and
`sync` says so:

- a variable whose name says it is a secret (it contains `TOKEN`, `SECRET`,
  `PASSWORD`, `API_KEY` or `APIKEY`, has a word such as `PAT`, `PASS`, `PWD`,
  `CREDENTIALS` or `JWT`, or ends in `_KEY`; `PWD` and identifiers such as
  `JIRA_PROJECT_KEY` or `PUBLIC_KEY` do not count) in `command` or `args`, because a
  command line is visible to every process; move it to `env`;
- `type = "sse"`; use the server's Streamable HTTP address (`type = "http"`).

Antigravity omits these entries when they reference variables or use SSE.

Names do not always tell, so `mcp run` also looks at the value: it does not start a
server when a variable in its command line holds a URL with a password, a
`password=` or `api_key=` setting, or a well-known token (`ghp_…`, `glpat-…`,
`sk-…`), and it names the variable. A secret with another name and another shape is
not recognised: pass secrets in `env`.

References in an entry are `$VAR`, `${VAR}` and `${VAR:-default}`; ai-specs resolves
them, not a shell. In `env`, and inside a longer argument, only the braced forms
count. The text of a `sh -c` (or `bash -lc`, `zsh -c`…) is the exception: it is passed
as written, the shell expands it, and the variables reach it through the
environment. What the script then puts in the command line of another program is up
to the script.

When the agent has only the system `PATH`, as when opened from the Dock, `PATH` is the
one of your login shell. To extend it, `env = { PATH = "/opt/x:$PATH" }` works with or
without braces; it is the only bare name that counts inside a longer `env` value.

### Existing `.envrc` files

ai-specs no longer needs direnv and does not create or edit `.envrc`. An old
`# managed-by: ai-specs` block also loads the application's `.env` into your
shell: keep it if you use that, otherwise delete the block. The one exception:
bootstrapping a linked worktree outside the primary checkout copies the block
into the worktree's gitignored `.envrc` when the primary one has it.

Legacy `ai-specs/.envrc` (export lines) and nested `ai-specs/.env` migrate into
root `ai-specs.env` on the next configure pass. `ai-specs/.env.example` and
`ai-specs/.envrc.example` are deprecation stubs pointing at `ai-specs.env.example`.

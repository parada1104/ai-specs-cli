# runtime-brief-rendering Specification

## Purpose

Define how the native renderer (`internal/sync/agentsrender.go`) composes a rich `AGENTS.md` runtime brief from `[project]`,
`[agents]`, a `[brief]` table, and structured fields supplied via `--resolved-config` JSON.
This spec covers the new capability introduced by Option C-2.

## Non-Goals

- Removing the `--preserve-if-runtime-brief` escape hatch (it remains permanent).
- A skill index or auto-invoke table in AGENTS.md (none is rendered; skills reach agents through the skills fan-out).

---
## Requirements

### Requirement: Brief sections rendered from [brief] table

The brief renderer (`internal/sync/agentsrender.go`) MUST emit a title line followed by
these sections in this fixed order: intro (blockquote), project, mcp, runtime_flow,
tracker, context_sources, conflict_policy, workflow_rules, useful_commands. The title
is `# <[project].name> Runtime Brief`, or `# AGENTS.md - Runtime context` when
`[project].name` is absent. The `project` and `useful_commands` sections are always
emitted; every other section MUST be silently omitted when it has no content. String-array
values MUST be rendered as bullet lists.

#### Scenario: All prose sections present

- GIVEN an `ai-specs.toml` with a `[brief]` table containing `intro`, `runtime_flow`, `context_sources`, `conflict_policy`, and `workflow_rules` keys
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain each section heading and its content
- AND the sections MUST appear in the fixed order defined above

#### Scenario: Partial [brief] table

- GIVEN an `ai-specs.toml` with a `[brief]` table that contains only `workflow_rules`
- AND no enabled recipe contributes brief fragments
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain the `## Workflow Rules` section
- AND sections for absent keys (intro, runtime_flow, context_sources, conflict_policy) MUST NOT appear in the output

#### Scenario: String-array value rendered as bullets

- GIVEN `[brief].workflow_rules` is a TOML array of strings `["Rule A", "Rule B"]`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `- Rule A` and `- Rule B` as bullet items

### Requirement: Structured fields resolved from --resolved-config

The brief renderer MUST accept a `--resolved-config <path>` input
(`RenderAgentsOptions.ResolvedConfigPath`) whose value is a JSON file. When supplied, the
renderer MUST read `bindings`, `recipes` and `enabled` from it and emit: the project name
(`[project].name`), the enabled runtimes (`[agents].enabled`), the integration branch (the
bound `worktree-isolation` recipe's `integration_branch`, else `worktree-flow`'s, else
`vcs-flow`'s `base_branch`), the repo topology (when it is declared or `worktree-flow`
is enabled), the vault scope (the bound `canonical-store` recipe's `vault_scope`), the
tracker identifier of the bound `tracker` recipe (its `board_id` for provider `trello`, its `team_key` for provider `linear`; none for `jinna`), the VCS provider bullet, and the
configured MCP servers. The test commands are not read from `--resolved-config`; they render
from `[project]` (see the Useful Commands requirement and `project-test-command`).

#### Scenario: board_id needle present

- GIVEN `bindings.tracker` is `tracker-flow`
- AND the resolved config has `recipes.tracker-flow.provider = "trello"` and `recipes.tracker-flow.board_id = "abc123"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `abc123`

#### Scenario: integration_branch needle present

- GIVEN the resolved config has `recipes.worktree-flow.integration_branch = "development"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain the string `development`

#### Scenario: test command not taken from the resolved config

- GIVEN the resolved config has `recipes.tdd-flow.test_command = "./tests/run.sh"`
- AND `ai-specs.toml` declares `[project].test_command = "./custom.sh"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `./custom.sh`
- AND the output MUST NOT contain `./tests/run.sh`

#### Scenario: vault_scope needle present

- GIVEN `bindings.canonical-store` is `vault-canonical-store`
- AND the resolved config has `recipes.vault-canonical-store.vault_scope = "nnodes/proyectos/ai-specs"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `nnodes/proyectos/ai-specs`

#### Scenario: --resolved-config absent

- GIVEN the brief renderer is run without `--resolved-config`
- WHEN the renderer runs
- THEN it MUST render successfully using only `[project]`, `[agents]`, `[brief]`, and `[mcp.*]`
- AND structured-field sections that require resolved config MUST be omitted

### Requirement: Capability-binding lookup names the provider recipe

The renderer MUST use the `bindings` map (`capability_id → recipe_id`) from `--resolved-config`
to select which recipe's resolved config supplies the `tracker` board id or team key, the `canonical-store`
vault scope and the `vcs-pr-flow` label and base branch. It MUST NOT hardcode a vendor recipe id
for those lookups. The Trello Tracking section MUST be omitted when no `tracker` is bound or the
bound recipe has no `board_id`, and the Linear Tracking section when the bound recipe has no `team_key`. Provider `jinna` renders neither section.

#### Scenario: Tracker capability selects the board

- GIVEN `bindings.tracker` is `other-tracker`
- AND the resolved config has `recipes.other-tracker.board_id = "xyz"` and `recipes.tracker-flow.board_id = "abc"`
- WHEN the brief is rendered
- THEN the `## Trello Tracking` section MUST contain ``- **Board**: `xyz` ``
- AND `abc` MUST NOT appear in it

#### Scenario: No tracker binding present

- GIVEN the bindings map does not contain a `tracker` entry
- WHEN the brief is rendered
- THEN the Trello Tracking section MUST be omitted

### Requirement: VCS provider bullet uses binding recipe id

The Runtime Flow VCS supplemental bullet MUST be emitted from the bound `vcs-pr-flow`
recipe id. Only the `vcs-flow` recipe carries a provider: its label is derived from
`recipes.vcs-flow.config.provider` (`github` → GitHub and `gh`, `gitlab` → GitLab and
`glab`, `bitbucket` → Bitbucket and its MCP, never a CLI), with `github` as the declared default. Any
other bound id renders the generic label.

#### Scenario: Provider drives the label
- GIVEN `resolved-config` has `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.provider = "gitlab"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet names GitLab and the `glab` CLI

#### Scenario: Base branch still configurable
- GIVEN `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.base_branch = "main"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet includes `base branch: \`main\``

### Requirement: MCP env secrets redacted

The renderer MUST NOT emit literal secret values from `[mcp.*].env`. Any value that is
a plain string (not a `$VAR` or `${VAR}` reference) MUST be replaced with `***REDACTED***`.
This requirement is inherited from the existing mcp-env-rendering behavior and MUST be
preserved in the enriched renderer.

#### Scenario: Literal secret replaced

- GIVEN an `ai-specs.toml` with `[mcp.vault]` whose `env` contains `{ TOKEN = 'supersecret' }`
- WHEN the brief renderer renders the manifest
- THEN the output MUST NOT contain `supersecret`
- AND MUST contain `***REDACTED***` in its place

### Requirement: Idempotent output

Running `ai-specs sync` twice with the same manifest MUST produce byte-identical `AGENTS.md`
output on both runs when `[brief].render` is not `false`. When `[brief].render = false`,
two consecutive syncs MUST also leave `AGENTS.md` byte-identical (trivially satisfied by
the skip contract).

#### Scenario: Second sync produces no diff

- GIVEN `ai-specs sync` has been run once and `AGENTS.md` exists
- AND `[brief].render` is not `false`
- WHEN `ai-specs sync` is run a second time with no manifest changes
- THEN the resulting `AGENTS.md` MUST be byte-identical to the file from the first run

#### Scenario: Two syncs with render disabled produce no diff

- **GIVEN** `AGENTS.md` exists with manual content
- **AND** `[brief] render = false`
- **WHEN** `ai-specs sync` is run twice with no manifest changes
- **THEN** `AGENTS.md` MUST be byte-identical after both runs

---

### Requirement: --preserve-if-runtime-brief escape hatch preserved

The brief renderer MUST accept `--preserve-if-runtime-brief`
(`RenderAgentsOptions.PreserveIfRuntimeBrief`) and MUST treat it as inert: it neither enables
nor disables preservation. An `AGENTS.md` that contains the marker
`<!-- ai-specs:runtime-brief -->` MUST be preserved unconditionally, with or without the flag,
and the renderer MUST exit with code 0. Every other write decision is governed by provenance
(see "Write decision is governed by provenance").

When `[brief].render = false`, callers MUST NOT invoke the brief renderer at all;
the marker check is irrelevant in that case.

#### Scenario: File with marker left untouched

- GIVEN an existing `AGENTS.md` containing `<!-- ai-specs:runtime-brief -->`
- AND `[brief].render` is not `false`
- WHEN the brief renderer runs, with or without `--preserve-if-runtime-brief`
- THEN `AGENTS.md` MUST NOT be modified
- AND the renderer MUST exit with code 0

#### Scenario: The flag does not change the write decision

- GIVEN an existing `AGENTS.md` without the marker that ai-specs wrote and the user has not edited
- AND the manifest has changed since it was written
- WHEN the brief renderer runs with `--preserve-if-runtime-brief`
- THEN `AGENTS.md` MUST be regenerated, exactly as without the flag

### Requirement: Subrepos receive enriched output

Subrepo `AGENTS.md` files MUST receive the enriched output when the root manifest
has brief rendering enabled (`[brief].render` is not `false`) and a resolved config is
passed. When `[brief].render = false` on the root manifest, `sync-agent` MUST NOT invoke
the brief renderer for subrepo targets but MUST still mirror skills, commands, and gitignore.

`sync-agent` renders subrepo `AGENTS.md` through the same renderer and the same write
decision as the root.

#### Scenario: Subrepo AGENTS.md contains structured fields

- GIVEN a subrepo wired via `sync-agent`
- AND the root `ai-specs.toml` contains `[brief]` and recipe configs with `board_id` and `test_command`
- AND `[brief].render` is not `false`
- WHEN `ai-specs sync` runs for the subrepo
- THEN the subrepo's `AGENTS.md` MUST contain the `board_id` and `test_command` values

#### Scenario: Subrepo render skipped when root render disabled

- **GIVEN** a subrepo wired via `sync-agent`
- **AND** the root manifest declares `[brief] render = false`
- **AND** the subrepo has an existing `AGENTS.md` with known content
- **WHEN** `ai-specs sync` runs for the subrepo
- **THEN** the brief renderer MUST NOT be invoked for the subrepo target
- **AND** the subrepo's `AGENTS.md` MUST be byte-identical to its pre-sync content
- **AND** skills and commands MUST still be mirrored to the subrepo

#### Scenario: Subrepo missing AGENTS.md with render disabled fails clearly

- **GIVEN** a subrepo target with no `AGENTS.md`
- **AND** the root manifest declares `[brief] render = false`
- **WHEN** `sync-agent` runs for the subrepo target
- **THEN** sync MUST fail with an explicit error indicating `AGENTS.md` is missing
- **AND** the error MUST guide the user to create the file manually or enable rendering

### Requirement: init renders a non-empty AGENTS.md immediately

After writing `ai-specs.toml`, `ai-specs init` MUST run recipe materialization (resolved
config only) followed by the brief renderer with `--preserve-if-runtime-brief` to produce a
semantically complete `AGENTS.md` **when `[brief].render` is not `false`**.

When `[brief].render = false`, `ai-specs init` MUST NOT invoke the brief renderer.
If `AGENTS.md` does not exist, init MUST write the one-line placeholder
`# AGENTS.md - Runtime context\n` (the heading line and a single newline) and print a stderr
message indicating render was disabled. If `AGENTS.md` already exists, init MUST leave it unchanged.

`init` MUST report `render AGENTS.md` only when it wrote the file, and `keep` when it left an
existing one in place.

The bare one-line placeholder MUST NOT be the final init output when render is
enabled and the render succeeds.

The rendered brief (when render is enabled) MUST include the behavioral sections that the enabled
recipes and the manifest `[brief]` contribute. No recipe is enabled by default, so a fresh project
renders its project-identity sections and no `## Conflict Policy` section unless a recipe or the
manifest `[brief]` supplies one. The precedence order is never written into `AGENTS.md`
(see `context-precedence`).

#### Scenario: Fresh init produces a non-empty brief

- GIVEN a new project directory with no existing `ai-specs.toml` or `AGENTS.md`
- AND the manifest does NOT set `[brief].render = false`
- WHEN `ai-specs init` completes successfully
- THEN `AGENTS.md` MUST NOT be the one-line placeholder
- AND MUST contain the project-identity sections declared by the manifest `[brief]`
- AND MUST NOT contain a precedence order

#### Scenario: Init with render disabled creates placeholder only

- **GIVEN** a new project directory with no existing `AGENTS.md`
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs init` completes
- **THEN** the brief renderer MUST NOT be invoked
- **AND** `AGENTS.md` MUST exist with content exactly `# AGENTS.md - Runtime context\n`
- **AND** stderr MUST contain a message indicating brief rendering was disabled
- **AND** `ai-specs init` MUST exit with code 0

#### Scenario: Init with render disabled preserves existing AGENTS.md

- **GIVEN** an existing `AGENTS.md` with custom manual content
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs init` runs (including with `--force` for other artifacts)
- **THEN** `AGENTS.md` MUST be byte-identical to its pre-init content
- **AND** the brief renderer MUST NOT be invoked

#### Scenario: Init render failure falls back to placeholder

- GIVEN a new project directory
- AND `[brief].render` is not `false`
- AND the baseline render fails (e.g. recipe materialization exits non-zero)
- WHEN `ai-specs init` runs
- THEN `AGENTS.md` MUST still be created (with at minimum a one-line placeholder)
- AND `ai-specs init` MUST exit with code 0 (render failure is non-fatal)
- AND an error message MUST be printed to stderr indicating the render was skipped

#### Scenario: Baseline brief contains no project-specific tokens

- GIVEN a freshly initialized project with only the default template
- AND `[brief].render` is not `false`
- WHEN `ai-specs init` completes and `AGENTS.md` is inspected
- THEN `AGENTS.md` MUST NOT contain board IDs, vault paths, tracker identifiers,
  or any value that requires a project-specific binding to resolve
- AND all `{config.KEY}` placeholders for unbound keys MUST be absent or verbatim

#### Scenario: Existing hand-written AGENTS.md is reported as kept

- **GIVEN** an existing hand-written `AGENTS.md`
- **WHEN** `ai-specs init` preserves it
- **THEN** stdout MUST contain a `keep` line for `AGENTS.md`
- **AND** MUST NOT say it was rendered

### Requirement: init→sync idempotency

Running `ai-specs sync` after `ai-specs init` on an unmodified manifest MUST
produce a byte-identical `AGENTS.md` when rendering is enabled. When
`[brief].render = false`, subsequent sync MUST also leave `AGENTS.md` unchanged.
The marker contract (an `AGENTS.md` containing `<!-- ai-specs:runtime-brief -->` is always
preserved) MUST be honored at both init-time and sync-time when rendering is enabled.

#### Scenario: Second render after init is byte-stable

- GIVEN `ai-specs init` has completed and `AGENTS.md` exists
- AND the manifest has not been modified
- AND `[brief].render` is not `false`
- WHEN `ai-specs sync` is run
- THEN the resulting `AGENTS.md` MUST be byte-identical to the file written by init

#### Scenario: Sync with render disabled leaves AGENTS.md unchanged

- **GIVEN** `AGENTS.md` exists with known manual content
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** `AGENTS.md` MUST be byte-identical to its pre-sync content
- **AND** the brief renderer MUST NOT be invoked
- **AND** `ai-specs sync` MUST exit with code 0

#### Scenario: User-authored marker prevents re-render

- GIVEN `AGENTS.md` contains the line `<!-- ai-specs:runtime-brief -->`
  (user has opted out of managed rendering)
- AND `[brief].render` is not `false`
- WHEN `ai-specs init` is run again or `ai-specs sync` runs
- THEN `AGENTS.md` MUST NOT be modified
- AND both commands MUST exit with code 0

### Requirement: Fragment deduplication on additional recipe enable

The renderer MUST NOT produce duplicate bullets when additional recipes contribute
fragments to the same sections. Key-based and exact-string deduplication (from the existing
`Fragment deduplication` requirement) applies across all enabled recipes.

#### Scenario: No duplication when second recipe provides same key

- GIVEN a recipe is enabled that contributes `conflict-policy-source-authority` to `## Conflict Policy`
- AND the user enables a second recipe contributing a fragment with the same
  `key = "conflict-policy-source-authority"`
- WHEN the brief renderer renders the manifest
- THEN the `## Conflict Policy` section MUST contain that bullet exactly ONCE
- AND the second recipe's version MUST be silently discarded (first-wins)

### Requirement: [brief].render manifest opt-out disables AGENTS.md writes

The manifest MAY declare `[brief].render` as a boolean. When omitted, the default SHALL
be `true` (rendering enabled — current behavior). When explicitly `false`,
`ai-specs sync`, `ai-specs init`, and subrepo fan-out via `sync-agent` MUST
skip the brief renderer entirely. No merge of manifest `[brief]` prose or recipe
`[provides.brief]` fragments SHALL be written to `AGENTS.md`.

Skills, MCP presets, hooks, and recipe materialization MUST continue to run
normally when `render = false`.

#### Scenario: Sync skips render when render is false

- **GIVEN** a manifest declaring `[brief] render = false`
- **AND** an existing `AGENTS.md` with known manual content
- **AND** enabled recipes declare `[provides.brief]` fragments
- **WHEN** `ai-specs sync` runs
- **THEN** the brief renderer MUST NOT be invoked
- **AND** `AGENTS.md` MUST be byte-identical to its pre-sync content
- **AND** stdout MUST indicate that AGENTS.md rendering was skipped

#### Scenario: Default render true preserves current behavior

- **GIVEN** a manifest with a `[brief]` table that does NOT declare `render`
- **WHEN** `ai-specs sync` runs
- **THEN** the brief renderer MUST be invoked as today
- **AND** the resulting `AGENTS.md` MUST include merged recipe fragments and manifest prose

#### Scenario: Render false does not block other sync artifacts

- **GIVEN** a manifest declaring `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** skills, commands, MCP configs, hooks, and gitignore MUST still be updated
- **AND** only the `AGENTS.md` write step MUST be skipped

### Requirement: Precedence of render flag over marker and per-section modes

When `[brief].render = false`, brief rendering SHALL be fully disabled regardless of:
- the presence of `<!-- ai-specs:runtime-brief -->` in `AGENTS.md`
- manifest `[brief]` prose entries
- enabled recipe `[provides.brief]` fragments
- per-section `<section>_mode` keys

When `[brief].render` is not `false`, the existing precedence applies: the marker
suppresses overwrite; otherwise normal
render with append/replace per section.

#### Scenario: Render false skips even without marker

- **GIVEN** `AGENTS.md` does NOT contain `<!-- ai-specs:runtime-brief -->`
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** `AGENTS.md` MUST NOT be modified
- **AND** the brief renderer MUST NOT be invoked

#### Scenario: Render false with marker present is redundant but valid

- **GIVEN** `AGENTS.md` contains `<!-- ai-specs:runtime-brief -->`
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** `AGENTS.md` MUST NOT be modified
- **AND** sync MUST exit with code 0

#### Scenario: Render true with marker still preserves file

- **GIVEN** `AGENTS.md` contains `<!-- ai-specs:runtime-brief -->`
- **AND** the manifest does NOT declare `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** `AGENTS.md` MUST NOT be modified (marker contract unchanged)

### Requirement: Observability when render is disabled

When brief rendering is skipped due to `[brief].render = false`, the sync or init command MUST
print a user-visible message on stdout under the `AGENTS.md` step
header. Init MUST additionally print guidance on stderr when it writes the
one-line placeholder.

#### Scenario: Sync stdout names skip reason

- **GIVEN** a manifest declaring `[brief] render = false`
- **WHEN** `ai-specs sync` runs
- **THEN** stdout MUST contain a line indicating AGENTS.md rendering was skipped
- **AND** the message MUST reference `brief.render = false` or equivalent clear wording

#### Scenario: Init stderr guides manual brief authoring

- **GIVEN** a new project with `[brief] render = false` and no existing `AGENTS.md`
- **WHEN** `ai-specs init` completes
- **THEN** stderr MUST indicate the user should replace the placeholder with a manual brief

### Requirement: Write decision is governed by provenance

Whether `AGENTS.md` is written SHALL be decided by classifying the target with
the same ownership states used for managed overrides — from disk bytes, the
recorded baseline, and the bytes that would be written — never by the presence
of a marker alone.

The decision SHALL live inside the renderer, so that every entry point reaches
an identical result for identical inputs.

#### Scenario: a pre-existing hand-written brief survives
- **GIVEN** a repository with an `AGENTS.md` that ai-specs has never written,
  and no runtime-brief marker
- **WHEN** `ai-specs init`, `ai-specs sync`, or `ai-specs sync-agent` runs
- **THEN** the file is left byte-for-byte unchanged
- **AND** the command reports that it was left alone and why

#### Scenario: an edited generated brief survives
- **GIVEN** a brief ai-specs wrote, which the user has since edited
- **WHEN** any of the three commands runs
- **THEN** the file is left unchanged and the command says so

#### Scenario: an untouched generated brief still updates
- **GIVEN** a brief ai-specs wrote and the user has not edited
- **WHEN** the manifest changes and sync runs
- **THEN** the brief is regenerated with no prompt and no extra output
- **AND** the new bytes are recorded as the baseline

#### Scenario: a missing brief is created
- **WHEN** no `AGENTS.md` exists
- **THEN** it is rendered and its bytes recorded

#### Scenario: every entry point agrees
- **GIVEN** identical disk, lock, and manifest state
- **WHEN** the decision is computed for `init`, `sync`, and `sync-agent`
- **THEN** all three produce the same outcome

### Requirement: Adoption is proven or user-initiated, never inferred

A target with no recorded baseline SHALL be adopted automatically **only** when
its bytes exactly equal the bytes that would be written. In every other case it
SHALL be preserved.

Adoption SHALL otherwise require an explicit user action, and SHALL be refused while
the file has a line that the generated brief lacks. A heading counts as a line, by its
text; only a title that opens the file and just names the project or the file does not. Rules, fences and table borders do not
count, except inside a code block, where every line counts.

#### Scenario: an up-to-date brief adopts silently
- **GIVEN** no baseline, and a brief identical to what would be written
- **WHEN** sync runs
- **THEN** the baseline is recorded and the sync proceeds with no extra output

#### Scenario: a stale brief is preserved, not adopted
- **GIVEN** no baseline, and a brief that differs from what would be written
- **WHEN** sync runs
- **THEN** the file is left unchanged
- **AND** the reported remedy names both adopting it and claiming it permanently

#### Scenario: explicit adoption is honored
- **GIVEN** a brief with no baseline whose every line is in the generated brief
- **WHEN** the user runs sync with the adopt option
- **THEN** the current bytes become the baseline
- **AND** subsequent syncs treat it as a managed brief

#### Scenario: an adoption that would lose a line is refused
- **GIVEN** a brief with a line that neither `ai-specs.toml` nor an enabled recipe contributes
- **WHEN** the user runs sync with the adopt option
- **THEN** sync exits non-zero before its first write and lists that line
- **AND** the file, the lock and every later sync keep the line

#### Scenario: a rule written as a heading is a line
- **GIVEN** a brief with `## Never deploy on Fridays` that the generated brief lacks
- **WHEN** the user runs sync with the adopt option
- **THEN** sync refuses and lists that heading
- **AND** a plain sync keeps the file, also when 1.0.1 had already adopted it

#### Scenario: a comment inside a code block is a line
- **GIVEN** a brief with `# never against production` inside a fenced code block
- **WHEN** the user runs sync with the adopt option
- **THEN** sync refuses and lists that comment

### Requirement: A skipped write is always reported

A decision not to write SHALL print the detected state and the available
remedies. It SHALL NOT be silent. A file claimed with the runtime-brief marker SHALL be
reported in one line, with no remedy to choose.

#### Scenario: the message names both exits
- **WHEN** a write is skipped because the brief is not ours
- **THEN** the output names how to hand management to ai-specs
- **AND** names how to keep the file permanently user-owned
- **AND** says that the user decides, and that the user runs the adoption

### Requirement: Ownership is reported by doctor

`ai-specs doctor` SHALL report the runtime brief's ownership state.

#### Scenario: an unadopted brief is discoverable
- **GIVEN** a project whose brief is preserved for lack of a baseline
- **WHEN** `ai-specs doctor` runs
- **THEN** the state is reported with the same remedy

### Requirement: Undetermined ownership never writes

The target SHALL be preserved when classification cannot be completed — an
unreadable lock, an unreadable target.

#### Scenario: an unreadable lock preserves the brief
- **GIVEN** a lock file that cannot be parsed
- **WHEN** sync runs
- **THEN** `AGENTS.md` is not written
- **AND** the command does not fail with a traceback

---

### Requirement: Recipe fragments merged into brief sections

When enabled recipes declare `[provides.brief]` fragments, the brief renderer MUST collect,
deduplicate, and merge those fragments into the corresponding prose sections of the rendered
brief. Recipe fragments are emitted BEFORE manifest `[brief]` additions for each section
(APPEND default).

#### Scenario: Recipe fragments populate an empty manifest section

- **GIVEN** a manifest `[brief]` that does not declare `workflow_rules`
- **AND** the enabled recipe `worktree-flow` declares `[provides.brief].workflow_rules = ["Create a dedicated worktree...", "Do not push to \`{config.integration_branch}\` without a PR."]`
- **AND** the recipe config contains `integration_branch = "development"`
- **WHEN** the brief renderer renders the manifest
- **THEN** the output MUST contain a `## Workflow Rules` section
- **AND** it MUST contain `- Create a dedicated worktree...` and `- Do not push to \`development\` without a PR.`
- **AND** NO manifest-authored bullets MUST appear in that section (empty manifest [brief].workflow_rules)

#### Scenario: Recipe fragments prepended before manifest additions (APPEND default)

- **GIVEN** the enabled recipe `worktree-flow` contributes one `workflow_rules` fragment `"Recipe rule."`
- **AND** the manifest `[brief].workflow_rules = ["Manifest rule."]`
- **WHEN** the brief renderer renders the manifest
- **THEN** the rendered `## Workflow Rules` MUST list `- Recipe rule.` BEFORE `- Manifest rule.`

#### Scenario: Recipe without [provides.brief] produces no fragments

- **GIVEN** an enabled recipe whose `recipe.toml` contains no `[provides.brief]` table
- **WHEN** the brief renderer renders the manifest
- **THEN** the renderer MUST NOT fail
- **AND** the output MUST be identical to rendering without that recipe's fragments

### Requirement: Merge order follows manifest enabled declaration order

Fragment collection MUST iterate recipes in the order they appear in the manifest `enabled`
list (as recorded in `resolved-config.json`). This order is deterministic and controlled by
the project author.

#### Scenario: Two recipes, fragments ordered by enabled declaration

- **GIVEN** the manifest `enabled` list is `["worktree-flow", "tdd-flow"]`
- **AND** `worktree-flow` contributes fragment `"WF rule."` to `workflow_rules`
- **AND** `tdd-flow` contributes fragment `"TDD rule."` to `workflow_rules`
- **WHEN** the brief renderer renders the manifest
- **THEN** the rendered `## Workflow Rules` MUST list `- WF rule.` BEFORE `- TDD rule.`

#### Scenario: Reordering enabled list changes fragment order

- **GIVEN** the manifest `enabled` list is `["tdd-flow", "worktree-flow"]` (reversed)
- **AND** both recipes contribute fragments as above
- **WHEN** the brief renderer renders the manifest
- **THEN** `- TDD rule.` MUST appear BEFORE `- WF rule.`

### Requirement: Fragment deduplication

During collection, the renderer MUST deduplicate fragments across all enabled recipes using
two deduplication strategies applied in order:

1. **Key-based deduplication**: if a fragment carries a non-None `key`, and a fragment with
   the same `key` was already collected for that section, the later fragment MUST be
   silently discarded. First occurrence wins.
2. **Exact-string deduplication**: if two fragments have the same `text` (after key-based
   dedup), the later one MUST be silently discarded. First occurrence wins.

Manifest `[brief]` additions participate in exact-string deduplication against the already-
collected recipe fragments but are NOT subject to key-based deduplication.

#### Scenario: Key-based dedup — second occurrence silently discarded

- **GIVEN** recipe A contributes `{key: "trello-sot", text: "Trello is the source of truth."}` to `context_sources`
- **AND** recipe B (listed after A in enabled) also contributes `{key: "trello-sot", text: "Trello: source of truth — updated wording."}` to `context_sources`
- **WHEN** the brief renderer renders the manifest
- **THEN** only `"Trello is the source of truth."` MUST appear in `## Context Sources`
- **AND** `"Trello: source of truth — updated wording."` MUST NOT appear

#### Scenario: Exact-string dedup — duplicate text from two recipes discarded

- **GIVEN** recipe A contributes `{key: None, text: "Run tests before committing."}` to `workflow_rules`
- **AND** recipe B contributes `{key: None, text: "Run tests before committing."}` to `workflow_rules`
- **WHEN** the brief renderer renders the manifest
- **THEN** `"Run tests before committing."` MUST appear exactly ONCE in `## Workflow Rules`

#### Scenario: Exact-string dedup — manifest addition not repeated

- **GIVEN** recipe A contributes fragment `"Create a worktree."` to `workflow_rules`
- **AND** the manifest `[brief].workflow_rules` also contains `"Create a worktree."`
- **WHEN** the brief renderer renders the manifest
- **THEN** `"Create a worktree."` MUST appear exactly ONCE in `## Workflow Rules`

### Requirement: APPEND default and REPLACE opt-in per section

By default (APPEND mode), each section's rendered content SHALL consist of: collected
recipe fragments (after deduplication) followed by any manifest `[brief]` additions for
that section.

A project author MAY suppress all recipe fragments for a specific section by setting
`<section>_mode = "replace"` as a sibling key in the manifest `[brief]` table. In REPLACE
mode, only the manifest-authored bullets for that section are rendered; recipe fragments
for that section are silently suppressed.

#### Scenario: REPLACE mode suppresses recipe fragments for one section

- **GIVEN** recipe `worktree-flow` contributes fragments to `workflow_rules`
- **AND** the manifest `[brief]` declares `workflow_rules_mode = "replace"`
- **AND** the manifest `[brief].workflow_rules = ["Only this rule."]`
- **WHEN** the brief renderer renders the manifest
- **THEN** `## Workflow Rules` MUST contain ONLY `"Only this rule."`
- **AND** ALL recipe-contributed `workflow_rules` fragments MUST NOT appear

#### Scenario: REPLACE mode for one section does not affect other sections

- **GIVEN** the manifest declares `workflow_rules_mode = "replace"`
- **AND** recipe `worktree-flow` also contributes fragments to `runtime_flow`
- **WHEN** the brief renderer renders the manifest
- **THEN** `## Runtime Flow` MUST still contain the recipe-contributed fragments (APPEND default for `runtime_flow`)

#### Scenario: Default APPEND mode when no _mode key present

- **GIVEN** the manifest `[brief]` has no `workflow_rules_mode` key
- **AND** a recipe contributes fragments to `workflow_rules`
- **AND** the manifest `[brief].workflow_rules = ["Extra rule."]`
- **WHEN** the brief renderer renders the manifest
- **THEN** recipe fragments MUST appear BEFORE `"Extra rule."` in `## Workflow Rules`

### Requirement: {config.KEY} substitution in fragment text

When rendering a recipe fragment, the brief renderer MUST apply `{config.KEY}` substitution
using the recipe's merged config namespace. Substitution is best-effort: missing keys MUST
leave the placeholder verbatim without error. Manifest `[brief]` prose (including additions
to contributable sections) is NEVER substituted.

#### Scenario: {config.KEY} resolved in recipe fragment

- **GIVEN** recipe `worktree-flow` contributes `"Do not push to \`{config.integration_branch}\` without a PR."` to `workflow_rules`
- **AND** the recipe's merged config has `integration_branch = "main"`
- **WHEN** the brief renderer renders the manifest
- **THEN** the rendered bullet MUST be `"Do not push to \`main\` without a PR."`

#### Scenario: Missing config key leaves placeholder verbatim

- **GIVEN** a fragment text `"Run {config.test_command} first."`
- **AND** `test_command` is NOT in the recipe's merged config
- **WHEN** the brief renderer renders the fragment
- **THEN** the rendered text MUST be `"Run {config.test_command} first."` (unchanged)
- **AND** the render MUST NOT raise an exception

#### Scenario: {{ and }} escape to literal braces in fragments

- **GIVEN** a fragment text `"Use {{config.KEY}} to reference config."`
- **WHEN** the brief renderer renders the fragment
- **THEN** the rendered text MUST be `"Use {config.KEY} to reference config."`

#### Scenario: Manifest [brief] additions not substituted

- **GIVEN** the manifest `[brief].workflow_rules = ["Check {config.test_command}"]`
- **WHEN** the brief renderer renders the manifest
- **THEN** the rendered bullet MUST be `"Check {config.test_command}"` (verbatim, not substituted)

### Requirement: mcp_descriptions override-fills-gap rule in renderer

When rendering the MCP section, the renderer MUST apply the override-fills-gap rule for
`mcp_descriptions`:
- For each MCP server name, if `[brief].mcp_descriptions.<server>` is present in the
  manifest, that value is used (project override takes precedence).
- If the manifest has no entry for that server, the renderer MUST check collected recipe
  `mcp_descriptions` fragments and use the first non-empty value found (fills gap).
- If neither the manifest nor any recipe supplies a description for a server, the server
  is rendered without a description (existing behavior preserved).

#### Scenario: Project mcp_descriptions override wins

- **GIVEN** recipe A declares `mcp_descriptions.trello = "Recipe default."`
- **AND** the project manifest `[brief].mcp_descriptions.trello = "Project override."`
- **WHEN** the brief renderer renders the MCP section
- **THEN** the trello server entry MUST use `"Project override."`
- **AND** `"Recipe default."` MUST NOT appear

#### Scenario: Recipe fills mcp_descriptions when project has no entry

- **GIVEN** recipe A declares `mcp_descriptions.trello = "Recipe default."`
- **AND** the manifest `[brief]` does NOT contain `mcp_descriptions.trello`
- **WHEN** the brief renderer renders the MCP section
- **THEN** the trello server entry MUST use `"Recipe default."`

#### Scenario: No mcp_descriptions anywhere renders server without description

- **GIVEN** an MCP server `vault` is configured in `[mcp.vault]`
- **AND** neither the manifest `[brief].mcp_descriptions.vault` nor any recipe provides a description for `vault`
- **WHEN** the brief renderer renders the MCP section
- **THEN** the vault server entry MUST still appear in the output (no crash or omission)
- **AND** no description line MUST be rendered for it

### Requirement: brief_fragments included in resolved-config.json per recipe

Recipe materialization MUST include a `brief_fragments` field in the `resolved-config.json`
entry for each recipe that declares `[provides.brief]`. Recipes without `[provides.brief]`
MUST have either an absent `brief_fragments` key or an empty map — not a parse error.

The shape of `brief_fragments` in `resolved-config.json` SHALL be:
`{section_name: [{key: str|null, text: str}, ...], ...}`

#### Scenario: brief_fragments included for recipe with [provides.brief]

- **GIVEN** recipe `worktree-flow` declares `[provides.brief].workflow_rules = ["Create a worktree."]`
- **WHEN** recipe materialization builds `resolved-config.json`
- **THEN** the `worktree-flow` entry MUST contain `brief_fragments.workflow_rules`
- **AND** the array MUST contain `{key: null, text: "Create a worktree."}`

#### Scenario: brief_fragments absent for recipe without [provides.brief]

- **GIVEN** an enabled recipe whose `recipe.toml` has no `[provides.brief]`
- **WHEN** recipe materialization builds `resolved-config.json`
- **THEN** the recipe's entry in `resolved-config.json` MUST NOT raise an error
- **AND** the renderer MUST handle the missing `brief_fragments` field gracefully

### Requirement: Backward compatibility — existing behaviors preserved

The following behaviors from the existing `runtime-brief-rendering` spec MUST be preserved
unchanged after this change:

- The `<!-- ai-specs:runtime-brief -->` marker still suppresses regeneration.
- MCP secrets are still redacted (literal values replaced with `***REDACTED***`).
- `--preserve-if-runtime-brief` is still accepted and inert; the marker still always preserves.
- Structured fields from `--resolved-config` are still emitted.
- Output remains idempotent (byte-identical on two consecutive runs with the same manifest).
- Subrepos receive the enriched output (including recipe fragments) when wired via `sync-agent`.

#### Scenario: Manifest with runtime-brief marker not regenerated

- **GIVEN** an `AGENTS.md` containing `<!-- ai-specs:runtime-brief -->`
- **AND** recipes in the manifest now have `[provides.brief]` fragments
- **WHEN** the brief renderer is invoked with `--preserve-if-runtime-brief`
- **THEN** `AGENTS.md` MUST NOT be modified
- **AND** the renderer MUST exit with code 0

#### Scenario: Output with fragments is idempotent

- **GIVEN** recipes with `[provides.brief]` fragments are enabled
- **WHEN** `ai-specs sync` is run twice with no manifest changes
- **THEN** the resulting `AGENTS.md` MUST be byte-identical on both runs

### Requirement: Harness CLI literacy pointer

The always-on Useful Commands bullet for ai-specs operations SHALL read: "For
ai-specs operations (init, sync, recipes, skills, doctor), use the `ai-specs`
skill, or run `ai-specs guide`." A managed `AGENTS.md` SHALL receive it on the
next `sync`.

#### Scenario: Pointer names the skill and the guide

- **WHEN** the brief renderer emits `## Useful Commands`
- **THEN** the bullet names the `ai-specs` skill and `ai-specs guide`
- **AND** it names no `harness-*` skill

### Requirement: Useful Commands render the declared test commands

The `## Useful Commands` section MUST render the commands returned by `testcmd.Resolve` over the
manifest's `[project]` table, in declared order. A root command keeps the labels `- Full validation:`
(when it contains `validate.sh`) or `- Focused tests:`. A subrepo command MUST be labelled with its
scope as `- Tests (<subrepo>): \`<cmd>\``. An invalid declaration MUST render no command line and MUST
NOT fail the render. The rendered brief MUST NOT contain a literal `{config.test_command}` placeholder.

#### Scenario: root and subrepo commands

- GIVEN `[project]` declares `test_command = "./tests/validate.sh"`, `subrepos = ["web"]` and `[project.test_commands] "web" = "npm test"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `- Full validation: \`./tests/validate.sh\`` and `- Tests (web): \`npm test\``

#### Scenario: invalid declaration

- GIVEN `[project.test_commands]` declares a key that is not in `[project].subrepos`
- WHEN the brief renderer renders the manifest
- THEN the `## Useful Commands` heading MUST still be emitted
- AND no test command line MUST be rendered

### Requirement: Default template pre-enables no recipe

The `ai-specs.toml` template (`templates/ai-specs.toml.tmpl`) MUST NOT enable any recipe by
default. The core bundled skills reach a fresh project on `ai-specs sync` without one.

#### Scenario: Fresh template has no recipes table

- GIVEN a freshly written `ai-specs.toml` produced from the default template
- WHEN it is parsed
- THEN it MUST NOT contain a `[recipes]` table or any `[recipes.<id>]` entry

#### Scenario: Template default does not include project-specific values

- GIVEN the default template is applied with only a placeholder `PROJECT_NAME`
- WHEN recipe materialization resolves the config
- THEN the resolved output MUST NOT contain board IDs, vault scopes, tracker URLs,
  or any other project-specific token beyond `PROJECT_NAME`

### Requirement: Tracker section follows the bound provider

The brief renderer MUST choose the tracker section by the bound recipe's `provider` (an unset
provider means `trello`). `trello` renders `## Trello Tracking` with the board when `board_id` is
set. `linear` renders `## Linear Tracking` with the team key when `team_key` is set. `jinna`
renders no tracking section. A section for a provider other than the bound one MUST NOT appear.
Traces S2: "Linear integrado como provider de `tracker-flow`."

#### Scenario: Linear team key renders the Linear section
- GIVEN `bindings.tracker` is `tracker-flow`
- AND the resolved config has `recipes.tracker-flow.provider = "linear"` and `recipes.tracker-flow.team_key = "ROB"`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain ``## Linear Tracking`` with ``- **Team**: `ROB` ``
- AND the output MUST NOT contain `## Trello Tracking`

#### Scenario: Jinna renders no tracking section
- GIVEN `bindings.tracker` is `tracker-flow` and its provider is `jinna`
- WHEN the brief renderer renders the manifest
- THEN neither `## Trello Tracking` nor `## Linear Tracking` MUST appear

Pinned: `TestSectionTrelloRendersTheBoundTrackerProvider` (`internal/sync/agentsrender_test.go`).

### Requirement: Typed [brief] key contract
The system SHALL define the manifest `[brief]` table as a closed contract of typed keys:
`intro` (string), `purpose` (string), `render` (boolean), the list sections `runtime_flow`,
`context_sources`, `conflict_policy`, `workflow_rules` and `useful_commands`, a
`<section>_mode` key for each of those five list sections, and `mcp_descriptions` (table).
The manifest MUST NOT support custom brief sections.

#### Scenario: Every contract key is accepted silently
- **GIVEN** a `[brief]` that uses only contract keys with their declared types
- **WHEN** a user runs `ai-specs sync`
- **THEN** the brief step MUST print no `[brief]` key warning

#### Scenario: The contract sections match the recipe-contributable sections
- **GIVEN** the `[brief]` contract
- **WHEN** its list and table sections are listed in order
- **THEN** they MUST be `runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions`

### Requirement: Unknown [brief] keys warn instead of being ignored in silence
The system SHALL report every `[brief]` key outside the contract, and every list or table
section declared with the wrong type, as one warning per key in document order. The warning
MUST name the key and the valid keys or sections. The renderer MUST still ignore such keys and
the warning MUST NOT change the exit code. A non-boolean `render` and an invalid `_mode` value
keep their existing diagnostics and MUST NOT be repeated.

#### Scenario: Unknown scalar key
- **GIVEN** `[brief]` contains `language = "es"`
- **WHEN** a user runs `ai-specs sync`
- **THEN** stderr MUST contain `  ! <manifest>: [brief].language: unknown key (ignored); valid keys: intro, purpose, render, runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions, <section>_mode`
- **AND** the sync step MUST exit 0

#### Scenario: Would-be custom section
- **GIVEN** `[brief]` contains `workflow_rule = ["typo"]` or a `[brief.glossary]` sub-table
- **WHEN** a user runs `ai-specs sync`
- **THEN** stderr MUST contain `[brief].<key>: custom brief sections are not supported (ignored); valid sections: runtime_flow, context_sources, conflict_policy, workflow_rules, useful_commands, mcp_descriptions`
- **AND** `AGENTS.md` MUST render the contract sections and omit the ignored key's lines

#### Scenario: Mode for an unknown section
- **GIVEN** `[brief]` contains `glossary_mode = "append"`
- **WHEN** the brief keys are validated
- **THEN** the diagnostic MUST be `[brief].glossary_mode: unknown key (ignored); valid keys: …`

#### Scenario: Section declared with the wrong type
- **GIVEN** `[brief]` contains `runtime_flow = "one line"`
- **WHEN** the brief keys are validated
- **THEN** the diagnostic MUST be `[brief].runtime_flow must be a list; got str (ignored)`
- **AND** `mcp_descriptions = ["x"]` MUST yield `[brief].mcp_descriptions must be a table; got list (ignored)`
- **AND** `intro = ["a"]` MUST yield `[brief].intro must be a string; got list`

### Requirement: A hand-written brief adopted by an older version is not replaced

Versions up to 1.0.1 could record a hand-written file as the managed baseline. A matching
baseline SHALL NOT be enough to replace a file that lacks the generated title and has a
line the generated brief lacks: it SHALL be classified as `untracked` and preserved.

#### Scenario: sync after an old adoption
- **GIVEN** a hand-written `AGENTS.md` whose bytes are the recorded baseline
- **WHEN** sync runs
- **THEN** the file is left unchanged and reported as `untracked`

### Requirement: The brief can be checked before it is adopted

`ai-specs brief check` SHALL report, for the root and each declared subrepo, who
maintains `AGENTS.md` and every line that only that file has. It SHALL write nothing, and
SHALL exit 1 when such lines exist.

#### Scenario: lines that only AGENTS.md has
- **GIVEN** a hand-written `AGENTS.md` with a rule that the manifest does not have
- **WHEN** `ai-specs brief check` runs
- **THEN** it prints that rule and exits 1
- **AND** no file changes

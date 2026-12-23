# runtime-hook-distribution Specification

## Purpose

Define how `ai-specs sync` renders recipe-declared `[[provides.hooks]]` into each
enabled harness's native agent-runtime hook format, from a single script the
recipe author writes once.

## Non-Goals

- Sync-time hooks (`[[hooks]]` / `on-sync`) — a separate, unrelated capability.
- Per-harness hand-authored hook code in a recipe (v1 distributes one portable
  script; native code hooks are a future escape hatch).
- Harnesses `ai-specs` does not already target.
- Three-way merge of user-hand-edited hook config beyond the managed block.

## Requirements

### Requirement: Abstract event vocabulary mapped per harness

The product SHALL define a fixed set of abstract event names and a mapping from
each to the native event of every supported harness. The v1 set SHALL be
`pre-tool-use`, `post-tool-use`, `session-start`, and `stop`. The mapping SHALL
be the single source of truth used by every renderer.

#### Scenario: Known event maps to native names
- **GIVEN** a hook with `event = "pre-tool-use"`
- **WHEN** sync renders for an enabled harness that supports it
- **THEN** the rendered wiring SHALL use that harness's native event name (e.g. `PreToolUse` for Claude, `tool.execute.before` for OpenCode)

#### Scenario: Unsupported (event, harness) pair
- **GIVEN** a hook whose `event` has no native mapping for a given enabled harness
- **WHEN** sync renders for that harness
- **THEN** sync SHALL emit a warning naming the recipe, hook id, event, and harness
- **AND** SHALL skip that hook for that harness without emitting broken wiring
- **AND** SHALL continue rendering the hook for the harnesses that do support it

### Requirement: Normalized script contract

A hook script SHALL receive a normalized JSON event on stdin and communicate its
decision through its exit code: `0` allows the action, `2` blocks it (stderr is
surfaced to the agent). Any other exit code SHALL be treated as a non-blocking
error (fail-open). The normalized event SHALL include at least `event` (the
abstract name), `tool_name`, and `tool_input` for tool events.

The verbs that read a write target from `tool_input` (worktree gate, plan-build
gate, tracker gate) SHALL accept `file_path`, `notebook_path` and `filePath`
(OpenCode's `edit` and `write`), in that order of precedence, so a project synced
earlier is covered by upgrading the CLI alone.

They SHALL also grade every file named in `tool_input.patchText` (OpenCode's
`apply_patch` and `patch`): the added, updated and deleted files and the
destination of each move. One refused file SHALL refuse the whole call.

#### Scenario: Script blocks an action
- **GIVEN** a `blocking` hook whose script exits `2` for a given event
- **WHEN** the agent triggers that event in any harness
- **THEN** the action SHALL be blocked and the script's stderr SHALL be surfaced

#### Scenario: Script allows an action
- **GIVEN** a hook whose script exits `0`
- **WHEN** the event fires
- **THEN** the action SHALL proceed

#### Scenario: Script errors fail open
- **GIVEN** a hook whose script exits with a code other than `0` or `2`
- **WHEN** the event fires
- **THEN** the action SHALL proceed (the guard never wedges work)

#### Scenario: OpenCode's filePath is read as the write target
- **GIVEN** a tool event whose `tool_input` names the target only as `filePath`
- **WHEN** a gate verb reads it
- **THEN** it SHALL grade that path exactly as it grades `file_path`

#### Scenario: Every file of an OpenCode patch is graded
- **GIVEN** a tool event whose `tool_input.patchText` writes several files
- **WHEN** a gate verb reads it and refuses any one of them
- **THEN** the call SHALL be blocked, whatever the position of that file

#### Scenario: Patch content is not a target
- **GIVEN** a patch whose added or context lines contain text that looks like a file header
- **WHEN** a gate verb reads it
- **THEN** it SHALL grade only the files the patch writes

#### Scenario: Claude's keys keep precedence
- **GIVEN** a tool event with a non-empty `file_path` or `notebook_path` and also `filePath`
- **WHEN** a gate verb reads it
- **THEN** it SHALL grade the `file_path` or `notebook_path` value

### Requirement: Script materialization

The script of a hook that is not CLI-served SHALL be materialized to a tracked,
harness-neutral path under the project (e.g.
`ai-specs/recipes/<recipe-id>/hooks/<script>`) so every harness's wiring
references one copy. A CLI-served hook has no script to materialize (see
"CLI-served recipe hooks wire the CLI verb").

#### Scenario: Script materialized once
- **GIVEN** a recipe declaring a hook with `script = "hooks/x.sh"`
- **WHEN** sync runs
- **THEN** the script SHALL be materialized to the harness-neutral recipe path
- **AND** SHALL be made executable

### Requirement: Direct rendering for the exit-code-native harness (Claude)

Claude Code natively honors the normalized contract (stdin JSON + `exit 2` → block), so sync SHALL
wire the materialized script **directly** into `.claude/settings.json` within a
managed block — no adapter. A CLI-served hook is wired to its CLI command instead.

#### Scenario: Claude wiring
- **GIVEN** an enabled `claude` agent and a `pre-tool-use` hook with a matcher
- **WHEN** sync runs
- **THEN** `.claude/settings.json` SHALL contain, inside the managed block, a `PreToolUse` entry whose matcher equals the hook matcher and whose command invokes the materialized script directly

### Requirement: Adapter rendering for non-native harnesses (Cursor, OpenCode, Pi, Omp)

Harnesses that do not decide by exit code SHALL each get a **generated adapter**
that runs the hook (the materialized script, or the CLI command of a CLI-served hook) with the normalized event on stdin and
translates `exit 2` into that harness's native block signal. The adapter is the
only generated artifact that differs per harness; the script stays single-source.

#### Scenario: Cursor wrapper translates exit code to permission JSON
- **GIVEN** an enabled `cursor` agent and a `pre-tool-use` hook mapped to a Cursor blocking event (e.g. `beforeShellExecution`)
- **WHEN** sync runs
- **THEN** sync SHALL generate a shell wrapper referenced by `.cursor/hooks.json` that runs the script and emits `{"permission":"deny","agent_message":…}` on `exit 2`, else `{"permission":"allow"}`
- **AND** the response fields SHALL use snake_case (`permission`, `agent_message`) and SHALL NOT include `user_message`

#### Scenario: OpenCode plugin throws on block
- **GIVEN** an enabled `opencode` agent and a `pre-tool-use` hook
- **WHEN** sync runs
- **THEN** sync SHALL generate `.opencode/plugin/<recipe>-<hook>.ts` that registers `tool.execute.before`, spawns the script, and `throw`s when the script exits `2`

#### Scenario: OpenCode matcher is case-insensitive
- **GIVEN** an enabled `opencode` agent and a `pre-tool-use` hook with a non-empty matcher
- **WHEN** sync generates the OpenCode plugin
- **THEN** the plugin SHALL construct the matcher as `new RegExp(\`^(?:${MATCHER})$\`, "i")`

#### Scenario: Pi extension returns block
- **GIVEN** an enabled `pi` agent and a `pre-tool-use` hook
- **WHEN** sync runs
- **THEN** sync SHALL generate `.pi/extensions/<recipe>-<hook>.ts` (importing `@earendil-works/pi-coding-agent`) that registers `pi.on("tool_call", …)`, spawns the script, and returns `{ block: true }` when the script exits `2`

#### Scenario: Omp extension returns block
- **GIVEN** an enabled `omp` agent and a `pre-tool-use` hook
- **WHEN** sync runs
- **THEN** sync SHALL generate `.omp/extensions/<recipe>-<hook>.ts` (importing `@oh-my-pi/pi-coding-agent`) that registers `pi.on("tool_call", …)`, spawns the script, and returns `{ block: true }` when the script exits `2`

#### Scenario: No pre-file-write target on Cursor
- **GIVEN** an enabled `cursor` agent and a `pre-tool-use` hook whose `matcher` targets file writes (e.g. `Edit|Write`)
- **WHEN** sync runs
- **THEN** sync SHALL warn that Cursor has no pre-file-write hook and SHALL skip the hook for Cursor, while still rendering it for harnesses that support file-write gating

### Requirement: Documented pre-tool-use reach is honest about process boundaries

Product documentation for runtime hooks SHALL state that pi and omp `tool_call`
handlers apply to tool calls in **that agent process**, and SHALL NOT claim they
cover subprocess/subagent-delegated tool calls unless that coverage is verified.
OpenCode's primary-agent-only caveat (subagent/MCP) SHALL remain. Guidance SHALL
state that worktree/plan-build gates must not be the sole guard for
delegation-heavy workflows on opencode/pi/omp.

#### Scenario: Status table distinguishes process vs cross-process coverage
- **GIVEN** a reader of `docs/runtime-hooks.md`
- **WHEN** they consult the pre-tool-use status table
- **THEN** pi and omp SHALL be described as blocking in the current agent process
- **AND** omp SHALL appear as its own row

### Requirement: Config values flow to hooks

Hook behavior tunable through recipe `[config.*]` overridden in `[recipes.<id>.config]` SHALL
be made available to the rendered hook (e.g. via environment variables on the
generated wiring), without declaring the hook in the project manifest. A CLI-served hook additionally reads its policy from the per-project runtime snapshot recorded by `sync` (see "CLI-served recipe hooks wire the CLI verb").

#### Scenario: Overridden config reaches the hook
- **GIVEN** a recipe hook that reads `WORKTREE_GATE_PROTECTED` and a manifest `[recipes.worktree-flow.config]` setting protected branches
- **WHEN** sync renders the hook
- **THEN** the rendered wiring SHALL pass the resolved config value to the script's environment

#### Scenario: CLI-served hook reads the runtime snapshot
- **GIVEN** a CLI-served hook of `worktree-flow` and a manifest `[recipes.worktree-flow.config]` setting `gate_mode`
- **WHEN** sync runs
- **THEN** the per-project runtime snapshot SHALL carry the resolved `gate_mode`, `gate_scope`, `repo_topology`, protected branches, `worktrees_dir` and `integration_branch`
- **AND** the `worktree-gate` verb SHALL read that snapshot, not `ai-specs/ai-specs.toml`

### Requirement: Idempotent managed materialization

Hook wiring SHALL be written inside a managed block keyed by recipe + hook id so
a second `sync` with no manifest change produces no diff and never clobbers
user-authored hook entries outside the managed block.

#### Scenario: Second sync produces no diff
- **GIVEN** a synced project with rendered hooks
- **WHEN** sync runs again with no manifest change
- **THEN** the harness hook configs SHALL be byte-identical

#### Scenario: User hooks preserved
- **GIVEN** a `.claude/settings.json` with a user-authored hook outside the managed block
- **WHEN** sync runs
- **THEN** the user-authored hook SHALL be preserved and only the managed block SHALL be rewritten

### Requirement: Omp is a first-class runtime-hook adapter target

Sync SHALL render `[[provides.hooks]]` for the `omp` harness into
`.omp/extensions/<recipe>-<hook>.ts`, importing `@oh-my-pi/pi-coding-agent`,
registering `pi.on("tool_call", …)` for `pre-tool-use`, and returning
`{ block: true, reason }` when the script exits `2`. Documentation that lists
per-harness hook wiring SHALL include `omp` alongside `claude`, `cursor`,
`opencode`, and `pi`.

#### Scenario: Omp extension shim generated
- **GIVEN** an enabled `omp` agent and a `pre-tool-use` hook
- **WHEN** sync runs
- **THEN** sync SHALL generate `.omp/extensions/<recipe>-<hook>.ts` that
  registers `pi.on("tool_call", …)`, spawns the script, and returns
  `{ block: true }` when the script exits `2`

### Requirement: OpenCode tool-name matcher is case-insensitive

Generated OpenCode plugins SHALL match tool names case-insensitively, consistent
with the pi and omp adapters (tool ids may arrive lowercase while recipe
matchers use Claude-style names such as `Edit`/`Write`).

When the matcher names a file-write tool (`Edit`, `Write`, `MultiEdit` or
`NotebookEdit`), the generated plugin SHALL also match `apply_patch` and `patch`,
which OpenCode gives some models instead of `edit` and `write`. A project synced
earlier gets this with its next `ai-specs sync`.

#### Scenario: OpenCode matcher uses the i flag
- **GIVEN** an enabled `opencode` agent and a `pre-tool-use` hook with a
  non-empty matcher
- **WHEN** sync generates the OpenCode plugin
- **THEN** the plugin SHALL construct the matcher as
  `new RegExp(\`^(?:${MATCHER})$\`, "i")`

#### Scenario: File-write matchers cover the patch tools
- **GIVEN** an enabled `opencode` agent and a `pre-tool-use` hook whose matcher names `Edit` or `Write`
- **WHEN** OpenCode calls `apply_patch` or `patch`
- **THEN** the generated plugin SHALL spawn the hook
- **AND** a hook whose matcher names only shell tools SHALL NOT be spawned

### Requirement: Managed hook wiring is removed when its source disappears

`ai-specs sync` SHALL delete the hook wiring and generated shims it wrote when
their source disappears: the recipe is no longer enabled, the hook is dropped
from `[[provides.hooks]]`, the hook's `event` changes, or the agent itself is
removed from `[agents].enabled`. Removal SHALL be limited to what ai-specs
generated and SHALL never delete a user-authored hook entry in the same file.

Ownership comes from the sync lock: `[hooks]` records each generated shim
(project-relative path → `ai-specs:hooks:<recipe>:<id>`) when sync writes it, and
wiring entries carry the same managed id inside the managed block.

- Wiring pruning runs for all five runtimes on every `sync`, including runtimes
  whose agent is not selected in that fan-out: an entry inside the managed block
  whose managed id has no live hook, or whose hook no longer maps to that
  native event, is removed. User entries outside the managed block survive.
- A recorded shim whose owner no longer produces it is deleted even when the
  user edited it or stripped the `GENERATED by ai-specs` marker, because the
  lock — not the file content — is the ownership proof. A shim that merely
  looks generated but has no record is kept and reported once:
  `  ! <paths>: generated hook shims not recorded as ai-specs-managed (kept; delete them if ai-specs did not write them)`.
- A `[hooks]` record whose shim is already absent is dropped on any later sync,
  so a hand-authored file later placed at that path is never deleted.
- All deletes are planned and validated before the first write, and a hook path
  reached through a symlink that resolves outside the project root refuses the
  run (exit 1) with nothing deleted.

#### Scenario: Disabled recipe is unwired everywhere
- **GIVEN** a project where `plan-build-flow` is enabled and its `pre-tool-use` hook is rendered
- **WHEN** the recipe is disabled in `ai-specs/ai-specs.toml` and `sync` runs
- **THEN** `.claude/settings.json` has no `ai-specs:hooks:` entry for that hook,
  `.cursor/hooks.json` has none and `.cursor/hooks/<recipe>-<hook>.sh` is gone,
  and the `.opencode/plugin/`, `.pi/extensions/` and `.omp/extensions/` shims
  are gone
- **AND** its `[hooks]` records are removed from `.ai-specs.lock`
- **AND** user-authored hook entries in those files are untouched

#### Scenario: Hook dropped from a still-enabled recipe
- **GIVEN** an enabled recipe that declares two runtime hooks
- **WHEN** one hook is removed from its `[[provides.hooks]]` and `sync` runs
- **THEN** that hook's wiring and generated shims are gone from every runtime
- **AND** the other hook keeps rendering exactly as before

#### Scenario: Hook event changes
- **GIVEN** a rendered hook wired for `pre-tool-use`
- **WHEN** its declared `event` becomes `post-tool-use` and `sync` runs
- **THEN** the generated shim subscribes to the new native event
- **AND** the stale entry in the old native event bucket is removed

#### Scenario: Retired agent loses its hook wiring
- **GIVEN** a rendered hook for agent `pi` in `.pi/extensions/`
- **WHEN** `pi` is removed from `[agents].enabled` and `sync` runs
- **THEN** every `ai-specs:hooks:` wiring entry and every recorded shim of that
  agent is deleted, and its `[hooks]` records are dropped
- **AND** user hooks in a shared wiring file such as `.claude/settings.json`
  survive
- **AND** an agent outside `[agents].enabled` that is synced through standalone
  `sync-agent --X` keeps its wiring (only the full `sync` retires agents)

#### Scenario: Unrecorded generated-looking shim is kept
- **GIVEN** a shim file carrying the `GENERATED by ai-specs` marker with no `[hooks]` record
- **WHEN** sync prunes a hook
- **THEN** the file is kept and one notice lists it as not recorded as ai-specs-managed

#### Scenario: Redirected hook directory refuses
- **GIVEN** `.pi/extensions` (or `.cursor/hooks`) is a symlink resolving outside the project root
- **WHEN** sync plans a hook prune
- **THEN** it exits 1 before any delete and the outside directory is byte-identical

### Requirement: CLI-served recipe hooks wire the CLI verb

A recipe hook served by the CLI SHALL be wired to a CLI verb instead of a
materialized script. The CLI-served hooks are the `worktree-flow` worktree-gate
hooks (`worktree-gate --hook <id>`), the `tracker-flow` hooks
(`tracker-card-gate`) and the `plan-build-flow` hook (`plan-build-gate`). For
these hooks sync SHALL materialize no script, and every renderer SHALL wire a
command of the form `cli=<path>; [ -x "$cli" ] || cli=ai-specs; command -v "$cli" >/dev/null 2>&1 || exit 0; exec "$cli" <verb>`,
so a missing CLI fails open with exit `0`. `<path>` is the `dist/ai-specs` of the
installation, with `ai-specs` on `PATH` as the fallback. The command SHALL run
with `AI_SPECS_PROJECT_ROOT` set to the project root.

The configuration of the `worktree-flow` and `tracker-flow` hooks SHALL
reach the verb through the per-project runtime snapshot that `sync` records in
the project cache; the `plan-build-gate` verb reads no snapshot. The
`worktree-gate` verb SHALL NOT read `ai-specs/ai-specs.toml`.

#### Scenario: CLI-served hook has no materialized script
- **GIVEN** an enabled `claude` agent and an enabled `worktree-flow` recipe
- **WHEN** sync runs
- **THEN** `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` SHALL NOT exist
- **AND** the managed `PreToolUse` entry in `.claude/settings.json` SHALL run a command ending in `exec "$cli" worktree-gate --hook <id>`

#### Scenario: Missing CLI fails open
- **GIVEN** a CLI-served hook wired by sync
- **WHEN** the hook fires and neither `dist/ai-specs` nor `ai-specs` on `PATH` is executable
- **THEN** the command SHALL exit `0` and the action SHALL proceed

#### Scenario: Cursor delivers the CLI's fail-open message
- **GIVEN** an enabled `cursor` agent and a CLI-served hook
- **WHEN** the CLI exits `0` and prints a message on stdout
- **THEN** the generated wrapper SHALL emit `{"permission":"allow","agent_message":…}` carrying that message

### Requirement: Disabling worktree-flow removes its git hooks and agent wiring

When `worktree-flow` is disabled, a successful `ai-specs sync` SHALL remove the
git hooks it generated, and only those. `.git/hooks/post-merge` SHALL be removed
only when it carries the worktree-flow marker or its bytes are a hook an earlier
version generated, as sync recognises it. `.git/hooks/post-checkout`
SHALL be removed only when it carries the worktree-flow marker. The
`.git/hooks/pre-push` template SHALL be removed only when the sync lock records
`worktree-flow` as its author with the sha256 of the file's current bytes. Every
other hook is user-authored and SHALL survive byte for byte. The git hooks
resolve through the gitfile rule, so a linked worktree removes the hooks of its
main repository. The same run SHALL prune the worktree-gate wiring and shims of
every runtime.

#### Scenario: Generated hooks are removed on disable

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `.git/hooks/post-merge`, `.git/hooks/post-checkout` and `.git/hooks/pre-push` SHALL NOT exist

#### Scenario: A user-authored hook survives disable

- GIVEN a `.git/hooks/post-checkout` without the worktree-flow marker
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN that file SHALL survive with the same bytes

#### Scenario: An edited pre-push survives disable

- GIVEN a `.git/hooks/pre-push` whose bytes differ from the lock record's sha256
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN that file SHALL survive

#### Scenario: Agent wiring is pruned on disable

- GIVEN an enabled `claude` agent wired to the worktree-gate hook
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `.claude/settings.json` SHALL NOT wire a `worktree-gate` command

### Requirement: Sync preserves a git hook the project wrote

`ai-specs sync` SHALL write `.git/hooks/post-merge` and `.git/hooks/post-checkout`
only when the hook is absent or is worktree-flow's: it carries the worktree-flow
marker, or, for `post-merge`, its bytes are a hook an earlier version generated
without the marker. The pre-CLI template hook SHALL count only when it differs
from the shipped template in nothing but the three assigned values. Every other
file, an empty one and an edited generated one included, SHALL keep its bytes and
mode, and sync SHALL print one line naming the hook at its resolved path and how
to opt in: the line to add, before any `exit` or `exec`, and the file to add it
to. When `core.hooksPath` is the `_` directory husky 9 generates, that file SHALL
be the project's own `<dir>/<hook>`, never the wrapper. A hook path that is a symlink, a directory or unreadable SHALL NOT be
written.

#### Scenario: A user post-merge hook survives sync

- GIVEN a `post-merge` hook the project wrote, under `.git/hooks` or under `core.hooksPath`
- WHEN `worktree-flow` is enabled and the sync runs
- THEN that file SHALL keep its bytes and mode
- AND sync SHALL print one line that names its resolved path and the opt-in command

#### Scenario: The opt-in names the editable hook under husky 9

- GIVEN `core.hooksPath` at `.husky/_` with husky 9's wrappers
- WHEN `worktree-flow` is enabled and the sync runs
- THEN the wrappers SHALL keep their bytes
- AND sync SHALL name `.husky/post-merge` and `.husky/post-checkout` as the files to edit
- AND the printed line, added there, SHALL run the cleanup and leave the rest of that hook running

#### Scenario: A hook generated by an earlier version is refreshed

- GIVEN a `post-merge` hook with the exact bytes an earlier version generated
- WHEN the sync runs
- THEN the file SHALL hold the current marked hook

# runtime-hook-distribution Specification

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: CLI-served recipe hooks wire the CLI verb

A recipe hook served by the CLI SHALL be wired to a CLI verb instead of a
materialized script. The CLI-served hooks are the `worktree-flow` worktree-gate
hooks (`worktree-gate --hook <id>`), the `trello-mcp-workflow` tracker hooks
(`tracker-card-gate`) and the `plan-build-flow` hook (`plan-build-gate`). For
these hooks sync SHALL materialize no script, and every renderer SHALL wire a
command of the form `cli=<path>; [ -x "$cli" ] || cli=ai-specs; command -v "$cli" >/dev/null 2>&1 || exit 0; exec "$cli" <verb>`,
so a missing CLI fails open with exit `0`. `<path>` is the `dist/ai-specs` of the
installation, with `ai-specs` on `PATH` as the fallback. The command SHALL run
with `AI_SPECS_PROJECT_ROOT` set to the project root.

The configuration of the `worktree-flow` and `trello-mcp-workflow` hooks SHALL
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

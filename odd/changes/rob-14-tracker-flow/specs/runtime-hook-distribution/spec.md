## MODIFIED Requirements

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

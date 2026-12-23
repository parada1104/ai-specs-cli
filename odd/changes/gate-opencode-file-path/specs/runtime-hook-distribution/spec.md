# Delta for runtime-hook-distribution

## MODIFIED Requirements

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

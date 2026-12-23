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

#### Scenario: Claude's keys keep precedence
- **GIVEN** a tool event with a non-empty `file_path` or `notebook_path` and also `filePath`
- **WHEN** a gate verb reads it
- **THEN** it SHALL grade the `file_path` or `notebook_path` value

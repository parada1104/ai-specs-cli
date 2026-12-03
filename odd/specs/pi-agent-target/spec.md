# pi-agent-target Specification

## Requirements

### Requirement: Platform registration

The system MUST register `pi` in the Go `agentPlatformMatrix` (`internal/sync/syncagent.go`) with:
`skills_dir=.pi/skills`, `mcp_config_path=.pi/mcp.json`, `mcp_key=mcpServers`,
`native=true`, `runtime_hooks_target=.pi/extensions`, and empty `instructions_path`
and `commands_dir`. The matrix has no `agents_dir` field.

#### Scenario: Lookup succeeds

- GIVEN `platformGet("pi", "skills_dir")` is invoked
- WHEN executed
- THEN it MUST return `.pi/skills` and report the field as known

#### Scenario: Hooks target registered

- GIVEN `platformGet("pi", "runtime_hooks_target")` is invoked
- WHEN executed
- THEN it MUST return `.pi/extensions`

#### Scenario: Invalid field fails

- GIVEN `platformGet("pi", "nonexistent_field")` is invoked
- WHEN executed
- THEN it MUST return an empty value and report the field as unknown

### Requirement: CLI flag

The system MUST accept `--pi` in the Go `sync-agent` flag parser (`parseAgentFlags` in `internal/sync/syncagent.go`) and list it in the usage text.

#### Scenario: Explicit flag

- GIVEN `ai-specs sync-agent --pi` is run
- WHEN arguments parse
- THEN `pi` MUST be in target agents

#### Scenario: Help lists Pi

- GIVEN `ai-specs sync-agent --help` is run
- WHEN usage prints
- THEN it MUST include `--pi`

### Requirement: Skills fan-out

The system MUST symlink resolved skills to `.pi/skills/` when syncing to Pi. The link target is an absolute resolved path.

#### Scenario: Symlink created in root target

- GIVEN `ai-specs sync-agent --pi` runs with `TARGET_PATH == SOURCE_ROOT`
- WHEN sync completes
- THEN `.pi/skills/` MUST be a symlink to the cache's resolved skills, `{cache}/resolved-skills`

#### Scenario: Symlink created in sub-target fan-out

- GIVEN `ai-specs sync-agent --pi` runs with a sub-target (`TARGET_PATH != SOURCE_ROOT`)
- WHEN sync completes
- THEN `.pi/skills/` under the sub-target MUST be a symlink to that sub-target's `ai-specs/skills/` (mirrored from the cache's resolved skills)

### Requirement: MCP fan-out

The system MUST render `.pi/mcp.json` with `mcpServers` when MCPs are declared.
Pi resolves project MCP servers from `<cwd>/.pi/mcp.json` only; the root
`.mcp.json` belongs to Claude Code and is ignored by Pi.

#### Scenario: MCP rendered

- GIVEN `[mcp.*]` entries exist
- AND `ai-specs sync-agent --pi` runs
- WHEN sync completes
- THEN `.pi/mcp.json` MUST exist with the `mcpServers` key
- AND the root `.mcp.json` MUST NOT be created by the Pi target

#### Scenario: MCP skipped when empty

- GIVEN no `[mcp.*]` entries exist
- AND `ai-specs sync-agent --pi` runs
- WHEN sync completes
- THEN `.pi/mcp.json` MUST NOT be created for Pi

### Requirement: AGENTS.md native

The system MUST NOT create an instruction symlink for Pi.

#### Scenario: No instruction symlink

- GIVEN `ai-specs sync-agent --pi` runs
- WHEN sync completes
- THEN no instruction symlink MUST be created for Pi

### Requirement: No commands fan-out

The system MUST NOT copy slash-command files to Pi.

#### Scenario: Commands skipped

- GIVEN `ai-specs/commands/` has files
- AND `ai-specs sync-agent --pi` runs
- WHEN sync completes
- THEN no commands MUST be copied to a Pi directory

### Requirement: --all integration

The system MUST include Pi when `--all` is used and `pi` is in `[agents].enabled`.

#### Scenario: Enabled Pi included

- GIVEN `[agents].enabled` contains `pi`
- AND `ai-specs sync-agent --all` runs
- WHEN targets resolve
- THEN `pi` MUST be synced

#### Scenario: Disabled Pi excluded

- GIVEN `[agents].enabled` does not contain `pi`
- AND `ai-specs sync-agent --all` runs
- WHEN targets resolve
- THEN `pi` MUST NOT be synced

### Requirement: Backward compatibility

The system MUST NOT affect existing agents when Pi is added.

#### Scenario: Existing agents unchanged

- GIVEN `ai-specs sync-agent --all` runs before and after adding `pi` to enabled
- WHEN outputs are compared
- THEN existing agent configs MUST be identical

### Requirement: Gitignore entry

The system MUST include `.pi/` in the project root `.gitignore` (rendered from `templates/gitignore-root.tmpl`), alongside other agent output directories. No separate `.pi/skills/` entry is required, because `.pi/` covers it.

#### Scenario: Pi directory gitignored

- GIVEN `ai-specs sync-agent --pi` runs
- WHEN workspace is ensured
- THEN the root `.gitignore` MUST contain `.pi/`

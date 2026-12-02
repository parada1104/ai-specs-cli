## MODIFIED Requirements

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

### Requirement: Gitignore entry

The system MUST include `.pi/` in the project root `.gitignore` (rendered from `templates/gitignore-root.tmpl`), alongside other agent output directories. No separate `.pi/skills/` entry is required, because `.pi/` covers it.

#### Scenario: Pi directory gitignored

- GIVEN `ai-specs sync-agent --pi` runs
- WHEN workspace is ensured
- THEN the root `.gitignore` MUST contain `.pi/`

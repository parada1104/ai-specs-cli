## MODIFIED Requirements

### Requirement: Platform registration

The system MUST register `omp` in the Go `agentPlatformMatrix` (`internal/sync/syncagent.go`) with:
`skills_dir=.omp/skills`, `mcp_config_path=.omp/mcp.json`, `mcp_key=mcpServers`,
`native=true`, `commands_dir=.omp/commands`, `runtime_hooks_target=.omp/extensions`,
and `instructions_path=.omp/AGENTS.md`. The matrix has no `agents_dir` field.

#### Scenario: Lookup succeeds

- GIVEN `platformGet("omp", "skills_dir")` is invoked
- WHEN executed
- THEN it MUST return `.omp/skills` and report the field as known

#### Scenario: All fields return correct values

- GIVEN `platformGet("omp", <field>)` is invoked for each registered field
- WHEN executed
- THEN `instructions_path` MUST return `.omp/AGENTS.md`, `skills_dir` MUST return `.omp/skills`, `mcp_config_path` MUST return `.omp/mcp.json`, `mcp_key` MUST return `mcpServers`, `native` MUST return `true`, `commands_dir` MUST return `.omp/commands`, `runtime_hooks_target` MUST return `.omp/extensions`

#### Scenario: Invalid field fails

- GIVEN `platformGet("omp", "nonexistent_field")` is invoked
- WHEN executed
- THEN it MUST return an empty value and report the field as unknown

### Requirement: CLI flag

The system MUST accept `--omp` in the Go `sync-agent` flag parser (`parseAgentFlags` in `internal/sync/syncagent.go`) and list it in the usage text.

#### Scenario: Explicit flag

- GIVEN `ai-specs sync-agent --omp` is run
- WHEN arguments parse
- THEN `omp` MUST be in target agents

#### Scenario: Help lists omp

- GIVEN `ai-specs sync-agent --help` is run
- WHEN usage prints
- THEN it MUST include `--omp`

### Requirement: Skills fan-out

The system MUST symlink resolved skills to `.omp/skills/` when syncing to omp. The link target is an absolute resolved path.

#### Scenario: Symlink created in root target

- GIVEN `ai-specs sync-agent --omp` runs with `TARGET_PATH == SOURCE_ROOT`
- WHEN sync completes
- THEN `.omp/skills/` MUST be a symlink to the cache's resolved skills, `{cache}/resolved-skills`

#### Scenario: Symlink created in sub-target fan-out

- GIVEN `ai-specs sync-agent --omp` runs with a sub-target (`TARGET_PATH != SOURCE_ROOT`)
- WHEN sync completes
- THEN `.omp/skills/` under the sub-target MUST be a symlink to that sub-target's `ai-specs/skills/` (mirrored from the cache's resolved skills)

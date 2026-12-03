# omp-agent-target Specification

## Requirements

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

### Requirement: MCP fan-out

The system MUST render `.omp/mcp.json` with `mcpServers` when MCPs are declared.

#### Scenario: MCP rendered

- GIVEN `[mcp.*]` entries exist
- AND `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN `.omp/mcp.json` MUST exist with the `mcpServers` key

#### Scenario: MCP skipped when empty

- GIVEN no `[mcp.*]` entries exist
- AND `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN `.omp/mcp.json` MUST NOT be created for omp

### Requirement: Commands fan-out

The system MUST copy slash-command files to `.omp/commands/` when syncing to omp.

#### Scenario: Commands populated

- GIVEN `ai-specs/commands/` has files
- AND `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN those files MUST be present under `.omp/commands/`

#### Scenario: Commands dir absent when source empty

- GIVEN `ai-specs/commands/` has no files
- AND `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN `.omp/commands/` MUST NOT be created or MUST be empty

### Requirement: Runtime hooks fan-out

The system MUST render runtime hook shims to `.omp/extensions/` when syncing to omp.

#### Scenario: Extensions shims created

- GIVEN runtime hooks are declared
- AND `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN shim files MUST exist under `.omp/extensions/`

### Requirement: AGENTS.md native slot

The system MUST route omp's runtime brief through its native, highest-priority
provider slot by symlinking `.omp/AGENTS.md` to the root `AGENTS.md`. This is
required because omp's `agents-md` provider ignores any `AGENTS.md` whose parent
directory name starts with a dot and loads the standalone root file only at the
lowest provider priority; the native `.omp/AGENTS.md` provider has the highest
priority and shadows other providers at the same depth.

#### Scenario: Native instruction symlink created

- GIVEN `ai-specs sync-agent --omp` runs
- WHEN sync completes
- THEN `.omp/AGENTS.md` MUST be a symlink resolving to the root `AGENTS.md`

#### Scenario: Symlink is relative

- GIVEN `ai-specs sync-agent --omp` runs with `TARGET_PATH == SOURCE_ROOT`
- WHEN sync completes
- THEN the `.omp/AGENTS.md` symlink target MUST be the relative path `../AGENTS.md`

### Requirement: --all integration

The system MUST include omp when `--all` is used and `omp` is in `[agents].enabled`.

#### Scenario: Enabled omp included

- GIVEN `[agents].enabled` contains `omp`
- AND `ai-specs sync-agent --all` runs
- WHEN targets resolve
- THEN `omp` MUST be synced

#### Scenario: Disabled omp excluded

- GIVEN `[agents].enabled` does not contain `omp`
- AND `ai-specs sync-agent --all` runs
- WHEN targets resolve
- THEN `omp` MUST NOT be synced

### Requirement: Backward compatibility

The system MUST NOT affect existing agents when omp is added.

#### Scenario: Existing agents unchanged

- GIVEN `ai-specs sync-agent --all` runs before and after adding `omp` to enabled
- WHEN outputs are compared
- THEN existing agent configs MUST be byte-identical

### Requirement: Gitignore entry

The system MUST include `.omp/` in the project root `.gitignore` (rendered from `templates/gitignore-root.tmpl`), alongside other agent output directories.

#### Scenario: omp directory gitignored

- GIVEN `ai-specs sync-agent --omp` runs
- WHEN workspace is ensured
- THEN the root `.gitignore` MUST contain `.omp/`

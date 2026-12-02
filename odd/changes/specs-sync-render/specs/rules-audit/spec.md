## MODIFIED Requirements

### Requirement: Inventory scope

The scanner (`internal/rulesaudit`) MUST scan the following sources from the target project root:

- `.cursor/rules/**/*.mdc`
- `.cursorrules`
- `AGENTS.md` (split into sections by heading, plus a presence flag)
- `ai-specs/ai-specs.toml` (manifest)
- Resolved skills
- Recipe catalog entries
- `.atl/skill-registry.md`

#### Scenario: Full-scope scan emits JSON

- GIVEN a project with at least one `.cursor/rules/*.mdc` file, `.cursorrules`, and `ai-specs/ai-specs.toml`
- WHEN `ai-specs rules-audit` runs
- THEN stdout MUST include a valid JSON object whose `sources` key has an entry for each inventory source
- AND the JSON MUST list each discovered rule item with at minimum its `path` and `body_excerpt`

#### Scenario: Missing sources are represented

- GIVEN a project where `.cursorrules` does not exist
- WHEN `ai-specs rules-audit` runs
- THEN `sources.cursorrules` MUST be `{"status": "absent"}`
- AND the command MUST NOT fail

#### Scenario: Malformed manifest is reported, not fatal

- GIVEN a project whose `ai-specs/ai-specs.toml` cannot be parsed
- WHEN `ai-specs rules-audit` runs
- THEN `sources.manifest` MUST be `{"present": true, "parse_error": true}`
- AND the command MUST NOT fail

### Requirement: Read-only invariant

The scanner MUST NOT write, create, modify, or delete any file on the filesystem.

#### Scenario: No file written after scan

- GIVEN any project directory
- WHEN `ai-specs rules-audit` is executed
- THEN no file MUST be created or modified in the filesystem
- AND the command MUST exit 0

#### Scenario: Failure exits non-destructively

- GIVEN an unexpected error during scanning (e.g. an unreadable file)
- WHEN the scanner encounters the error
- THEN it MUST exit with a non-zero code
- AND MUST NOT write partial output to any file

### Requirement: Mode detection

The command MUST detect whether the project is a legacy project (Mode A) or a greenfield project (Mode B).

| Condition | Mode |
|-----------|------|
| `.cursor/rules/` entries OR `.cursorrules` present | Mode A |
| No `.cursor/rules/` entries, no `.cursorrules`, and `AGENTS.md` present | Mode A |
| Neither present AND `AGENTS.md` absent | Mode B |

#### Scenario: Mode A — legacy rules detected

- GIVEN a project with at least one `.mdc` rule file or a `.cursorrules` file
- WHEN `ai-specs rules-audit` runs
- THEN the JSON output MUST include `"mode": "A"`
- AND MUST list one entry per discovered rule item in `sources.cursor_rules[]`, `sources.cursorrules` and `sources.agents_md_sections[]`

#### Scenario: Mode B — greenfield

- GIVEN a project with no `.mdc` files, no `.cursorrules`, and no `AGENTS.md`
- WHEN `ai-specs rules-audit` runs
- THEN the JSON output MUST include `"mode": "B"`
- AND the output MUST include lightweight recommendations: `ai-specs init`, default recipes for detected stack, and a `[brief]` draft hint

### Requirement: Plan deliverable

Only the agent (via the `/rules-audit` bundled command) MAY write the plan file. The plan MUST be written to `ai-specs/plans/rules-migration-<date>.md`.

#### Scenario: Agent writes dated plan

- GIVEN the `/rules-audit` command is invoked in a supported harness
- WHEN the agent completes classification
- THEN the agent MUST write the plan to `ai-specs/plans/rules-migration-<YYYY-MM-DD>.md`
- AND the plan MUST include all rule items grouped by classification bucket

#### Scenario: Plan file not written by helper

- GIVEN `ai-specs rules-audit` is executed
- WHEN it completes
- THEN no file matching `ai-specs/plans/rules-migration-*.md` MUST exist that was not present before execution

### Requirement: Bundled command distribution

The `/rules-audit` Markdown command MUST be distributed to all harnesses that use a `commands_dir` (claude, cursor, opencode, omp) via the existing fan-out pipeline.

#### Scenario: Command appears in harness commands directories

- GIVEN `bundled-commands/rules-audit.md` exists in the source
- WHEN `ai-specs sync` runs (its refresh-bundled step flattens bundled commands into the cache, from which they fan out)
- THEN a copy of `rules-audit.md` MUST appear in each harness `commands_dir`

#### Scenario: No pipeline changes required

- GIVEN the existing fan-out pipeline
- WHEN `rules-audit.md` is added to `bundled-commands/`
- THEN the pipeline MUST distribute it without any code changes to the pipeline itself

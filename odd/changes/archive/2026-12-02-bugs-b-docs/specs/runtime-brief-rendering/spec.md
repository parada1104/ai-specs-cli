## MODIFIED Requirements

### Requirement: Brief sections rendered from [brief] table

The brief renderer (`internal/sync/agentsrender.go`) MUST emit a title line followed by
these sections in this fixed order: intro (blockquote), project, mcp, runtime_flow,
tracker, context_sources, conflict_policy, workflow_rules, useful_commands. The title
is `# <[project].name> Runtime Brief`, or `# AGENTS.md - Runtime context` when
`[project].name` is absent. The `project` and `useful_commands` sections are always
emitted; every other section MUST be silently omitted when it has no content. String-array
values MUST be rendered as bullet lists.

#### Scenario: All prose sections present

- GIVEN an `ai-specs.toml` with a `[brief]` table containing `intro`, `runtime_flow`, `context_sources`, `conflict_policy`, and `workflow_rules` keys
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain each section heading and its content
- AND the sections MUST appear in the fixed order defined above

#### Scenario: Partial [brief] table

- GIVEN an `ai-specs.toml` with a `[brief]` table that contains only `workflow_rules`
- AND no enabled recipe contributes brief fragments
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain the `## Workflow Rules` section
- AND sections for absent keys (intro, runtime_flow, context_sources, conflict_policy) MUST NOT appear in the output

#### Scenario: String-array value rendered as bullets

- GIVEN `[brief].workflow_rules` is a TOML array of strings `["Rule A", "Rule B"]`
- WHEN the brief renderer renders the manifest
- THEN the output MUST contain `- Rule A` and `- Rule B` as bullet items

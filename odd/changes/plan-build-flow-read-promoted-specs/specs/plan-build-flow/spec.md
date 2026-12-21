## ADDED Requirements

### Requirement: Promoted specs read first in explore, plan, and verify

The bundled skill SHALL direct the agent, in both `odd` and `openspec` modes, to
discover and read the promoted specs the request touches (`odd/specs/<domain>/spec.md`
in `odd` mode, `openspec/specs/<domain>/spec.md` in `openspec` mode) before any broad
codebase scan. When exploration is delegated to an explorer subagent, the delegation
prompt MUST name those spec paths and instruct the explorer to read them first,
extracting invariants, API contracts, schemas/tables, state transitions, error codes and
entry-point file paths, before scanning code. Task logs, evidence and archives
(`odd/tasks/`, `odd/evidence/`, `openspec/changes/archive/`) MUST NOT be bulk-read by
default. Code SHALL stay ground truth for current signatures; drift between code and a
promoted spec SHALL be surfaced and reconciled in the change's delta. Deltas SHALL be
authored against the touched promoted specs, and verify SHALL check the implementation
against both the change's delta/tasks and the touched promoted invariants. The skill's
`SKILL.md` SHALL stay under 20,000 bytes, with deeper guidance, including promoted-spec
authoring hygiene, in `references/promoted-specs.md`. The recipe brief SHALL carry one
terse rule stating the read-first contract.

#### Scenario: Explorer delegation names the promoted specs

- GIVEN a repository whose promoted spec tree holds the domain a request touches
- WHEN the orchestrator delegates exploration
- THEN the explorer prompt lists that domain's promoted spec path
- AND instructs the explorer to read it before scanning source code

#### Scenario: Historical logs are not bulk-read

- GIVEN a repository with task logs, evidence and archived changes
- WHEN a session explores a request
- THEN it reads the touched promoted specs first
- AND opens a task log or archive only to trace a specific historical rationale

### Requirement: Promoted spec discovery in changes status

`ai-specs changes status` SHALL report the promoted specs of the resolved mode as
`promoted_specs` in `--json`: sorted, slash-separated, repository-relative paths of the
Markdown files under `odd/specs/` (`odd`) or `openspec/specs/` (`openspec`), skipping
directories named `tasks`, `evidence`, `changes` and `archive` at any depth. The text
report SHALL print one `specs:` line with the count and the first paths when the list is
non-empty. The list is a report, never a grade: it MUST NOT add a blocker, change the
exit code, or fail when the tree is absent or empty, and it is omitted when empty.

#### Scenario: Populated tree is listed without grading

- GIVEN a checkout whose promoted spec tree holds `alpha/spec.md` and `zeta/spec.md` plus an `archive/` subtree
- WHEN `ai-specs changes status --json` runs
- THEN `promoted_specs` lists the two specs in sorted order and nothing under `archive/`
- AND the exit code equals the exit code of the same checkout with an empty tree

#### Scenario: Empty tree reports nothing

- GIVEN a checkout with no promoted specs
- WHEN `ai-specs changes status` runs
- THEN the JSON report carries no `promoted_specs` key and the text report no `specs:` line

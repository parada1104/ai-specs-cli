## MODIFIED Requirements

### Requirement: Context precedence documentation
The system MUST publish the precedence rule in the catalog skill `catalog/skills/context-precedence/SKILL.md` with source definitions, conflict examples, and an audit-friendly decision process.

#### Scenario: Documentation states the full order
- **GIVEN** `catalog/skills/context-precedence/SKILL.md`
- **WHEN** a user or agent reads the skill body
- **THEN** it MUST state the full precedence order exactly once as the canonical rule
- **AND** it MUST define each source class used by the order

#### Scenario: Documentation gives conflict examples
- **GIVEN** `catalog/skills/context-precedence/SKILL.md`
- **WHEN** a user or agent needs to resolve a context conflict
- **THEN** the skill MUST include examples covering docs vs memory, project skills vs packs, handoffs vs session memory, and proposed context vs existing sources

### Requirement: Generated agent instructions reference precedence
The generated `AGENTS.md` MUST carry the conflict-policy rules of the enabled recipes (and of the manifest `[brief]` `conflict_policy`) in its `Conflict Policy` section. It MUST NOT repeat the precedence order of this capability; the order is published only in `catalog/skills/context-precedence/SKILL.md`.

#### Scenario: AGENTS carries the recipe conflict policy
- **GIVEN** an enabled recipe that provides `[[provides.brief.conflict_policy]]` fragments
- **WHEN** `ai-specs sync` regenerates `AGENTS.md`
- **THEN** `AGENTS.md` MUST contain a `Conflict Policy` section with those fragments
- **AND** it MUST NOT include the precedence order in compact form

#### Scenario: Generated files are not hand-edited
- **GIVEN** `AGENTS.md` is a generated artifact
- **WHEN** its conflict-policy content must change
- **THEN** the source change MUST be made in the renderer, the recipe, or the manifest `[brief]`
- **AND** the generated output MUST be reproducible by the normal sync command

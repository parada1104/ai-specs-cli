# context-precedence Specification

## Purpose

Definir una politica canonica y auditable para resolver conflictos entre fuentes de contexto del proyecto sin introducir un router runtime ni nuevas secciones de manifiesto.

## Requirements

### Requirement: Canonical context source precedence
The system MUST define a single MVP precedence order for resolving conflicts between project context sources: canonical docs > project skills > packs > handoffs > session memory > proposed context. It is the only precedence ai-specs publishes: no recipe, skill, catalog mirror, or generated brief MAY carry a second or divergent order or source hierarchy. Scope and work state are settled before the order applies: the current explicit human instruction decides what the session works on without silently overriding safety, secrets, or a canonical project rule, and the bound `tracker` capability is the authority for work state.

#### Scenario: Conflict resolved by canonical docs
- **GIVEN** canonical project documentation and session memory disagree about a project rule
- **WHEN** an agent decides which context to follow
- **THEN** the agent MUST follow canonical project documentation
- **AND** the decision MUST be explainable by the published precedence order

#### Scenario: Conflict resolved by project skills
- **GIVEN** a project skill and a pack-provided convention disagree about an agent workflow
- **WHEN** an agent decides which instruction to follow
- **THEN** the agent MUST follow the project skill
- **AND** the pack-provided convention MUST NOT override the project skill

#### Scenario: Proposed context has lowest authority
- **GIVEN** proposed agent output conflicts with any existing documented source, project skill, pack, handoff, or session memory
- **WHEN** an agent decides whether to use the proposed output as context
- **THEN** the proposed output MUST yield to the higher-precedence source

#### Scenario: Tracker owns work state
- **GIVEN** session memory and the bound tracker disagree about which item is active
- **WHEN** an agent resolves the session focus
- **THEN** the tracker MUST decide the work state
- **AND** the precedence order MUST NOT be used to override it

### Requirement: Context precedence documentation
The system MUST publish the precedence rule in the core bundled skill `bundled-skills/context-precedence/SKILL.md`, which every project receives on `ai-specs sync` without enabling a recipe, with source definitions, conflict examples, and an audit-friendly decision process. The catalog MUST NOT ship a mirror of this skill.

#### Scenario: Documentation states the full order
- **GIVEN** `bundled-skills/context-precedence/SKILL.md`
- **WHEN** a user or agent reads the skill body
- **THEN** it MUST state the full precedence order exactly once as the canonical rule
- **AND** it MUST define each source class used by the order

#### Scenario: Documentation gives conflict examples
- **GIVEN** `bundled-skills/context-precedence/SKILL.md`
- **WHEN** a user or agent needs to resolve a context conflict
- **THEN** the skill MUST include examples covering docs vs memory, project skills vs packs, handoffs vs session memory, and proposed context vs existing sources

#### Scenario: Core skill reaches a project without recipes
- **GIVEN** a project with no `[recipes.*]` enabled
- **WHEN** `ai-specs sync` runs
- **THEN** the project cache MUST contain `.bundled/skills/context-precedence/SKILL.md` identical to the bundled source

### Requirement: Generated agent instructions reference precedence
The generated `AGENTS.md` MUST carry the conflict-policy rules of the enabled recipes (and of the manifest `[brief]` `conflict_policy`) in its `Conflict Policy` section. It MUST NOT repeat the precedence order of this capability; the order is published only in `bundled-skills/context-precedence/SKILL.md`.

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

### Requirement: Documentation-first MVP boundary
The system MUST keep this MVP as a documentation and generated-instruction change, without introducing runtime merge behavior or new manifest schema.

#### Scenario: No manifest schema expansion
- **GIVEN** the context precedence rule is added
- **WHEN** `ai-specs/ai-specs.toml` is evaluated against the Manifest V1 contract
- **THEN** the rule MUST NOT require a new `[memory]`, `[precedence]`, `[packs]`, or other manifest section

#### Scenario: No runtime merge engine
- **GIVEN** multiple context sources conflict at runtime
- **WHEN** this MVP is applied
- **THEN** the system MUST NOT claim that conflicts are resolved automatically by a runtime merge engine
- **AND** the rule MUST remain an auditable decision policy for humans and agents

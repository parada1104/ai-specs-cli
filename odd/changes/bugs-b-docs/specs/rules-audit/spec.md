## MODIFIED Requirements

### Requirement: skills-as-rules.md correction

The `bundled-commands/skills-as-rules.md` file MUST be corrected to remove the stale AGENTS.md auto-invoke table claim and align to runtime-brief reality, with a link to `/rules-audit`. `AGENTS.md` renders no skill index, so the file MUST NOT claim a skill appears in `AGENTS.md` nor tell the reader to grep `AGENTS.md` for it; verification goes through `ai-specs skills validate`.

#### Scenario: Stale claim removed

- GIVEN the current `skills-as-rules.md` containing a claim about an AGENTS.md auto-invoke table
- WHEN the correction is applied
- THEN `skills-as-rules.md` MUST NOT contain any reference to an AGENTS.md auto-invoke table

#### Scenario: Link to rules-audit added

- GIVEN the corrected `skills-as-rules.md`
- WHEN a user reads the file
- THEN it MUST include a reference or link to `/rules-audit` for batch migration

#### Scenario: AGENTS.md skill-index claim removed

- GIVEN the corrected `skills-as-rules.md`
- WHEN a user reads the file
- THEN it MUST NOT state that a skill appears in or is indexed by `AGENTS.md`
- AND it MUST NOT instruct the reader to grep `AGENTS.md` for the new skill

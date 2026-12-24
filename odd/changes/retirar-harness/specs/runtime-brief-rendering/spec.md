## MODIFIED Requirements

### Requirement: Harness CLI literacy pointer

The always-on Useful Commands bullet for ai-specs operations SHALL read: "For
ai-specs operations (init, sync, recipes, skills, doctor), use the `ai-specs`
skill, or run `ai-specs guide`." A managed `AGENTS.md` SHALL receive it on the
next `sync`.

#### Scenario: Pointer names the skill and the guide

- **WHEN** the brief renderer emits `## Useful Commands`
- **THEN** the bullet names the `ai-specs` skill and `ai-specs guide`
- **AND** it names no `harness-*` skill

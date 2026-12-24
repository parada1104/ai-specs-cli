# Delta: agent-guide

## ADDED Requirements

### Requirement: Only the user runs the adoption

Every text an agent reads about adopting `AGENTS.md` SHALL say that the agent does not run
`ai-specs sync --adopt-brief`, not even after a yes: it gives the command to the user and
waits. This covers the guides, the global skill, the notice of a preserved file, a refused
adoption and `ai-specs doctor`.

#### Scenario: the user agrees to the adoption
- **GIVEN** a hand-written `AGENTS.md` and a user who accepts that ai-specs maintains it
- **WHEN** the agent follows the guide
- **THEN** it shows the command, ends its turn and does not run it

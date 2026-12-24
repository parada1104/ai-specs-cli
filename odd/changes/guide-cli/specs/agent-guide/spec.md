# Delta: agent-guide

## ADDED Requirements

### Requirement: No instruction is out of reach while it moves

For a regular `CLAUDE.md`, or another file at a path sync links to `AGENTS.md`, the guide
SHALL tell the agent not to remove it until each of its lines can be read in `AGENTS.md` or
in the skill it was moved to, and to ask first. While `AGENTS.md` is hand-written, the lines
SHALL go to `AGENTS.md` itself, because `[brief]` does not reach it.

#### Scenario: CLAUDE.md and AGENTS.md are both hand-written
- **GIVEN** a rule that only `CLAUDE.md` has
- **WHEN** the agent follows the guide
- **THEN** the rule is in `AGENTS.md` before `CLAUDE.md` is removed
- **AND** `ai-specs brief check` lists it until it has a place in the manifest

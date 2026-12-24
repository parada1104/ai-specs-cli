# Delta for machine-setup

## ADDED Requirements

### Requirement: Changing the choice never leaves a chosen agent without its copy

A copy that is no longer a destination SHALL be deleted only when no chosen agent depends on it. When it is the same file as a current destination, through a link, setup SHALL forget that path and leave the file. When the new destination of a chosen agent could not be written, setup SHALL keep the copy that agent had.

#### Scenario: Two agents share one folder through a link

- **GIVEN** `~/.claude/skills` linked to `~/.agents/skills`, and claude and codex chosen
- **WHEN** the choice becomes codex
- **THEN** codex still has the skill

#### Scenario: The new destination is blocked

- **GIVEN** pi with its own copy, and an `ai-specs` folder in `~/.agents/skills` that setup did not create
- **WHEN** the choice becomes codex and pi
- **THEN** setup exits 1 and pi keeps its copy

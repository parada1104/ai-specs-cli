# machine-setup Specification

## Requirements

### Requirement: The user chooses which agents get the skill

`ai-specs setup` SHALL install one global skill named `ai-specs` in the agents the user chooses among claude, codex, pi, omp, opencode, cursor, gemini, copilot and antigravity. The choice MUST be independent of a project's `[agents].enabled`, and neither list is copied into the other. On a terminal it SHALL offer the agents detected on the machine and the ones already chosen, with nothing checked the first time and the current choice checked afterwards; cancelling changes nothing. Without a terminal, `--agents <list>` sets the exact choice and `--agents none` removes all; unknown names and a bare call without a terminal exit 2. After installing it SHALL print what to type in each chosen agent.

#### Scenario: Choice without a terminal

- **GIVEN** no terminal
- **WHEN** the user runs `ai-specs setup --agents claude,pi`
- **THEN** exactly claude and pi have the skill and the text to type in each is printed

#### Scenario: Bare call without a terminal

- **GIVEN** no terminal
- **WHEN** the user runs `ai-specs setup`
- **THEN** it exits 2, names `--agents` and writes nothing

### Requirement: One copy per place agents read

Each chosen agent SHALL get a copy in its own skills folder, except that when codex is chosen its folder `~/.agents/skills` serves every other chosen agent but claude and antigravity, which always get their own copy. Destinations MUST be recomputed on every choice. When a folder that holds a copy is also read by agents that were not chosen, setup SHALL say so.

#### Scenario: Codex serves the others

- **GIVEN** pi chosen with its own copy
- **WHEN** the choice becomes codex and pi
- **THEN** only `~/.agents/skills` holds a copy and the other agents that read it are named

### Requirement: Only what setup wrote is changed

Copies SHALL be plain files recorded in `<AI_SPECS_HOME>/setup.json` with path, CLI version and sha256, written atomically, and that file MUST NOT make the installed checkout dirty. A copy edited by hand MUST NOT be overwritten or deleted; when its agent is removed it is left and forgotten. A skill folder or symlink that setup did not create MUST be left, with a warning and exit 1; a plain folder whose `SKILL.md` is identical is taken over. Removal deletes only the `SKILL.md` and the folder when empty. A damaged `setup.json` stops setup with nothing changed.

#### Scenario: Hand-edited copy

- **GIVEN** a copy the user edited
- **WHEN** setup, upgrade or removal runs
- **THEN** the file keeps the user's text and its path is named

#### Scenario: Folder that is not ours

- **GIVEN** an `ai-specs` skill folder setup did not create, with other content
- **WHEN** its agent is chosen
- **THEN** it is left as it is and setup exits 1

### Requirement: Upgrade and the installer renew the copies

After a successful upgrade the new binary SHALL renew the recorded copies that nobody edited, without asking; a failure is a warning. Without `setup.json` nothing happens. `install.sh` SHALL open the list when there is a terminal and setup never ran, renew when it did, and otherwise print `ai-specs setup`. `AI_SPECS_NO_SETUP=1` skips this, and it MUST NOT fail the installation.

#### Scenario: Install without a terminal

- **GIVEN** no terminal
- **WHEN** install.sh runs
- **THEN** no skill is installed and the command `ai-specs setup` is printed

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

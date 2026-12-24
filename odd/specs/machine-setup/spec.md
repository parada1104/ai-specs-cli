# machine-setup Specification

## Requirements

### Requirement: The user chooses which agents get the skill

`ai-specs setup` SHALL install one global skill named `ai-specs` in the agents the user chooses among claude, codex, pi, omp, opencode, cursor, gemini, copilot and antigravity. The choice MUST be independent of a project's `[agents].enabled`, and neither list is copied into the other. On a terminal it SHALL offer the agents detected on the machine and the ones already chosen, with nothing checked the first time and the current choice checked afterwards; Esc changes no agent, and is remembered as an answer; Ctrl-C stops the command with exit 130, changes nothing and leaves the question open. With no key pressed for a minute the list MUST close by itself, change nothing and leave the question open, so nothing waits forever for a person. Without a terminal, `--agents <list>` sets the exact choice and `--agents none` removes all; unknown names and a bare call without a terminal exit 2. After installing it SHALL print what to type in each chosen agent to set up or reconfigure a project.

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

After a successful upgrade the new binary SHALL renew the recorded copies that nobody edited, without asking; a failure is a warning. Without `setup.json` nothing happens. `install.sh` SHALL open the list when there is a terminal and setup never ran, renew when it did, and otherwise print `ai-specs setup`. `AI_SPECS_NO_SETUP=1` skips the installer part, and it MUST NOT fail the installation.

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

### Requirement: Whoever comes from an older version is asked once

The `upgrade` of 1.0.1 and older never runs the binary it installs, so the question cannot appear there. In the standard installation (`~/.ai-specs`), when setup never got an answer and a supported agent is on the machine, the first of `sync`, `init`, `doctor`, `upgrade`, `recipe add|remove|list`, `configure-recipes` or the hub that runs on a terminal SHALL open the setup list with nothing checked, say how to start the skill in each chosen agent, and then do what was asked, with the same exit code. Any answer, also none or Esc, is the last time it asks. Ctrl-C at the list MUST also stop the command that was asked for.

Without a terminal, or when an agent runs the command, it MUST NOT ask or fail: `sync`, `init` and `doctor` print one line on stderr with `ai-specs setup`, and the question stays open. Neither the list nor the line may appear in hooks (`sync --worktree-bootstrap` included), gates, MCP servers, `version`, help, `--dry-run` or JSON output, nor with `AI_SPECS_NO_SETUP=1`. The guide and the global skill SHALL tell agents to set that variable and never to answer the list.

#### Scenario: First command after upgrading from 1.0.1

- **GIVEN** a machine upgraded from 1.0.1 by its own `upgrade`, with claude installed
- **WHEN** the user runs `ai-specs sync` on a terminal and chooses claude
- **THEN** claude has the skill, `/ai-specs init` is printed and the project is synced
- **AND** the next command does not ask

#### Scenario: The user wants none

- **GIVEN** the same machine
- **WHEN** the user confirms with nothing checked, or presses Esc
- **THEN** no skill is installed, the command goes on and nothing asks again

#### Scenario: Nobody to answer

- **GIVEN** the same machine
- **WHEN** `ai-specs sync` runs without a terminal, or inside an agent
- **THEN** it does its work, names `ai-specs setup` on stderr, and a later command on a terminal asks

#### Scenario: A terminal with nobody behind

- **GIVEN** the same machine and a simulated terminal where no key arrives
- **WHEN** `ai-specs sync` opens the list
- **THEN** after a minute it closes the list, syncs, and the question stays open

#### Scenario: Ctrl-C at the list

- **GIVEN** the same machine
- **WHEN** `ai-specs sync` opens the list and the user presses Ctrl-C
- **THEN** it exits 130 without syncing, and a later command asks

#### Scenario: A new worktree

- **GIVEN** the same machine and a project with `worktree-flow`
- **WHEN** `git worktree add` runs the post-checkout hook
- **THEN** nothing about setup is printed

# Delta: machine-setup

## MODIFIED Requirements

### Requirement: The user chooses which agents get the skill

`ai-specs setup` SHALL install one global skill named `ai-specs` in the agents the user chooses among claude, codex, pi, omp, opencode, cursor, gemini, copilot and antigravity. The choice MUST be independent of a project's `[agents].enabled`, and neither list is copied into the other. On a terminal it SHALL offer the agents detected on the machine and the ones already chosen, with nothing checked the first time and the current choice checked afterwards; cancelling changes no agent, and is remembered as an answer. With no key pressed for a minute the list MUST close by itself, change nothing and leave the question open, so nothing waits forever for a person. Without a terminal, `--agents <list>` sets the exact choice and `--agents none` removes all; unknown names and a bare call without a terminal exit 2. After installing it SHALL print what to type in each chosen agent to set up or reconfigure a project.

#### Scenario: Choice without a terminal

- **GIVEN** no terminal
- **WHEN** the user runs `ai-specs setup --agents claude,pi`
- **THEN** exactly claude and pi have the skill and the text to type in each is printed

#### Scenario: Bare call without a terminal

- **GIVEN** no terminal
- **WHEN** the user runs `ai-specs setup`
- **THEN** it exits 2, names `--agents` and writes nothing

### Requirement: Upgrade and the installer renew the copies

After a successful upgrade the new binary SHALL renew the recorded copies that nobody edited, without asking; a failure is a warning. Without `setup.json` nothing happens. `install.sh` SHALL open the list when there is a terminal and setup never ran, renew when it did, and otherwise print `ai-specs setup`. `AI_SPECS_NO_SETUP=1` skips the installer part, and it MUST NOT fail the installation.

#### Scenario: Install without a terminal

- **GIVEN** no terminal
- **WHEN** install.sh runs
- **THEN** no skill is installed and the command `ai-specs setup` is printed

## ADDED Requirements

### Requirement: Whoever comes from an older version is asked once

The `upgrade` of 1.0.1 and older never runs the binary it installs, so the question cannot appear there. In the standard installation (`~/.ai-specs`), when setup never got an answer and a supported agent is on the machine, the first of `sync`, `init`, `doctor`, `upgrade`, `recipe add|remove|list`, `configure-recipes` or the hub that runs on a terminal SHALL open the setup list with nothing checked, say how to start the skill in each chosen agent, and then do what was asked, with the same exit code. Any answer, also none or cancel, is the last time it asks.

Without a terminal, or when an agent runs the command, it MUST NOT ask or fail: `sync`, `init` and `doctor` print one line on stderr with `ai-specs setup`, and the question stays open. It MUST NOT appear in hooks, gates, MCP servers, `version`, help, `--dry-run` or JSON output, nor with `AI_SPECS_NO_SETUP=1`. The guide and the global skill SHALL tell agents to set that variable and never to answer the list.

#### Scenario: First command after upgrading from 1.0.1

- **GIVEN** a machine upgraded from 1.0.1 by its own `upgrade`, with claude installed
- **WHEN** the user runs `ai-specs sync` on a terminal and chooses claude
- **THEN** claude has the skill, `/ai-specs init` is printed and the project is synced
- **AND** the next command does not ask

#### Scenario: The user wants none

- **GIVEN** the same machine
- **WHEN** the user confirms with nothing checked, or cancels
- **THEN** no skill is installed, the command goes on and nothing asks again

#### Scenario: Nobody to answer

- **GIVEN** the same machine
- **WHEN** `ai-specs sync` runs without a terminal, or inside an agent
- **THEN** it does its work, names `ai-specs setup` on stderr, and a later command on a terminal asks

#### Scenario: A terminal with nobody behind

- **GIVEN** the same machine and a simulated terminal where no key arrives
- **WHEN** `ai-specs sync` opens the list
- **THEN** after a minute it closes the list, syncs, and the question stays open

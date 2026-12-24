# project-init Specification

## Requirements

### Requirement: init asks only for the project name and its agents

On a terminal, when `ai-specs/ai-specs.toml` does not exist, `ai-specs init` MUST ask at most two
things: the project name (default: the folder name; not asked with `--name`) and the agents (not
asked with `--agents`). It MUST NOT ask or offer anything about topology, recipes, environment
variables, the gateway or the vault. `--tui` asks both questions and `--no-tui` asks none.
Cancelling MUST write nothing and exit 1. Choosing no agent MUST be accepted and reported.
The agents pre-checked MUST come only from files in the repository, never from the machine.

#### Scenario: Agents are detected from the repository

- **GIVEN** a new project with a `.codex/` directory
- **WHEN** `ai-specs init` asks for the agents
- **THEN** only `codex` is pre-checked

#### Scenario: Both answers given by flags

- **WHEN** `ai-specs init --name app --agents claude` runs on a terminal
- **THEN** no question is asked

### Requirement: init accepts --agents

`--agents a,b` (or `--agents=a,b`) MUST accept only supported agent names and drop duplicates. An
unknown or empty value MUST exit 2, name the valid agents and write nothing. A run that neither asks
nor receives `--agents` MUST enable `claude`, `cursor` and `opencode` and say that `--agents`
chooses them. An existing manifest is never rewritten; a `--name` or `--agents` given over one MUST
be reported as not applied.

#### Scenario: Unknown agent

- **WHEN** `ai-specs init --agents claude,vim` runs
- **THEN** it exits 2 and the project is unchanged

### Requirement: init ends with the handoff to the agent

`init` MUST warn about each regular (non-symlink) instruction file of an enabled agent that
`sync` links to `AGENTS.md`, and MUST end with one instruction: open the agent in the folder and
type what starts the global skill, for each project agent that has it, or tell the agent to run
`ai-specs guide init` when none has it.

#### Scenario: Regular CLAUDE.md

- **GIVEN** a regular `CLAUDE.md` and `claude` enabled
- **WHEN** `ai-specs init` runs
- **THEN** it names `CLAUDE.md`, says sync stops there and points to the agent guide

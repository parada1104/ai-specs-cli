# agent-guide Specification

## Requirements

### Requirement: The CLI serves the instructions an agent follows

`ai-specs guide <topic>` SHALL print the instructions for that topic from the binary, so
they match the installed version. Without a topic it SHALL list them. It SHALL write
nothing, and an unknown topic SHALL exit 2 with the list.

#### Scenario: an agent asks for a topic
- **WHEN** `ai-specs guide recipes` runs
- **THEN** it prints the recipes instructions and exits 0

#### Scenario: a guide names a command
- **GIVEN** any guide text
- **THEN** every `ai-specs` command it names exists in the same binary

### Requirement: The setup guide starts from the state of the repository

`ai-specs guide init` and `ai-specs guide brief` SHALL first print what the CLI knows about
the project: uncommitted changes, whether it is initialized, its agents and recipes, who
maintains `AGENTS.md` and the lines only that file has, and regular files at paths sync
links.

#### Scenario: a repository that is not initialized
- **GIVEN** a repository with a hand-written `AGENTS.md` and no manifest
- **WHEN** `ai-specs guide init` runs
- **THEN** it says that the project is not initialized and that `AGENTS.md` is hand-written
- **AND** no file is created

### Requirement: The user decides about the setup and about AGENTS.md

The guide SHALL tell the agent to ask with its own question tool, at most three questions
per round, to write nothing before the user approves one plan, and to treat an automatic or
timed-out answer as no answer. For a hand-written `AGENTS.md` it SHALL tell the agent to ask
the user, in the setup and in every later sync, and to give the user the adoption command
instead of running it.

#### Scenario: AGENTS.md was written by hand
- **WHEN** the agent follows the guide
- **THEN** it shows where each line would go and asks
- **AND** the user runs `ai-specs sync --adopt-brief`

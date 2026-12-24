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

### Requirement: No instruction is out of reach while it moves

For a regular `CLAUDE.md`, or another file at a path sync links to `AGENTS.md`, the guide
SHALL tell the agent not to remove it until each of its lines can be read in `AGENTS.md` or
in the skill it was moved to, and to ask first. While `AGENTS.md` is hand-written, the lines
SHALL go to `AGENTS.md` itself, because `[brief]` does not reach it. When `AGENTS.md` is a
link to one of those files, the guide SHALL say so and have the agent turn the link around
before anything is removed. `sync` and `ai-specs doctor` SHALL NOT tell anyone to delete such
a file without moving its lines first, and when `AGENTS.md` is a link to it they SHALL give
the command that turns the link around instead. No message SHALL tell anyone to delete what
ai-specs did not write.

#### Scenario: CLAUDE.md and AGENTS.md are both hand-written
- **GIVEN** a rule that only `CLAUDE.md` has
- **WHEN** the agent follows the guide
- **THEN** the rule is in `AGENTS.md` before `CLAUDE.md` is removed
- **AND** `ai-specs brief check` lists it until it has a place in the manifest

#### Scenario: AGENTS.md is a link to CLAUDE.md
- **GIVEN** `AGENTS.md` is a symlink to `CLAUDE.md`
- **WHEN** `ai-specs guide init` runs
- **THEN** it reports the link and where it points
- **AND** following it leaves the rules in a regular `AGENTS.md`
- **AND** `sync` and `ai-specs doctor` give `rm AGENTS.md && mv CLAUDE.md AGENTS.md`

### Requirement: Only the user runs the adoption

Every text an agent reads about adopting `AGENTS.md` SHALL say that the agent does not run
`ai-specs sync --adopt-brief`, not even after a yes: it gives the command to the user and
waits. This covers the guides, the global skill, the notice of a preserved file, a refused
adoption and `ai-specs doctor`.

#### Scenario: the user agrees to the adoption
- **GIVEN** a hand-written `AGENTS.md` and a user who accepts that ai-specs maintains it
- **WHEN** the agent follows the guide
- **THEN** it shows the command, ends its turn and does not run it

### Requirement: The guide finds the project from a subfolder

In a folder without a manifest whose git repository has one above it, `ai-specs guide init` and
`ai-specs guide brief` SHALL name the configured folder and say not to run `init` there.

#### Scenario: a subfolder of a configured project
- **GIVEN** a configured repository and its folder `web/`
- **WHEN** `ai-specs guide init web` runs
- **THEN** it names the folder that has `ai-specs/ai-specs.toml`

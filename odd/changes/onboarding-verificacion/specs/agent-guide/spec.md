# Delta: agent-guide

## MODIFIED Requirements

### Requirement: No instruction is out of reach while it moves

For a regular `CLAUDE.md`, or another file at a path sync links to `AGENTS.md`, the guide
SHALL tell the agent not to remove it until each of its lines can be read in `AGENTS.md` or
in the skill it was moved to, and to ask first. While `AGENTS.md` is hand-written, the lines
SHALL go to `AGENTS.md` itself, because `[brief]` does not reach it. When `AGENTS.md` is a
link to one of those files, the guide SHALL say so and have the agent turn the link around
before anything is removed. `sync` and `ai-specs doctor` SHALL NOT tell anyone to delete such
a file without moving its lines first.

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

## ADDED Requirements

### Requirement: The guide finds the project from a subfolder

In a folder without a manifest whose git repository has one above it, `ai-specs guide init` and
`ai-specs guide brief` SHALL name the configured folder and say not to run `init` there.

#### Scenario: a subfolder of a configured project
- **GIVEN** a configured repository and its folder `web/`
- **WHEN** `ai-specs guide init web` runs
- **THEN** it names the folder that has `ai-specs/ai-specs.toml`

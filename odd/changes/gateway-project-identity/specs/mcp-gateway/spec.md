## ADDED Requirements

### Requirement: A project name belongs to one project per gateway

Gateway objects are named after `[project].name`. The description of each server that
`ai-specs sync` registers SHALL also identify its project with two hashes, never a
path or URL: the `origin` remote and the repository location, each with the project's
path inside the repository. When both origins are known, the row belongs to the
project if they match; otherwise, if the locations match.

When the name, or the name of a server it declares, belongs to another project, sync
MUST exit non-zero before any write to the gateway and MUST say how to fix it.
`ai-specs doctor` MUST warn when the project name belongs to another project.

Servers registered by a release without identity have an unknown owner: sync MUST
adopt those the project declares, and MUST NOT delete the others, only warn. Servers this
project registered under a former name MUST be named and kept. Sync MUST name every
server it deletes.

#### Scenario: Two folders with the same name

- **GIVEN** `~/demo` registered in the gateway and another project in `~/other/demo`
- **WHEN** `ai-specs sync` runs in `~/other/demo`
- **THEN** it exits non-zero, names `[project].name`, and no server, namespace or endpoint changes

#### Scenario: Another project at a reused path

- **GIVEN** a registered project whose folder was replaced by another with a different `origin` and the same name
- **WHEN** `ai-specs sync` runs there
- **THEN** it exits non-zero and no server is deleted

#### Scenario: Worktree or clone of the same repository

- **GIVEN** a registered project, and a linked worktree or a second clone with the same `origin`
- **WHEN** `ai-specs sync` runs there
- **THEN** it exits 0 and does not rewrite the servers

#### Scenario: Server of an earlier version that nobody declares

- **GIVEN** a server registered by 1.0.0 under this name that the project does not declare
- **WHEN** `ai-specs sync` runs
- **THEN** the server stays registered and a warning names it

# release-materialization Specification

## Purpose

Define the isolated clean-materialization gate that must pass before a
release candidate is considered publishable. This repository's own dogfood
`ai-specs/` state is not release evidence.

## Requirements

### Requirement: Isolated consumer project is the evidence surface

Release-candidate materialization evidence SHALL come from an isolated
temporary consumer project synced with the in-tree CLI
(`AI_SPECS_HOME` pointing at the candidate tree). The candidate
repository's committed dogfood lock, generated adapters, and
`AGENTS.md` SHALL NOT be treated as that evidence.

#### Scenario: Isolated project is the inspected surface

- **GIVEN** a release-candidate tree with a stale dogfood
  `.ai-specs.lock` `[meta].cli_version`
- **WHEN** the clean-materialization gate runs
- **THEN** it MUST init and sync a temporary project, not this
  repository's `ai-specs/` directory
- **AND** it MUST NOT rewrite or commit the candidate's dogfood lock
  as part of passing the gate

### Requirement: Lock version matches the candidate VERSION

After isolated `init` + `sync`, the temporary project's
`.ai-specs.lock` `[meta].cli_version` SHALL equal the candidate
repository `VERSION` file.

#### Scenario: Fresh sync stamps the candidate version

- **GIVEN** repository `VERSION` is `0.22.0`
- **WHEN** isolated `init` and `sync` complete against that tree
- **THEN** the temporary lock `[meta].cli_version` MUST be `0.22.0`

### Requirement: Doctor is ERROR-free after isolated sync

`ai-specs doctor` on the isolated project SHALL exit 0 and SHALL NOT
report `ERROR` checks. `WARN` checks MAY remain when they are
documented as non-blocking (for example missing optional host tools).

#### Scenario: Healthy isolated project exits zero

- **GIVEN** isolated `sync` completed for the representative consumer
  manifest
- **WHEN** `ai-specs doctor` runs on that temporary project
- **THEN** the command MUST exit `0`
- **AND** the report MUST contain no `ERROR` lines

### Requirement: Generated adapters match enabled agents

Isolated `sync` SHALL materialize the expected generated outputs for
every agent enabled in the representative consumer manifest.

#### Scenario: Enabled agent outputs are present

- **GIVEN** the isolated manifest enables `claude`, `cursor`,
  `opencode`, `pi`, and `omp`
- **WHEN** isolated `sync` completes
- **THEN** each enabled agent's expected generated outputs MUST exist
  (instruction, skills, and commands paths; MCP adapter files only
  when the manifest declares `[mcp.*]`)
- **AND** `AGENTS.md` MUST exist in the temporary project

### Requirement: Catalog and cache reconcile without in-project leftovers

Isolated `sync` SHALL populate CLI-bundled skills and commands through
the cache layout. It SHALL NOT leave CLI-bundled skill copies under
the temporary `ai-specs/skills/`.

#### Scenario: Bundled skills stay out of the local skill tree

- **GIVEN** isolated `sync` has run
- **WHEN** the temporary `ai-specs/skills/` directory is inspected
- **THEN** it MUST NOT contain CLI-bundled skill ids such as
  `harness-lifecycle` or `skill-creator`
- **AND** those ids MUST resolve from the cache / bundled-skill tier

### Requirement: Worktree gate evidence comes from the candidate CLI

The worktree gate SHALL ship within the candidate CLI and use the CLI's
`bin/SHA256SUMS` release trust root. Isolated materialization SHALL NOT
require a separate gate asset, digest manifest, or published GitHub release.

#### Scenario: Isolated worktree-flow sync wires the CLI-served gate

- **GIVEN** the isolated manifest enables `worktree-flow` and the candidate
  CLI is available at `$AI_SPECS_HOME/dist/ai-specs`
- **WHEN** isolated `sync` completes with `AI_SPECS_GATE_OFFLINE=1`
- **THEN**
  `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` MUST NOT exist
- **AND** `.claude/settings.json` MUST exist and wire the CLI-served worktree
  gate hook
- **AND** the candidate CLI's `worktree-gate --selftest` MUST pass
- **AND** sync MUST NOT acquire a separate gate binary

### Requirement: Drift is a product defect

If isolated materialization, doctor, adapter, cache, lock, gate selftest, or
CLI SHA256SUMS evidence fails, the failure SHALL be fixed in product
code, catalog, or tests. Refreshing this repository's dogfood lock
or generated files SHALL NOT be used to make the gate pass.

#### Scenario: Stale dogfood lock does not pass the gate

- **GIVEN** the candidate dogfood lock still reads `0.21.0`
- **AND** isolated sync stamps `0.22.0` on the temporary project
- **WHEN** the gate is evaluated
- **THEN** the isolated result MUST be the pass/fail signal
- **AND** the dogfood lock MUST remain unchanged

### Requirement: Asset roots exclude nested Go modules

The `bin/SHA256SUMS` trust-root rule SHALL grade only files that `go:embed` can
actually embed. A file under a declared asset root (`asset_roots`) SHALL be
exempt only when a directory between that root and the file carries its own
`go.mod` in the BASE revision of the diff (`git merge-base <base> HEAD`),
matched case-sensitively on the tree path: `go:embed` structurally excludes
nested Go modules, so such a file can never reach the binary and no digest can
exist for it. A `go.mod` in the working tree, or one added or deleted by the
same diff, SHALL never exempt any path; an added or deleted `go.mod` under an
asset root is itself an asset change. A path with a `..` segment SHALL never be
exempt. Every other file under an asset root SHALL still require the
regenerated sums in the same commit.

#### Scenario: A changed nested-module file needs no trust-root change

- **GIVEN** a branch that changes a file under `catalog/recipes/worktree-flow/gate/`
- **AND** that directory carries its own `go.mod` in the base revision
- **WHEN** the premerge guardian grades the branch
- **THEN** no `bin/SHA256SUMS` change is demanded for that path

#### Scenario: A changed catalog asset still demands the sums

- **GIVEN** a branch that changes `catalog/recipes/jinna-mcp-recipe/recipe.toml`
- **AND** no base-revision `go.mod` sits between `catalog/` and that file
- **WHEN** the premerge guardian grades the branch
- **THEN** the branch is blocked until `bin/SHA256SUMS` is regenerated in the
  same commit

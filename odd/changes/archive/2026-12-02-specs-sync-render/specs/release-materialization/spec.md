## MODIFIED Requirements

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

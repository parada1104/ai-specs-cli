## MODIFIED Requirements

### Requirement: refresh-bundled literacy matches cache flatten

The `harness-lifecycle` bundled skill SHALL document that CLI-bundled skills are
flattened into `{cache}/.bundled/skills/` on init/sync and are not copied into
`ai-specs/skills/`. The standalone `ai-specs refresh-bundled` verb is a
compatibility no-op. The skill SHALL NOT describe `.new` sidecars for
bundled-skill refresh.

#### Scenario: Skill text describes cache flatten

- **GIVEN** `bundled-skills/harness-lifecycle/SKILL.md`
- **WHEN** an agent reads the refresh-bundled section
- **THEN** it explains cache flatten / no in-project materialization
- **AND** it does not instruct reviewers to resolve `SKILL.md.new` for bundled skills

### Requirement: Playbook commands stay aligned with the public CLI

Referenced `ai-specs <subcommand>` invocations in the three literacy skills MUST
correspond to subcommands advertised by the `ai-specs help` output (or aliases
explicitly documented there, e.g. `add-dep`).

#### Scenario: Unknown subcommand references fail CI

- **GIVEN** the three harness literacy `SKILL.md` files
- **WHEN** the literacy alignment test runs
- **THEN** every extracted `ai-specs <cmd>` token MUST be in the known public
  command set derived from the `ai-specs help` output

## REMOVED Requirements

### Requirement: Refresh-bundled materializes literacy skills into projects

Removed: `init` and `sync` only flatten CLI-bundled skills into
`{cache}/.bundled/skills/`; nothing is copied into `ai-specs/skills/<name>/` and
no `.new` sidecar is written.

# harness-cli-literacy Specification

## Purpose

Document always-on harness CLI literacy skills shipped by the CLI.

## Requirements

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

### Requirement: Always-on bundled literacy skills

The CLI installation MUST ship three literacy skills under `bundled-skills/`:

- `harness-lifecycle`
- `harness-recipes`
- `harness-skills-deps`

Each MUST include a valid `SKILL.md` that satisfies the skill frontmatter
contract (`metadata.scope` includes `root`, and intent-specific
`metadata.auto_invoke` phrases).

#### Scenario: Bundled skill directories exist

- GIVEN a normal CLI checkout / install tree
- WHEN `bundled-skills/` is inspected
- THEN directories `harness-lifecycle`, `harness-recipes`, and `harness-skills-deps`
  MUST each contain a `SKILL.md`

#### Scenario: Frontmatter is sync-valid

- GIVEN each harness literacy `SKILL.md`
- WHEN skill frontmatter validation runs
- THEN validation MUST succeed for `scope` and `auto_invoke`

---

### Requirement: Domain coverage across the three skills

Together, the three skills MUST provide operating guidance for the public
command surface:

- lifecycle: `init`, `sync`, `sync-agent`, `refresh-bundled`, `doctor`,
  `upgrade`, `hub`, and `configure-recipes` as a lifecycle step
- recipes: `recipe list`, `recipe add`, `recipe init`, and recipe-oriented
  `configure-recipes`
- skills/deps: local skill creation posture (cross-link `skill-creator`),
  `skills add`, `skills list`, `skills remove`, `add-dep`, and cross-link
  `skill-sync`

Guidance MUST emphasize order-of-ops and pitfalls, not a dump of README text.

#### Scenario: Recipe add flow is documented

- GIVEN `harness-recipes/SKILL.md`
- WHEN an agent follows the skill for installing a catalog recipe
- THEN the skill MUST describe the sequence `recipe add` → (optional)
  `recipe init` / `configure-recipes` → `sync`

#### Scenario: External dep install is documented

- GIVEN `harness-skills-deps/SKILL.md`
- WHEN an agent follows the skill for adding an external skill dependency
- THEN the skill MUST document `skills add` / `add-dep` and that sync follows

#### Scenario: Sync/doctor lifecycle is documented

- GIVEN `harness-lifecycle/SKILL.md`
- WHEN an agent follows the skill after manifest changes
- THEN the skill MUST document `sync` and `doctor` as primary verification ops

---

### Requirement: Path resolution is a footnote, not a project bin

Literacy skills MUST NOT introduce a per-project `ai-specs/bin/ai-specs` shim as the
delivery mechanism. They MAY include a one-line path-resolution footnote using
`command -v ai-specs` with fallback to
`${AI_SPECS_HOME:-$HOME/.ai-specs}/bin/ai-specs`.

#### Scenario: No literacy shim under ai-specs/bin

- GIVEN this change's deliverables
- WHEN the repository and recipe templates are inspected for literacy delivery
- THEN there MUST NOT be a new template or materializer that writes
  `ai-specs/bin/ai-specs` solely to teach CLI location

---

### Requirement: Playbook commands stay aligned with the public CLI

Referenced `ai-specs <subcommand>` invocations in the three literacy skills MUST
correspond to subcommands advertised by the `ai-specs help` output (or aliases
explicitly documented there, e.g. `add-dep`).

#### Scenario: Unknown subcommand references fail CI

- **GIVEN** the three harness literacy `SKILL.md` files
- **WHEN** the literacy alignment test runs
- **THEN** every extracted `ai-specs <cmd>` token MUST be in the known public
  command set derived from the `ai-specs help` output

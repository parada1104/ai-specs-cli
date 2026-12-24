## MODIFIED Requirements

### Requirement: Natural-language entry to assisted configure

The harness SHALL provide an agent-facing assisted recipe configuration flow
reachable from natural-language intent (via the `ai-specs` skill and `ai-specs guide recipes`
and/or documented entry phrases). The flow SHALL identify target recipe id(s)
from user language, using `ai-specs recipe list` (or equivalent) when the id is
ambiguous.

#### Scenario: Clear recipe intent

- **GIVEN** a user request that names or uniquely implies a catalog recipe
  (e.g. configure worktree-flow for this repo)
- **WHEN** the assisted configure flow starts
- **THEN** the agent SHALL select that recipe id without requiring the user to
  edit TOML by hand

#### Scenario: Ambiguous recipe intent

- **GIVEN** a user request that could match multiple recipes
- **WHEN** the assisted configure flow starts
- **THEN** the agent SHALL disambiguate using catalog/list state before applying
  any manifest mutation

### Requirement: Documentation and validation coverage

The assisted configure behavior SHALL be documented in `ai-specs guide recipes`
and/or project docs, including the two evidence tiers and how to run each, and
SHALL be covered by the repository's existing validation conventions.

#### Scenario: The guide documents the flow

- **GIVEN** the recipes guide
- **WHEN** an agent follows it to configure a recipe
- **THEN** the guide SHALL describe the inspect → recommend → apply →
  sync/verify → report sequence
- **AND** SHALL state the approval gate, preserve-config/overrides, and
  no-secret-literal rules

#### Scenario: Validation conventions exercised

- **GIVEN** the change's tests for this capability
- **WHEN** `./tests/run.sh` and `./tests/validate.sh` run in apply/verify
- **THEN** they SHALL pass with the new coverage included

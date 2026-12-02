# Delta for recipe-init-contract

## MODIFIED Requirements

### Requirement: Read-only init runtime

The `ai-specs recipe init` verb (the Go `internal/recipe/init.go`) SHALL remain read-only with respect to project state. Neither SHALL modify `ai-specs/ai-specs.toml`, materialize primitives, nor invoke `sync`. All writes SHALL be performed by the agent following the `init.md` contract, subject to human review.

#### Scenario: Init command does not modify manifest

- **WHEN** `ai-specs recipe init <id>` runs
- **THEN** `ai-specs/ai-specs.toml` SHALL remain byte-identical to its pre-run state
- **AND** no files under `ai-specs/recipes/<id>/` SHALL be created or modified

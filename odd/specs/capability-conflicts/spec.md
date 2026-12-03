# capability-conflicts Specification

## Purpose

Define how the sync pipeline detects and reports conflicts when multiple enabled recipes declare the same capability.

## Requirements

### Requirement: Conflict detection for ambiguous capability bindings

If two or more enabled recipes declare the same capability and no explicit `[[bindings]]` entry binds it, the ambiguity SHALL be a warning, not an error: sync SHALL emit a warning naming the capability and all of its providers, SHALL NOT auto-bind the capability, and SHALL NOT fail. Sync SHALL fail on a capability conflict only when two explicit `[[bindings]]` tables bind the same capability (a duplicate explicit binding).

#### Scenario: Auto-bind ambiguity prevents binding with warning
- **GIVEN** two enabled recipes both declare the `"tracker"` capability
- **AND** the manifest contains no explicit `[[bindings]]` for `"tracker"`
- **WHEN** sync attempts to resolve bindings
- **THEN** auto-bind SHALL NOT occur due to ambiguity
- **AND** sync SHALL emit a warning naming the `"tracker"` capability and all providers, both conflicting recipes in this case
- **AND** sync SHALL NOT fail due to the unresolved ambiguity

#### Scenario: Explicit binding resolves ambiguity
- **GIVEN** two enabled recipes both declare the `"tracker"` capability
- **AND** the manifest contains `[[bindings]]` with `capability = "tracker"` and `recipe = "trello-pm"`
- **WHEN** sync resolves bindings
- **THEN** sync SHALL bind `"tracker"` to `"trello-pm"`
- **AND** sync SHALL NOT emit an ambiguity warning for `"tracker"`
- **AND** sync SHALL NOT fail
- **AND** the other recipe SHALL NOT be considered bound to `"tracker"`

#### Scenario: No conflict when only one recipe is enabled
- **GIVEN** two recipes declare the `"tracker"` capability
- **AND** only one of them is enabled
- **AND** the manifest contains no explicit `[[bindings]]` for `"tracker"`
- **WHEN** sync resolves bindings
- **THEN** sync SHALL auto-bind `"tracker"` to the enabled recipe
- **AND** sync SHALL NOT fail

#### Scenario: Duplicate explicit binding fails
- **GIVEN** the manifest contains two `[[bindings]]` tables with `capability = "tracker"`
- **WHEN** sync resolves bindings
- **THEN** sync SHALL fail with the error `duplicate explicit binding for capability 'tracker'`

### Requirement: Conflict detection ordering

Capability binding resolution SHALL occur before primitive conflict detection, primitive materialization, and hook execution.

#### Scenario: Duplicate explicit binding prevents materialization
- **GIVEN** the manifest contains a duplicate explicit binding for a capability
- **WHEN** sync runs
- **THEN** binding resolution SHALL run first and sync SHALL fail
- **AND** no primitives from any enabled recipe SHALL be materialized

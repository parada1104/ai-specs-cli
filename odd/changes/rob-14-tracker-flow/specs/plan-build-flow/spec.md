## MODIFIED Requirements

### Requirement: Archive channel degradation

The automatic close step SHALL gracefully no-op vault and tracker outputs when
integrations are absent, while still completing the change-folder close.

#### Scenario: Close without vault/tracker recipes

- GIVEN neither `vault-canonical-store` nor `tracker-flow` is enabled
- WHEN the close step runs
- THEN it emits a note that vault/tracker output was skipped
- AND the change folder still closes successfully

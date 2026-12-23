## MODIFIED Requirements

### Requirement: Registration closes with the first administrator

A signed-in MetaMCP user can create stdio servers, which run commands. When
`ai-specs gateway up` creates the administrator, when a first boot finds no endpoint
key yet, and on every first boot of the local runtime, it MUST disable registration
through the form and through SSO before it creates the endpoint key. If that fails,
the command MUST exit non-zero, say registration is open and stop the gateway it
started, container or local, so that the next `gateway up` tries again.

#### Scenario: Anonymous sign-up after gateway up

- **GIVEN** `ai-specs gateway up` created the administrator
- **WHEN** someone without a session posts to `/api/auth/sign-up/email`
- **THEN** no account is created

#### Scenario: Closing registration failed on the first boot

- **GIVEN** a container whose administrator exists and whose registration could not be closed
- **WHEN** `ai-specs gateway up` runs again
- **THEN** it closes registration before it creates the endpoint key

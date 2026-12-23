## MODIFIED Requirements

### Requirement: The container runtime checks the host before acting

`ai-specs gateway up` with `runtime = "container"` MUST tell apart a missing Docker,
a missing Compose v2 and a daemon that does not answer. The default image is a release
of the ai-specs fork pinned by tag, digest and the platforms it is published for, which
MUST include linux/amd64 and linux/arm64. When the Docker server has
another architecture, the command MUST fail before it writes, installs or pulls
anything, and MUST name the cause and the alternatives. An image set in
`config.image` is not blocked.

#### Scenario: Intel and ARM servers

- **GIVEN** no `config.image` and a Docker server on amd64 or arm64
- **WHEN** `ai-specs gateway up` runs
- **THEN** it starts the pinned image for that architecture

#### Scenario: Architecture without a published image

- **GIVEN** a Docker server on an architecture the pinned image is not published for, such as riscv64
- **WHEN** `ai-specs gateway up` runs
- **THEN** it exits non-zero, names both architectures and leaves no file, container or image behind

### Requirement: Registration closes with the first administrator

A signed-in MetaMCP user can create stdio servers, which run commands. When
`ai-specs gateway up` creates the administrator, when a first boot finds no endpoint
key yet, and on every first boot of the local runtime, it MUST disable registration
through the form and through SSO before it creates the endpoint key. MetaMCP sets
registration from its environment on every start, so a container that `gateway up`
leaves running, `--recreate` included, MUST carry registration closed in its
environment. If closing fails,
the command MUST exit non-zero, say registration is open and stop the gateway it
started, container or local, so that the next `gateway up` tries again.

#### Scenario: Anonymous sign-up after gateway up

- **GIVEN** `ai-specs gateway up` created the administrator
- **WHEN** someone without a session posts to `/api/auth/sign-up/email`
- **THEN** no account is created

#### Scenario: Restart of the container

- **GIVEN** a container started by `ai-specs gateway up`
- **WHEN** Docker restarts it and someone without a session posts to `/api/auth/sign-up/email`
- **THEN** no account is created

#### Scenario: Closing registration failed on the first boot

- **GIVEN** a container whose administrator exists and whose registration could not be closed
- **WHEN** `ai-specs gateway up` runs again
- **THEN** it closes registration before it creates the endpoint key

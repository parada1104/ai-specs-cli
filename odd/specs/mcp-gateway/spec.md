# mcp-gateway Specification

## Requirements

### Requirement: MetaMCP is the only gateway provider

The `mcp-gateway` recipe SHALL accept only `provider = "metamcp"` and `mode =
"managed"`, both defaults. `runtime` is `container` (default), `local` or `remote`.
Any other value MUST fail `sync` with an error that names the valid ones.

#### Scenario: Unknown provider is refused

- **GIVEN** `provider = "other"`
- **WHEN** `ai-specs sync` runs
- **THEN** it exits non-zero and names `metamcp` as the valid provider

### Requirement: Retired providers keep their connection

When an enabled `[recipes.mcp-gateway]` uses `executor`, `executor-cloud`,
`composio` or `custom`, `ai-specs sync` MUST rewrite the manifest so the connection
is a plain `[mcp.<server_name>]` entry with the same URL and credential reference,
remove the recipe section and its bindings, keep comments, and print one notice. An
existing entry of that name wins. The connection rendered for each agent MUST stay
the same. A section with no `provider` counts as `executor` only when the project
shows it was used that way. When `[mcp.<server_name>]` is the user's own entry, the
lock's record of that name is not such proof: `sync` MUST leave the manifest
untouched, keep rendering that entry without MetaMCP, and warn with both ways out
(set `provider = "metamcp"` or remove the section). Paths that never write tracked files (`sync-agent`,
worktree bootstrap) MUST render the same connection without changing the manifest,
and doctor MUST say to run `ai-specs sync`. A disabled section is left untouched.

#### Scenario: Executor project keeps working

- **GIVEN** an enabled gateway with `provider = "executor"` and `auth_env = "EXECUTOR_KEY"`
- **WHEN** `ai-specs sync` runs
- **THEN** exit 0, the manifest has `[mcp.gateway]` whose header references `${EXECUTOR_KEY}` and no `[recipes.mcp-gateway]`
- **AND** one notice says the provider was retired and where the connection is now
- **AND** a second sync changes nothing

#### Scenario: Own entry and a section without provider

- **GIVEN** a synced project with its own `[mcp.gateway]`, to which `[recipes.mcp-gateway]` is added without `provider`
- **WHEN** `ai-specs sync` runs
- **THEN** exit 0, `ai-specs.toml` is byte-identical and each agent keeps the user's URL
- **AND** the warning names `provider = "metamcp"`

#### Scenario: Incomplete custom provider is not guessed

- **GIVEN** `provider = "custom"` without `url`
- **WHEN** `ai-specs sync` runs
- **THEN** it exits non-zero and `ai-specs.toml` is byte-identical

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

### Requirement: Local runtime is explicit and pinned

With `runtime = "local"`, `ai-specs gateway up` SHALL, after confirmation or
`--yes`, build MetaMCP from the pinned commit of the ai-specs fork under the CLI
home and serve it, frontend and backend, on loopback only. Node, pnpm, git and a running Postgres (URL in
`METAMCP_DATABASE_URL`) are the user's: each missing one MUST be named, and none is
installed. The database URL MUST NOT appear in arguments, output or logs, and the
processes MUST receive an allowlist of the caller's environment, not all of it.
`ai-specs gateway down` stops it.

#### Scenario: Not reachable from the network

- **GIVEN** a running local gateway
- **WHEN** another machine connects to the port in `url` or to the backend port
- **THEN** both connections are refused

#### Scenario: Missing Postgres

- **GIVEN** `runtime = "local"` and no `METAMCP_DATABASE_URL`
- **WHEN** `ai-specs gateway up` runs
- **THEN** it exits non-zero, names the variable and how to store it, and downloads nothing

#### Scenario: Exported secrets stay out

- **GIVEN** the calling shell exports a variable MetaMCP does not need
- **WHEN** the local gateway starts
- **THEN** its processes do not receive that variable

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

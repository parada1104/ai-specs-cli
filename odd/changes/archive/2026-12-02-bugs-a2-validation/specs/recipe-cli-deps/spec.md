# Delta for recipe-cli-deps

## MODIFIED Requirements

### Requirement: TTY opt-in install for known packages

On an interactive TTY, when a required `[[deps.cli]]` binary is missing or
unusable, the system SHALL resolve an install plan (`ResolvePlan` in
`internal/deps/plan.go`) and ask the user for explicit confirmation before
running any installer command. Resolvers are tried in this order:

- GitHub Release: when the dep declares `installer = "github-release"`, the plan
  is a release plan for the declared repository and release policy and the host
  OS/architecture. It carries no package-manager command; the consent preview
  describes the release, asset, destination and checksum source, and the install
  runs only after confirm
- Homebrew: `brew install <formula>` when `brew` is on PATH, the host is macOS or
  Linux, and a formula mapping exists
- apt: show `sudo apt-get install -y <package>` when `apt-get` is on PATH, the
  host is Linux, and a package mapping exists; run only after confirm
- Otherwise: guidance-only using `install_url` (no command execution)

`npx` and `bb` SHALL be guidance-only: the CLI prints the install command and never runs a package manager for them, so no blind Node or Bitbucket package install happens. Only the packages named in the static install map keep a plan.

#### Scenario: User declines install

- **GIVEN** TTY session with missing `gh` and brew available
- **WHEN** the user answers No to the install prompt
- **THEN** no installer command MUST run
- **AND** the existing configure-anyway / skip behavior MUST remain available

#### Scenario: User accepts brew install

- **GIVEN** TTY session with missing `jq` and brew available
- **WHEN** the user answers Yes to install
- **THEN** the system MUST run `brew install jq` (or equivalent mapped formula)
- **AND** MUST re-check PATH for `jq` afterward

#### Scenario: GitHub Release dep resolves to a release plan

- **GIVEN** a missing required dep that declares `installer = "github-release"`
- **WHEN** install resolution runs
- **THEN** the plan kind MUST be `github-release`
- **AND** the plan MUST be resolved before any brew or apt mapping is consulted
- **AND** the plan command MUST be empty

#### Scenario: Guidance-only for npx

- **GIVEN** TTY session with missing `npx`
- **WHEN** install resolution runs for `npx`
- **THEN** the plan MUST be guidance-only
- **AND** the system MUST NOT run `brew install node` without a separate future
  explicit design

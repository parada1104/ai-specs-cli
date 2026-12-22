# recipe-cli-deps Specification

## Purpose

Define how recipe `[[deps.cli]]` binaries are checked and optionally installed:
detection stays non-destructive by default; TTY sessions may opt in to brew/apt
install from a constrained static map; `direnv` may be offered on the env scaffold
path.

## Requirements

### Requirement: CLI dependency checks remain non-destructive by default

The system SHALL continue to detect recipe `[[deps.cli]]` binaries via PATH (and
optional version checks). Detection alone MUST NOT install software. Doctor and
non-interactive paths MUST remain check-only, except `ai-specs deps install --yes`.
Only the dependencies of the active provider and mode are checked. A tool that is
present but too old or not working MUST NOT be reported as missing.

#### Scenario: Doctor does not install

- **GIVEN** an enabled recipe requires `gh` and `gh` is missing
- **WHEN** `ai-specs doctor` runs
- **THEN** the report MUST include a WARN for the missing binary
- **AND** the system MUST NOT invoke brew, apt, or any installer

#### Scenario: Non-TTY configure does not install

- **GIVEN** stdin/stdout are not a TTY
- **AND** a required CLI dep is missing
- **WHEN** dependency handling runs
- **THEN** the system MUST NOT prompt for install
- **AND** the system MUST NOT run an installer

### Requirement: TTY opt-in install for known packages

On an interactive TTY, or with `ai-specs deps install --yes`, when a required `[[deps.cli]]` binary is missing or
unusable, the system SHALL resolve an install plan (`ResolvePlan` in
`internal/deps/plan.go`) and ask the user for explicit confirmation before
running any installer command (`--yes` is that confirmation). Resolvers are tried in this order:

- GitHub Release: when the dep declares `installer = "github-release"`, the plan
  is a release plan for the declared repository and release policy and the host
  OS/architecture. It carries no package-manager command; the consent preview
  describes the release, asset, destination and checksum source, and the install
  runs only after confirm
- Homebrew: `brew install <formula>` when `brew` is on PATH, the host is macOS or
  Linux, and a formula mapping exists
- Official release: on Linux without Homebrew, `gh`, `glab` and `jq` install a
  pinned version for amd64 or arm64 over HTTPS, checked against a pinned SHA-256,
  into `~/.local/bin`, without sudo. A file ai-specs did not install there MUST
  NOT be overwritten; that case moves on to apt
- apt: show `sudo apt-get install -y <package>` when `apt-get` is on PATH, the
  host is Linux, and a package mapping exists; run only after confirm
- Otherwise: guidance-only using `install_url` (no command execution)

Git, Node.js (`node`, `npx`) and Docker with Compose are the user's to install:
their plan SHALL be guidance-only and no package manager runs for them. Bitbucket
has no CLI: no recipe, plan, probe or guide names `bb`.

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

#### Scenario: Linux without Homebrew installs the official release

- **GIVEN** Linux without `brew` and `gh` missing
- **WHEN** the user accepts the install
- **THEN** the pinned release MUST be downloaded, its SHA-256 checked, and the binary placed in `~/.local/bin` without sudo
- **AND** a checksum mismatch MUST install nothing

#### Scenario: A foreign file is never overwritten

- **GIVEN** `~/.local/bin/jq` exists and ai-specs did not install it
- **WHEN** install resolution runs for `jq`
- **THEN** the official release MUST NOT be offered

#### Scenario: Guidance-only for npx

- **GIVEN** TTY session with missing `npx`
- **WHEN** install resolution runs for `npx`
- **THEN** the plan MUST be guidance-only
- **AND** the system MUST NOT run `brew install node` without a separate future
  explicit design

### Requirement: Install command source is constrained

Package-manager installer argv MUST come from a static binary→package map plus
fixed brew/apt prefixes. A `github-release` plan carries no argv and installs only
from the repository declared by the dep. An official release carries no argv and
installs only the versions, URLs and SHA-256 digests compiled into the CLI. The system MUST NOT execute
user-supplied shell strings or `curl | sh` installers.

#### Scenario: Unknown binary stays guidance-only

- **GIVEN** a required dep binary with no map entry
- **WHEN** `ResolvePlan` runs
- **THEN** kind MUST be guidance
- **AND** command MUST be empty

### Requirement: direnv install offer on env scaffold path

When the harness env offer path needs `direnv allow` and `direnv` is missing on a
TTY, the system SHALL offer the same opt-in install flow used for recipe CLIs
before soft-failing allow.

#### Scenario: Offer direnv when missing during env scaffold

- **GIVEN** TTY and missing `direnv`
- **AND** enabled recipes require MCP env vars
- **WHEN** the env offer path reaches the allow step
- **THEN** the user MUST be prompted to install `direnv` (when a resolver exists)
- **OR** receive non-fatal install guidance if they decline / no resolver

### Requirement: Host needs are listed and installed by one verb

`ai-specs deps` SHALL list every required tool of the enabled recipes for the
active provider and mode: its state (`ok`, `missing`, `too old`, `not working`,
`not on PATH`, `no login`), the recipes that need it and who provides it. It MUST
exit 1 while something is not ready. `ai-specs deps install [name...]` SHALL offer
each installable need separately, and without a terminal MUST require `--yes`.

#### Scenario: Listing installs nothing

- **GIVEN** `jq` is missing and `provider = "gitlab"`
- **WHEN** `ai-specs deps` runs
- **THEN** the row for `jq` says `missing` and names `ai-specs deps install jq`
- **AND** no installer runs and the exit status is 1

### Requirement: Sync reports host needs in one line

`ai-specs sync` SHALL print at most one `host needs:` line on stderr with the tools
and browsers that are not ready and the command that helps. It MUST NOT install,
prompt, use the network or fail for that reason. Worktree bootstrap prints nothing.

#### Scenario: Missing CLI is one line

- **GIVEN** `provider = "github"` and `gh` is missing
- **WHEN** `ai-specs sync` runs
- **THEN** exit 0 and stderr has exactly one `host needs:` line, which names `gh` and not `glab`

### Requirement: Doctor checks the login and the Docker daemon

When an enabled recipe declares `gh` or `glab` and the tool is usable, `ai-specs
doctor` SHALL report whether it holds a login, offline, and MUST NOT store or print
a credential. For `glab` the host of `origin` decides, or glab's default host when
there is no `origin`. When a recipe declares `docker`, doctor SHALL report whether
the daemon answers. The catalog's `mcp-gateway` MUST declare it wherever ai-specs
runs the container, and nowhere else.

#### Scenario: Installed but logged out

- **GIVEN** `gh` is installed without a login
- **WHEN** `ai-specs doctor` runs
- **THEN** it reports a WARN that names `gh auth login`

#### Scenario: Managed gateway without Docker

- **GIVEN** `mcp-gateway` runs its container and Docker is not installed
- **WHEN** `ai-specs deps` runs
- **THEN** it exits non-zero and lists `docker` as missing and yours to install

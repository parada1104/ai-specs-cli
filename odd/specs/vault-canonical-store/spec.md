# vault-canonical-store Specification

## Purpose

Reinforce the catalog recipe `vault-canonical-store` so enabling it ships both
the canonical-store discipline skill and the Obsidian-native skill stack used
for LLM wiki / second-brain workflows (kepano/obsidian-skills), while keeping
the vault MCP path env-owned and portable.

## Requirements

### Requirement: Recipe ships kepano Obsidian skills as dep skills

The recipe `vault-canonical-store` SHALL declare, in addition to bundled
`vault-context`, the following skills with `source = "dep"`,
`url = "https://github.com/kepano/obsidian-skills.git"`, one shared `ref` that is a full
commit SHA, and the matching monorepo `path`:

| id | path |
|----|------|
| `obsidian-markdown` | `plugins/obsidian/skills/obsidian-markdown` |
| `obsidian-bases` | `plugins/obsidian/skills/obsidian-bases` |
| `json-canvas` | `plugins/obsidian/skills/json-canvas` |
| `obsidian-cli` | `plugins/obsidian/skills/obsidian-cli` |
| `defuddle` | `plugins/obsidian/skills/defuddle` |

Enabling the recipe and running sync SHALL vendor these skills through the
standard recipe-dep materialization path (project recipe cache `.deps/`),
without requiring the consumer to add project-level `[[deps]]` entries for them.
The `defuddle` command itself stays optional: it is not a declared CLI dependency.

#### Scenario: Enable recipe vendors kepano skills

- **GIVEN** a project with `vault-canonical-store` enabled
- **WHEN** recipe materialization / sync runs successfully
- **THEN** each of the five kepano skill ids resolves into the project's
  resolved-skills set with source tier `dep`
- **AND** the project manifest need not list those ids under `[[deps]]`

### Requirement: vault-context remains the discipline skill

`vault-context` SHALL remain `source = "bundled"` and SHALL describe the CLI flow: search, read, and create
decisions and handoffs with `ai-specs vault`, falling back to the `vault-canonical` MCP only when it is
configured and the CLI is unavailable. It SHALL document when to load the Obsidian-native skills
(markdown/bases/canvas/cli/defuddle), the split with Engram, and the `obsidian` behaviours an agent must
handle when it calls that command directly. It SHALL instruct agents not to hardcode a filesystem path.

#### Scenario: Decision write uses Obsidian markdown conventions

- **GIVEN** the agent is recording a durable decision in the vault
- **WHEN** `vault-context` is loaded
- **THEN** the skill guidance points at `obsidian-markdown` for wikilinks,
  properties, callouts, and embeds when writing `.md` notes
- **AND** it names `ai-specs vault create` as the way to store the note

### Requirement: MCP preset stays env-scoped and version-pinned

The recipe SHALL provide MCP id `vault-canonical` only while its config `mcp` is `true`, declared as
`command = "ai-specs"`, `args = ["mcp", "vault-fs"]`, with `CANONICAL_VAULT_PATH` in
its `env`. `npx` SHALL be a declared CLI dependency only under the same condition. The
`ai-specs mcp vault-fs` verb SHALL read `CANONICAL_VAULT_PATH` from the
environment at exec time, expand a leading `~`, refuse (exit `1`) a value that is
empty, still contains `$`, or is not an existing directory, and run the pinned
`@modelcontextprotocol/server-filesystem@2025.7.1` (with `zod@3`) on that single
directory. The recipe SHALL NOT embed machine-specific absolute paths in
`recipe.toml`, and sync SHALL NOT materialize a launcher script into the project.

#### Scenario: Preset uses the CLI verb and the env var

- **GIVEN** the catalog `vault-canonical-store` recipe.toml
- **WHEN** the MCP preset is inspected
- **THEN** `command` is `ai-specs` and `args` are `["mcp", "vault-fs"]`
- **AND** `env` carries `CANONICAL_VAULT_PATH`
- **AND** no argument is a literal machine-specific path

#### Scenario: Verb pins the filesystem package

- **GIVEN** `CANONICAL_VAULT_PATH` names an existing absolute directory
- **WHEN** `ai-specs mcp vault-fs` starts the server
- **THEN** it runs `@modelcontextprotocol/server-filesystem@2025.7.1` with `zod@3` on that directory

#### Scenario: Verb refuses an unusable scope

- **GIVEN** `CANONICAL_VAULT_PATH` is unset or empty
- **WHEN** `ai-specs mcp vault-fs` runs
- **THEN** it exits `1` and names `CANONICAL_VAULT_PATH` on stderr

#### Scenario: MCP turned on

- **GIVEN** `[recipes.vault-canonical-store.config].mcp = true`
- **WHEN** `ai-specs sync` runs
- **THEN** the runtime configs declare `vault-canonical` and the CLI dependency in force is `npx`

### Requirement: Docs describe iCloud / spaced path setup

The recipe README SHALL present the CLI setup first and the MCP as an option. For the MCP it SHALL state
that `CANONICAL_VAULT_PATH` is set in `ai-specs.env` or `ai-specs credentials` as an absolute path with no
`$VAR` in it, and that values with spaces must be quoted in `ai-specs.env`.

#### Scenario: README matches shipped MCP

- **GIVEN** a reader opens the vault-canonical-store README
- **WHEN** they look for MCP setup
- **THEN** they learn it is off by default and how `mcp = true` turns it on
- **AND** they see an example value that survives spaces in Obsidian/iCloud paths

### Requirement: The Obsidian CLI is the default way to reach the vault

The recipe SHALL use the official `obsidian` command by default. Enabling it without
further configuration SHALL NOT render an MCP server, require `npx`, or require any
environment variable. Obsidian is installed by the user: no ai-specs command SHALL install
it, and the unrelated npm package `obsidian-cli` SHALL NOT be used or suggested.

#### Scenario: New project

- **GIVEN** a project that enables `vault-canonical-store` and never used its MCP
- **WHEN** `ai-specs sync` runs
- **THEN** no runtime config declares `vault-canonical`
- **AND** `ai-specs.env.example` does not ask for `CANONICAL_VAULT_PATH`
- **AND** the declared CLI dependency in force is `obsidian`, not `npx`

### Requirement: A project that already uses the vault MCP keeps it

When `[recipes.vault-canonical-store.config].mcp` is unset and the project shows earlier use
of the MCP, sync SHALL write `mcp = true` and keep rendering the server. Earlier use means a
`vault-canonical` record in the lock's MCP ownership tables, `CANONICAL_VAULT_PATH` in
`ai-specs.env.example` or `ai-specs.env`, or a `[mcp.vault-canonical]` entry. An explicit
`mcp` value SHALL never be changed. The offline worktree bootstrap and `sync-agent` SHALL render the server
under the same rule without writing the manifest, also while a retired gateway provider awaits its own migration.

#### Scenario: Upgraded project

- **GIVEN** a project synced by an earlier CLI, whose lock records `vault-canonical`
- **WHEN** `ai-specs sync` runs
- **THEN** the manifest carries `mcp = true` and the runtime configs still declare `vault-canonical`
- **AND** a second sync changes nothing

#### Scenario: Explicit choice

- **GIVEN** the same project with `mcp = false`
- **WHEN** `ai-specs sync` runs
- **THEN** the manifest is unchanged and `vault-canonical` is not rendered

### Requirement: Configuration asks only for the vault and the project folder

The interactive configuration SHALL ask for the project folder (`vault_scope`) and the vault
name, and nothing else. The folder is shared and lives in the manifest. The vault name is personal
and SHALL be stored outside version control, shared by every worktree of the clone; no filesystem
path SHALL be stored. When no name is stored and Obsidian knows exactly one vault, that vault is used.

#### Scenario: Personal value stays out of git

- **GIVEN** a git project with the recipe enabled
- **WHEN** `ai-specs vault use "My Vault"` runs
- **THEN** `git status` reports no change
- **AND** `ai-specs vault status` in a linked worktree resolves the same vault

### Requirement: Each CLI problem is reported by its own cause

`ai-specs vault status` SHALL distinguish: the app is missing; the installed version has no CLI; the
CLI is not turned on (Settings → General → Command line interface); the app is not running; the vault
is not chosen; the vault is not found; the project folder is not set. Each SHALL name its next step, and
any of them SHALL exit non-zero. `ai-specs doctor` SHALL report the causes it can see without starting
Obsidian, and SHALL NOT run the `obsidian` command. `ai-specs deps` and the `host needs:` line of sync SHALL
use the same detection: an installed app whose command is not registered is never reported as missing.

#### Scenario: CLI turned off

- **GIVEN** Obsidian is running with its command line interface turned off
- **WHEN** `ai-specs vault status` runs
- **THEN** it exits non-zero and names Settings → General → Command line interface

#### Scenario: Unknown vault

- **GIVEN** the stored vault name is not one Obsidian knows
- **WHEN** `ai-specs vault status` runs
- **THEN** it exits non-zero, names the missing vault and lists the known names

### Requirement: Vault verbs fix the vault and the project folder

`ai-specs vault search|list|read|create` SHALL run the `obsidian` command against the resolved vault,
with note paths relative to the project folder, and SHALL refuse a path that leaves that folder. A failure
the `obsidian` command prints with exit status 0 SHALL become a non-zero exit. `create` SHALL take the note
from stdin, SHALL store it byte for byte, and SHALL refuse an existing note instead of writing a
numbered copy. `search` SHALL print each matching line once, however many matches it holds.

#### Scenario: Content survives

- **GIVEN** a note whose text contains `C:\notas\temp` and `\theta`
- **WHEN** it is piped into `ai-specs vault create decisiones/x.md`
- **THEN** the stored file has exactly those bytes

#### Scenario: Existing note

- **GIVEN** `decisiones/x.md` exists
- **WHEN** `ai-specs vault create decisiones/x.md` runs
- **THEN** it exits non-zero, the note is unchanged and no `x 1.md` appears

#### Scenario: Two words on one line

- **GIVEN** line 2 of `a.md` has both words of the query, and lines 6 and 7 have the same text
- **WHEN** `ai-specs vault search` runs
- **THEN** line 2 appears once, and lines 6 and 7 both appear

### Requirement: The project folder is a rule, not a sandbox

The documentation and `vault-context` SHALL state that the `obsidian` command reaches the whole vault and
that staying inside the project folder is a rule agents follow, not a restriction ai-specs enforces on that
command. They SHALL say what happens without the desktop app (server, container, CI) and name the optional
MCP as the alternative there.

#### Scenario: Reader checks the boundary

- **GIVEN** a reader opens the recipe README
- **WHEN** they look for how access is limited
- **THEN** they learn the CLI is not confined to the folder and which path does confine it

## Acceptance Criteria (test map)

| AC | Coverage | Req |
|----|----------|-----|
| AC1 | `test_vault_canonical_store_recipe` dep skill declarations | kepano deps |
| AC2 | materialize / resolved-skills dry test | vendor on enable |
| AC3 | recipe.toml pin + arg assertions | MCP preset |
| AC4 | README / catalog doc checks (spot or content assert) | docs |
| AC5 | `vault-context` content mentions Obsidian skills | discipline cross-link |

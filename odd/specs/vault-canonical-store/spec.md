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
`url = "https://github.com/kepano/obsidian-skills.git"`, and the matching
monorepo `path`:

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

#### Scenario: Enable recipe vendors kepano skills

- **GIVEN** a project with `vault-canonical-store` enabled
- **WHEN** recipe materialization / sync runs successfully
- **THEN** each of the five kepano skill ids resolves into the project's
  resolved-skills set with source tier `dep`
- **AND** the project manifest need not list those ids under `[[deps]]`

### Requirement: vault-context remains the discipline skill

`vault-context` SHALL remain `source = "bundled"` and SHALL document when to
load Obsidian-native skills (markdown/bases/canvas/cli/defuddle) versus when to
use the vault MCP + Engram split. It SHALL instruct agents not to hardcode a
filesystem path when the runtime brief / MCP config already provides the scoped
vault.

#### Scenario: Decision write uses Obsidian markdown conventions

- **GIVEN** the agent is recording a durable decision in the vault
- **WHEN** `vault-context` is loaded
- **THEN** the skill guidance points at `obsidian-markdown` for wikilinks,
  properties, callouts, and embeds when writing `.md` notes

### Requirement: MCP preset stays env-scoped and version-pinned

The recipe SHALL continue to provide MCP id `vault-canonical`, declared as
`command = "ai-specs"`, `args = ["mcp", "vault-fs"]`, with `CANONICAL_VAULT_PATH` in
its `env`. The `ai-specs mcp vault-fs` verb SHALL read `CANONICAL_VAULT_PATH` from the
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

### Requirement: Docs describe iCloud / spaced path setup

Recipe README and catalog docs SHALL state that `CANONICAL_VAULT_PATH` is set in
`.envrc` (typically `$OBSIDIAN_VAULT_PATH/<vault_scope>`), that values with
spaces must be quoted in shell exports, and that the recipe declares the MCP
preset (correcting any stale “recipe does not declare MCP” wording).

#### Scenario: README matches shipped MCP

- **GIVEN** a reader opens the vault-canonical-store README
- **WHEN** they look for MCP setup
- **THEN** they learn the recipe provides `vault-canonical` via env-backed path
- **AND** they see an example export that survives spaces in Obsidian/iCloud paths

## Acceptance Criteria (test map)

| AC | Coverage | Req |
|----|----------|-----|
| AC1 | `test_vault_canonical_store_recipe` dep skill declarations | kepano deps |
| AC2 | materialize / resolved-skills dry test | vendor on enable |
| AC3 | recipe.toml pin + arg assertions | MCP preset |
| AC4 | README / catalog doc checks (spot or content assert) | docs |
| AC5 | `vault-context` content mentions Obsidian skills | discipline cross-link |

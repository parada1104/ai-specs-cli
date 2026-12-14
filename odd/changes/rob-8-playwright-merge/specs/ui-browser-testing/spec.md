## MODIFIED Requirements

### Requirement: Recipe packaging completeness

The shipped topology is one configurable recipe, `playwright-ui-flow`, which carries the MCP surface behind its `mcp` flag. Each shipped recipe MUST include:

- Valid `recipe.toml` (schema-valid, with capability declaration as required)
- README declared via `[[provides.docs]]` (target `ai-specs/recipes/{id}/README.md`); the CLI serves it from the catalog and sync does not write it into the project
- Init contract when project-specific values are required (`init.md` + `[init]`)
- Declared CLI deps and/or MCP presets appropriate to the surfaces it enables; the MCP preset is declared only for the `mcp = true` surface
- Brief fragments that state the hybrid precedence (or the single-surface subset)

#### Scenario: Schema validation passes

- GIVEN each Playwright-family recipe in the catalog
- WHEN recipe schema validation runs
- THEN validation MUST succeed

#### Scenario: Sync materializes assets

- GIVEN a temp project enables `playwright-ui-flow` with required config
- WHEN `ai-specs sync` runs
- THEN declared skills MUST be staged in the cache under `{cache}/.recipe/{id}/skills/{skill}/`
- AND declared commands (if any) MUST land in the cache commands dir, `{cache}/commands/{command}.md`
- AND the MCP preset MUST render into the agent MCP config only when the recipe's `mcp` flag is `true`
- AND the recipe README MUST NOT be written to `ai-specs/recipes/{id}/README.md`

## ADDED Requirements

### Requirement: Playwright MCP is an opt-in flag on the recipe

`playwright-ui-flow` MUST declare the config key `mcp` as a bool with default `false`. The `playwright` MCP preset (`npx -y @playwright/mcp@latest --headless`) MUST render only when `[recipes.playwright-ui-flow.config].mcp` is `true`. A `[mcp.playwright]` manifest table MUST override the preset per key: keys it sets win, and keys it omits keep the preset value.

#### Scenario: MCP flag defaults off

- GIVEN a manifest enabling `playwright-ui-flow` with no `mcp` key
- WHEN `ai-specs sync` runs
- THEN exit 0 and the rendered agent MCP config has no `playwright` server

#### Scenario: MCP flag renders the preset

- GIVEN `mcp = true` in `[recipes.playwright-ui-flow.config]`
- WHEN `ai-specs sync` runs
- THEN the rendered agent MCP config has server `playwright` with command `npx` and args containing `@playwright/mcp@latest`

#### Scenario: Partial override keeps the preset command

- GIVEN `mcp = true` and `[mcp.playwright]` with only `args = ["-y", "@playwright/mcp@latest", "--browser", "chromium"]`
- WHEN `ai-specs sync` runs
- THEN the `playwright` server has command `npx` and the args from the override

### Requirement: Container gateway guard for the Playwright MCP

When `mcp = true` and the managed `mcp-gateway` runs with `[recipes.mcp-gateway.config].runtime = "container"`, sync MUST NOT render the `playwright` preset, MUST print one warning on stderr that names `playwright-ui-flow` and the container, and MUST exit 0. Setting `runtime = "local"` restores the preset.

#### Scenario: Container gateway drops the preset with a warning

- GIVEN `mcp = true` and `runtime = "container"` for `mcp-gateway`
- WHEN `ai-specs sync` runs
- THEN exit 0, stderr contains `mcp = true ignored` and `mcp-gateway runs in a container`
- AND the rendered agent MCP config has no `playwright` server

#### Scenario: Local gateway keeps the preset

- GIVEN `mcp = true` and `runtime = "local"` for `mcp-gateway`
- WHEN `ai-specs sync` runs
- THEN the rendered agent MCP config has server `playwright`
- AND stderr does not contain `mcp = true ignored`

### Requirement: AGENTS.md renders the effective UI commands

The AGENTS.md brief MUST render `ui_test_command` and `ui_smoke_command` as their effective command in backticks. When a command is unset or empty, the brief MUST show the word `unset` instead. When `playwright_config` is non-empty and the command has no `--config`, the effective command MUST end with `--config <path>`. When the command starts with `npm run ` or `npm run-script ` and contains no ` -- `, the effective command MUST insert ` -- ` before `--config`.

#### Scenario: Configured config path is appended

- GIVEN `ui_smoke_command = "npx playwright test --grep @smoke"` and `playwright_config = "e2e/pw.config.ts"`
- WHEN `ai-specs sync` runs
- THEN AGENTS.md contains `` `npx playwright test --grep @smoke --config e2e/pw.config.ts` ``

#### Scenario: npm run gets the separator

- GIVEN `ui_test_command = "npm run test:e2e"` and `playwright_config = "e2e/pw.config.ts"`
- WHEN `ai-specs sync` runs
- THEN AGENTS.md contains `` `npm run test:e2e -- --config e2e/pw.config.ts` ``

#### Scenario: Unset command renders unset

- GIVEN `ui_test_command` is unset
- WHEN `ai-specs sync` runs
- THEN AGENTS.md shows the word `unset` for the full UI suite command

### Requirement: Environment checks warn on sync

On every `ai-specs sync` the `playwright-ui-flow` on-sync hook `check-playwright-env` MUST print a warning on stderr, and MUST NOT fail the sync, when `node` is not on `PATH`, when no Playwright browsers exist in the browser cache, or when `playwright_config` is set but is not an existing file relative to the project root. The browser cache is `PLAYWRIGHT_BROWSERS_PATH` when set (the check is skipped when it is `0`), otherwise the platform default. The browser warning MUST name `npx playwright install`.

#### Scenario: Missing browsers warn without failing

- GIVEN the browser cache directory is missing or empty
- WHEN `ai-specs sync` runs
- THEN exit 0 and stderr contains `npx playwright install`

#### Scenario: Missing playwright_config warns without failing

- GIVEN `playwright_config = "e2e/missing.config.ts"` and that file does not exist
- WHEN `ai-specs sync` runs
- THEN exit 0 and stderr names `e2e/missing.config.ts`

#### Scenario: Missing node warns without failing

- GIVEN `node` is not on `PATH`
- WHEN `ai-specs sync` runs
- THEN exit 0 and stderr names `node`

### Requirement: Retired playwright-mcp recipe migrates on sync

`sync` MUST rewrite a `[recipes.playwright-mcp]` section, and its subtables, to `[recipes.playwright-ui-flow]` with `mcp = true` and print one notice. When `[recipes.playwright-ui-flow]` already exists, the retired section MUST be removed, and `mcp = true` MUST be set only when the retired section was enabled. A manifest whose `[recipes.playwright-ui-flow.config]` already sets `mcp`, or whose `[recipes.playwright-mcp]` is not a table, MUST fail closed and leave `ai-specs.toml` byte-identical. `[mcp.playwright]` MUST NOT be changed by the migration.

#### Scenario: Retired section migrates

- GIVEN `[recipes.playwright-mcp]` with `enabled = true` and no `playwright-ui-flow` section
- WHEN `ai-specs sync` runs
- THEN the manifest has `[recipes.playwright-ui-flow]` with `enabled = true`
- AND the manifest has `mcp = true` under `[recipes.playwright-ui-flow.config]`
- AND no `playwright-mcp` section remains

#### Scenario: Both sections present merge into the base recipe

- GIVEN `[recipes.playwright-ui-flow]` and an enabled `[recipes.playwright-mcp]`
- WHEN `ai-specs sync` runs
- THEN the `playwright-mcp` section is removed and `mcp = true` is set on `playwright-ui-flow`

#### Scenario: Conflicting mcp value is refused

- GIVEN `[recipes.playwright-mcp]` and `[recipes.playwright-ui-flow.config]` that already sets `mcp = false`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero and `ai-specs.toml` is byte-identical

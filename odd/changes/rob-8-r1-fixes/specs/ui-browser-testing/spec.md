## MODIFIED Requirements

### Requirement: Container gateway guard for the Playwright MCP

When `mcp = true` and the managed `mcp-gateway` runs with `[recipes.mcp-gateway.config].runtime = "container"`, sync MUST NOT render the `playwright` preset, MUST print one warning on stderr that names `playwright-ui-flow` and the container, and MUST exit 0. Setting `runtime = "local"` restores the preset. Whenever the preset is not rendered, a `[mcp.playwright]` manifest entry that sets neither `command` nor `url` MUST be left out of the effective MCP set passed to the recipe-MCP build, with one warning on stderr naming `[mcp.playwright] ignored`, so no server without `command` or `url` reaches the gateway; `ai-specs.toml` MUST NOT be changed. An entry that sets `command` or `url` MUST be kept.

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

#### Scenario: Container gateway drops a partial override

- GIVEN `mcp = true`, `runtime = "container"` for `mcp-gateway` and `[mcp.playwright]` with only `args`
- WHEN `ai-specs sync` runs
- THEN exit 0, stderr contains `[mcp.playwright] ignored`
- AND no `playwright` server is built and `ai-specs.toml` is byte-identical

#### Scenario: Local gateway merges a partial override

- GIVEN `mcp = true`, `runtime = "local"` for `mcp-gateway` and `[mcp.playwright]` with only `args`
- WHEN `ai-specs sync` runs
- THEN the `playwright` server has command `npx` and the args from the override

### Requirement: AGENTS.md renders the effective UI commands

The AGENTS.md brief MUST render `ui_test_command` and `ui_smoke_command` as their effective command in backticks. When a command is unset or empty, the brief MUST show the word `unset` instead. When `playwright_config` is non-empty and the command has no `--config`, the effective command MUST end with `--config <path>`. When the command starts with `npm run ` or `npm run-script ` and contains no ` -- `, the effective command MUST insert ` -- ` before `--config`. A `<path>` that contains anything other than letters, digits and `_./:=@%+,-` MUST be rendered as one POSIX single-quoted shell argument.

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

#### Scenario: A config path with spaces stays one argument

- GIVEN `playwright_config = "UI tests/pw.ts"`, `ui_smoke_command = "npm run e2e"` and `ui_test_command = "npx playwright test"`
- WHEN `ai-specs sync` runs
- THEN AGENTS.md contains `` `npm run e2e -- --config 'UI tests/pw.ts'` `` and `` `npx playwright test --config 'UI tests/pw.ts'` ``

### Requirement: Retired playwright-mcp recipe migrates on sync

`sync` MUST rewrite a `[recipes.playwright-mcp]` section, and its subtables, to `[recipes.playwright-ui-flow]` with `mcp = true` and print one notice. When `[recipes.playwright-ui-flow]` already exists, the retired section MUST be removed, and `mcp = true` MUST be set only when the retired section was enabled. A manifest whose `[recipes.playwright-ui-flow.config]` already sets `mcp`, whose enabled `[recipes.playwright-mcp]` sits next to a `[recipes.playwright-ui-flow]` that sets `enabled = false`, or whose `[recipes.playwright-mcp]` is not a table, MUST fail closed and leave `ai-specs.toml` byte-identical. `[mcp.playwright]` MUST NOT be changed by the migration.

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

#### Scenario: Enabled retired section next to a disabled base recipe is refused

- GIVEN `[recipes.playwright-mcp]` with `enabled = true` and `[recipes.playwright-ui-flow]` with `enabled = false`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero with an error naming both sections and `ai-specs.toml was not modified`
- AND `ai-specs.toml` is byte-identical

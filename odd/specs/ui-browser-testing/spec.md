# ui-browser-testing Specification

## Purpose

Define the `ui-browser-testing` capability and the catalog contract for
Playwright-backed UI test and smoke workflows that agents can follow. Packaging
(recipe count / ids) is decided in design; requirements here are binding for
whatever topology design locks.

Implemented in the catalog by `catalog/recipes/playwright-ui-flow`; its
Playwright MCP surface is enabled with `[recipes.playwright-ui-flow.config].mcp
= true` (ROB-8 merged the former `playwright-mcp` recipe into it).

## Non-Goals

- Replacing the `test-runner` capability (`tdd-flow`) for non-UI tests.
- Forking or reimplementing `@playwright/mcp` / `@playwright/cli`.
- Non-Playwright UI runners in v1.

---

## Requirements

### Requirement: Capability declaration

The catalog MUST introduce capability id `ui-browser-testing` meaning:
agent-operable browser UI verification — running project UI test suites and
smokes, and (when enabled) interactive exploration/debugging via a browser
automation surface.

At least one catalog recipe MUST declare `[[capabilities]] id =
"ui-browser-testing"`.

#### Scenario: Capability is provided by an enabled recipe

- GIVEN a project enables a recipe that declares `ui-browser-testing`
- WHEN sync resolves capabilities
- THEN `ui-browser-testing` MUST be available for binding / auto-binding per
  existing capability rules

#### Scenario: Docs list the capability

- GIVEN the change is implemented
- WHEN `docs/capabilities.md` is read
- THEN it MUST document `ui-browser-testing` with its provider recipe(s)

---

### Requirement: Hybrid surface semantics

Regardless of recipe topology, the shipped skill guidance MUST encode this
precedence:

| Job | Preferred surface |
|---|---|
| Run UI test suite / smoke | CLI / project test command (`playwright test` or configured equivalent) |
| Author or extend UI tests in-repo | CLI (+ repo test files); MCP optional for locator discovery |
| Exploratory UI navigation / debug | MCP (`@playwright/mcp`) when that surface is enabled |
| Generate locators while writing tests | MCP when enabled; otherwise CLI snapshot/codegen paths |

When only one surface is enabled for the project, guidance MUST degrade
gracefully to that surface and MUST NOT require the missing one.

#### Scenario: Suite run prefers CLI

- GIVEN the project has a configured UI test/smoke command (or discoverable
  Playwright test script)
- WHEN an agent verifies UI behavior before merge
- THEN the agent MUST prefer the CLI/suite command over MCP tool calls for the
  verification run

#### Scenario: Explore prefers MCP when available

- GIVEN MCP Playwright is enabled for the project
- WHEN an agent needs interactive page exploration or locator discovery
- THEN the agent SHOULD use Playwright MCP tools rather than inventing ad-hoc
  browser drivers

#### Scenario: CLI-only project still works

- GIVEN only the CLI surface is enabled
- WHEN an agent runs UI smokes or authors tests
- THEN the workflow MUST complete without requiring Playwright MCP

---

### Requirement: No full discipline skill duplication

If design ships more than one recipe for this capability family, the recipes MUST
share discipline through a **single canonical discipline skill** (one
skill id / one authoritative `SKILL.md` source in the catalog) and MAY add
**thin tool-adapter skills** for CLI vs MCP specifics.

Recipes MUST NOT ship three near-identical full playbooks that restate suite,
smoke, and evidence policy.

This mirrors the VCS sibling idea (shared `vcs-pr-flow` contract + host-specific
skills) and improves on it by forbidding copy-pasted discipline bodies.

#### Scenario: Shared discipline skill exists once

- GIVEN multiple Playwright-family recipes are present in the catalog
- WHEN catalog skill sources for UI discipline are inventoried
- THEN suite/smoke/evidence policy MUST live in exactly one canonical skill
  source reused or provided by those recipes

#### Scenario: Tool adapters stay thin

- GIVEN a CLI adapter skill and an MCP adapter skill exist
- WHEN each adapter `SKILL.md` is reviewed
- THEN each MUST focus on tool invocation and surface-specific pitfalls
- AND MUST defer suite/smoke/evidence policy to the shared discipline skill

---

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

### Requirement: Configurability for project commands

Projects MUST be able to configure how UI suites/smokes are invoked (a string
command, as `[project].test_command` is for the other tests), rather than
hardcoding a single npm script name in skill text.

Exact key names are design-owned; the skill MUST read them from
`[recipes.<id>.config]`.

#### Scenario: Configured smoke command is used

- GIVEN recipe config defines a UI test/smoke command
- WHEN the discipline skill says to run UI verification
- THEN the agent MUST run that configured command (not an invented default that
  ignores config)

#### Scenario: Missing command prompts discovery

- GIVEN the UI test/smoke command is unset
- WHEN an agent needs to run UI verification
- THEN the skill MUST instruct asking the user or discovering the project’s
  Playwright script and proposing a config value
- AND MUST NOT silently invent a permanent default without recording it

### Requirement: Relationship to test-runner

`ui-browser-testing` MUST complement the project's non-UI tests, declared in
`[project].test_command` and `[project.test_commands]`. Enabling UI recipes
MUST NOT change those commands or what `ai-specs verify` runs. The skill MUST
send unit / integration tests to the project test command and browser UI
checks to `ui-browser-testing`, and MUST NOT name the retired `tdd-flow`
recipe.

#### Scenario: Both kinds of tests coexist

- GIVEN a project declares `[project].test_command` and enables `playwright-ui-flow`
- WHEN sync runs
- THEN the recipe MUST materialize and `[project].test_command` MUST be unchanged

### Requirement: Evidence policy for UI verification

UI suite/smoke runs that gate merge readiness MUST leave evidence (command +
pass/fail observation) in the change’s verify/apply artifacts, PR body, or
tracker update.

#### Scenario: Smoke evidence recorded

- GIVEN an agent runs the configured UI smoke/suite before claiming UI readiness
- WHEN the run completes
- THEN the agent MUST record the command used and the observed result before
  treating the UI check as done

### Requirement: MCP safety and secrets

If a recipe provides Playwright MCP, the preset MUST NOT embed secrets in
committed docs. Any env-backed values MUST use the project’s env-reference
conventions. Brief/MCP descriptions MUST NOT paste raw credentials.

#### Scenario: MCP preset has no literal secrets

- GIVEN a Playwright MCP `[[provides.mcp]]` block exists
- WHEN catalog and generated docs are inspected
- THEN they MUST NOT contain API keys, tokens, or password literals

### Requirement: Playwright MCP is an opt-in flag on the recipe

`playwright-ui-flow` MUST declare the config key `mcp` as a bool with default `false`. The `playwright` MCP preset (`npx -y @playwright/mcp@<pinned version> --browser chromium --headless`) MUST render only when `[recipes.playwright-ui-flow.config].mcp` is `true`. A `[mcp.playwright]` manifest table MUST override the preset per key: keys it sets win, and keys it omits keep the preset value.

#### Scenario: MCP flag defaults off

- GIVEN a manifest enabling `playwright-ui-flow` with no `mcp` key
- WHEN `ai-specs sync` runs
- THEN exit 0 and the rendered agent MCP config has no `playwright` server

#### Scenario: MCP flag renders the preset

- GIVEN `mcp = true` in `[recipes.playwright-ui-flow.config]`
- WHEN `ai-specs sync` runs
- THEN the rendered agent MCP config has server `playwright` with command `npx` and args containing a pinned `@playwright/mcp@` version and `--browser chromium`, never the system Google Chrome

#### Scenario: Partial override keeps the preset command

- GIVEN `mcp = true` and `[mcp.playwright]` with only `args = ["-y", "@playwright/mcp@latest", "--browser", "chromium"]`
- WHEN `ai-specs sync` runs
- THEN the `playwright` server has command `npx` and the args from the override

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

### Requirement: Environment checks warn on sync

`ai-specs sync` MUST warn on stderr, and MUST NOT fail, when `playwright_config` is set but is not an existing file relative to the project root (on-sync hook `check-playwright-env`). Missing Node.js, missing browsers and missing Linux libraries are part of the `host needs:` line, of `ai-specs deps` and of doctor.

#### Scenario: Missing browsers warn without failing

- GIVEN the Chromium build the project's Playwright launches is not downloaded
- WHEN `ai-specs sync` runs
- THEN exit 0 and the `host needs:` line on stderr names it

#### Scenario: Missing playwright_config warns without failing

- GIVEN `playwright_config = "e2e/missing.config.ts"` and that file does not exist
- WHEN `ai-specs sync` runs
- THEN exit 0 and stderr names `e2e/missing.config.ts`

#### Scenario: Missing node warns without failing

- GIVEN `node` is not on `PATH`
- WHEN `ai-specs sync` runs
- THEN exit 0 and stderr names `node`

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

### Requirement: The browser check matches the browser that is launched

The check MUST look for the exact Chromium revision each surface launches: for the CLI, the one named by the project's own `playwright-core`, resolved as Node does from the folder of `playwright_config` or, without it, from the project root (the headless shell, or the full build in versions without it); for the MCP, the full build of the pinned `@playwright/mcp`. An incomplete download counts as missing. `[mcp.playwright].args` that choose another browser are checked as such or reported as "cannot be checked". On Linux, missing system libraries MUST be reported with `npx playwright install-deps chromium`, which needs sudo; ai-specs MUST NOT run it. `ai-specs deps install chromium` SHALL download what is missing after confirmation.

#### Scenario: Another revision does not count

- GIVEN the browser cache holds a Chromium revision the project's Playwright does not use
- WHEN `ai-specs deps` runs
- THEN the Playwright CLI browser is `missing`

#### Scenario: Playwright installed beside its config

- GIVEN `playwright_config = "apps/web/playwright.config.ts"` and Playwright only in `apps/web/node_modules`
- WHEN `ai-specs deps install chromium` runs and is confirmed
- THEN the project's Playwright is found and its browser is installed from `apps/web`

#### Scenario: Linux libraries are the user's

- GIVEN the browser is downloaded and `ldd` reports a missing library
- WHEN `ai-specs deps install chromium` runs
- THEN nothing is installed for it and the output names the `install-deps` command

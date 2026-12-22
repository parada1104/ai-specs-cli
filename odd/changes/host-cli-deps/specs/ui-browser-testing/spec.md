## MODIFIED Requirements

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

## ADDED Requirements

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

# Playwright UI Flow

Playwright-backed **UI tests, smokes and, optionally, interactive exploration**
in one recipe. It ships the canonical `ui-browser-testing` discipline and a thin
CLI adapter; set `mcp = true` to also render the `@playwright/mcp` server for
exploration, debugging and locator discovery.

Replaces the former `playwright-mcp` add-on recipe (see
[Migration](#migration-from-playwright-mcp)).

## What it provides

- **Skill `ui-browser-testing`** — when to run suites/smokes, CLI vs MCP
  precedence, evidence policy; complements the project's non-UI tests
  (`[project].test_command`).
- **Skill `playwright-cli`** — how to invoke configured Playwright commands,
  install browsers, codegen.
- **Skill `playwright-mcp`** — when/how to use the Playwright MCP tools. It
  defers policy to `ui-browser-testing`; it is materialized with the recipe
  but is only useful when `mcp = true`.
- **Command `/ui-smoke`** — run the configured smoke/suite command and record
  evidence.
- **MCP preset `playwright`** — rendered only when `mcp = true` (see
  [Playwright MCP](#playwright-mcp)).
- **Doc** — this README, materialized to
  `ai-specs/recipes/playwright-ui-flow/README.md`.

## Capability

- `ui-browser-testing` — agent-operable browser UI verification.

## Enable

Suites and smokes only:

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
ui_test_command = "npx playwright test"
ui_smoke_command = "npx playwright test --grep @smoke"
```

Suites plus the Playwright MCP (hybrid):

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
ui_test_command = "npx playwright test"
ui_smoke_command = "npx playwright test --grep @smoke"
mcp = true
```

Then run `ai-specs sync`.

## Config

| Key | Type | Required | Default | Description |
| --- | ---- | -------- | ------- | ----------- |
| `ui_test_command` | string | no | _(unset)_ | Full UI suite command. |
| `ui_smoke_command` | string | no | _(unset)_ | Fast smoke subset (e.g. `--grep @smoke`). |
| `playwright_config` | string | no | _(unset)_ | Path to `playwright.config.*` when non-standard. Appended as `--config <path>` to the commands shown in AGENTS.md. The browser check looks for Playwright from its folder up. |
| `mcp` | bool | no | `false` | Render the Playwright MCP server (`npx -y @playwright/mcp@0.0.88 --browser chromium --headless`) for exploration. |

Suggested smoke convention: tag tests with `@smoke` and filter via
`ui_smoke_command`.

## AGENTS.md commands

`ai-specs sync` writes the effective commands into `AGENTS.md`, not the raw
config values:

- `playwright_config` is appended as `--config <path>` when the command has no
  `--config` yet.
- For an `npm run …` command the flag goes after the `--` separator, because
  npm would otherwise consume `--config` itself:

| Config | Rendered in AGENTS.md |
| ------ | --------------------- |
| `ui_smoke_command = "npx playwright test --grep @smoke"`, no `playwright_config` | `npx playwright test --grep @smoke` |
| `ui_smoke_command = "npx playwright test --grep @smoke"`, `playwright_config = "e2e/pw.config.ts"` | `npx playwright test --grep @smoke --config e2e/pw.config.ts` |
| `ui_test_command = "npm run test:e2e"`, `playwright_config = "e2e/pw.config.ts"` | `npm run test:e2e -- --config e2e/pw.config.ts` |
| `ui_test_command` unset | `unset` |

## Playwright MCP

With `mcp = true`, sync renders the `playwright` preset into the agent MCP
configuration: `npx -y @playwright/mcp@0.0.88 --browser chromium --headless`. The preset is
enabled per recipe; `mcp` defaults to `false`, so enabling the recipe alone
never starts an MCP server.

Tune it with a **partial** `[mcp.playwright]` override in the project manifest.
Keys you set win; keys you omit keep the preset value, so `command` is still
`npx`:

```toml
[recipes.playwright-ui-flow.config]
mcp = true

[mcp.playwright]
args = ["-y", "@playwright/mcp@0.0.88", "--browser", "chromium", "--viewport-size", "1280,720"]
```

`args` replaces the whole list, so repeat what you want to keep. Keep the
pinned version and `--browser chromium`: without `--browser` the MCP opens the
system Google Chrome, and with another version ai-specs cannot tell which
browser build it needs.

### Container gateway guard

The Playwright MCP needs installed browsers and the host's `localhost`. When the
managed `mcp-gateway` runs in a container, the preset cannot work there. Sync
then drops the `playwright` preset and prints a warning:

```text
playwright-ui-flow: mcp = true ignored: mcp-gateway runs in a container (...)
```

A partial `[mcp.playwright]` override (one that sets neither `command` nor
`url`) only tunes that preset, so it is left out too, with a second warning;
`ai-specs.toml` is not changed. A complete `[mcp.playwright]` server that sets
its own `command` or `url` is kept.

To keep the Playwright MCP, run the gateway locally:

```toml
[recipes.mcp-gateway.config]
runtime = "local"
```

## Requirements

- **Node.js 20 or newer** (`node` and `npx`). You install it.
- **Playwright in the project** (`npm install -D @playwright/test`, or your
  package manager's equivalent), with the project dependencies installed.
- **Chromium**, downloaded by Playwright. Run `ai-specs deps install`: it shows
  the download command and runs it only after you say yes.

The test CLI and the MCP ship different Playwright versions, so they may need
different Chromium builds: tests run headless on the headless shell of the
project's own version, the MCP on the full build of its pinned version. Each one
is checked and downloaded separately. System Google Chrome is not used.

On Linux, Chromium also needs system libraries. Installing them needs sudo, so
ai-specs never does it; run it yourself:

```bash
npx playwright install-deps chromium
```

## Environment checks

`ai-specs sync` and `ai-specs deps` report what is missing: Node, the exact
Chromium build the CLI and (with `mcp = true`) the MCP launch, and on Linux the
missing system libraries. They only read the filesystem and never download
anything. The browser cache is `PLAYWRIGHT_BROWSERS_PATH` when set, otherwise
the platform default (`~/Library/Caches/ms-playwright` on macOS,
`%LOCALAPPDATA%\ms-playwright` on Windows, `$XDG_CACHE_HOME/ms-playwright` or
`~/.cache/ms-playwright` elsewhere).

The recipe's on-sync `check-playwright-env` hook also warns when
`playwright_config` is set but the file does not exist relative to the project
root. Sync never fails because of these checks.

## Hybrid precedence

| Job | Surface |
| --- | ------- |
| Suite / smoke | CLI (this recipe) |
| Explore / debug / locators | MCP (`mcp = true`) |

## Migration from playwright-mcp

The `playwright-mcp` recipe is retired. A `[recipes.playwright-mcp]` section in
an existing manifest is migrated by `ai-specs sync` to
`[recipes.playwright-ui-flow]` with `mcp = true`, and a one-line notice is
printed. Keep any `[mcp.playwright]` override as it is; it still applies.
An enabled `[recipes.playwright-mcp]` next to a `[recipes.playwright-ui-flow]`
that sets `enabled = false` is refused, and `ai-specs.toml` is left untouched:
enable `playwright-ui-flow` or remove the retired section by hand.

Before:

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-mcp]
enabled = true
```

After sync:

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
mcp = true
```

If `[recipes.playwright-ui-flow.config]` already sets `mcp`, the migration is
refused and the manifest is left unchanged; resolve the conflict by hand.

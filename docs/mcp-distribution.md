# MCP Distribution

How `[mcp.<name>]` entries in `ai-specs/ai-specs.toml` are rendered into
each agent's native config format via a merge-safe strategy.

`ai-specs` owns the MCP key (e.g. `mcpServers`) in the target file and
preserves every other top-level key the file already contains.

| Agent    | Target file              | Key            | Format | Notes |
|----------|--------------------------|----------------|--------|-------|
| Claude   | `.mcp.json`              | `mcpServers`   | JSON   | per-project |
| Cursor   | `.cursor/mcp.json`       | `mcpServers`   | JSON   | merge preserves other keys |
| OpenCode | `opencode.json`          | `mcp`          | JSON   | translated to OpenCode native schema (`type:"local"`, `command:[…]`, `environment:{…}`, `{env:VAR}`) |
| Codex    | `.codex/config.toml`     | `mcp_servers`  | TOML   | rewrites `[mcp_servers.*]` blocks only |
| Gemini   | `.gemini/settings.json`  | `mcpServers`   | JSON   | |
| Pi       | `.pi/mcp.json`           | `mcpServers`   | JSON   | Pi resolves project servers from `.pi/mcp.json` only; the root `.mcp.json` is Claude Code's file and pi ignores it |
| Oh My Pi | `.omp/mcp.json`          | `mcpServers`   | JSON   | dedicated file, same reason as pi |
| Copilot  | (no MCP support)         | —              | —      | reads AGENTS.md only |
| Antigravity | `.agents/plugins/ai-specs/mcp_config.json` | `mcpServers` | JSON | isolated plugin bundle (no `variables` emitted — defining plugin `variables` disables the whole plugin until configured in `/plugin`). Literal stdio (`command`/`args`/`env`) and Streamable HTTP (`url`/`headers`) servers are rendered verbatim. Any server with `oauth`, legacy `sse`, or env-var references (`$VAR`, `${VAR}`, `{env:VAR}`) in `url`, `headers`, or `stdio.env` is omitted with a non-fatal notice recommending manual registration in `~/.gemini/config/mcp_config.json` or literal values |

## Timeout units note (verified against Pi source)

Catalog recipe presets declare `timeout = 30000` (milliseconds), matching
millisecond-based runtimes such as OpenCode. `ai-specs` currently passes
`timeout` through verbatim to every agent config.

Verified read-only against installed `@earendil-works/pi-coding-agent`
(`docs/mcp.md:70`, `dist/core/mcp-config-schema.js:64`, and
`dist/extensions/mcp/runtime.js:155-156`): Pi interprets `timeout` in
`.pi/mcp.json` as **seconds** (`(this.entry.config.timeout ?? DEFAULT_TIMEOUT_SECONDS) * 1000`).
As a result, `timeout = 30000` is interpreted by Pi as 30,000 seconds (~8.3 h).
Recipe presets stay on canonical `timeout = 30000` ms so ms-based runtimes and
existing golden contracts remain intact; per-agent unit conversion in
`internal/sync/mcprender.go` should be handled as a dedicated follow-up across
all MCP-providing recipes (`vcs-flow`, `tracker-flow`, `playwright-ui-flow`,
`jinna-mcp-recipe`, `vault-canonical-store`).

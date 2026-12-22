## MODIFIED Requirements

### Requirement: Per-provider MCP presets and dependencies

The `trello` preset MUST be native Streamable HTTP (`type = "http"`, `url = "https://mcp.trello.com/v1"`,
`timeout = 30000`, no `env` / no `oauth` block) with `when_config = { provider = "trello" }` (OAuth 2.1
DCR, zero `TRELLO_API_KEY` / `TRELLO_TOKEN` in `ai-specs.env`). The `linear` preset MUST be native
Streamable HTTP (`type = "http"`, `url = "https://mcp.linear.app/mcp"`, `timeout = 30000`, no `env` /
no `oauth` block) with `when_config = { provider = "linear" }` (OAuth 2.1 DCR, zero API keys in
`ai-specs.env`). `tracker-flow` MUST declare `git` as its only `[[deps.cli]]` entry, for every
provider: no provider CLI, `npx` or Node.js.
Traces S2: "Linear integrado como provider de `tracker-flow`." (updated to native Streamable HTTP OAuth 2.1 DCR, matching Atlassian's official Trello Remote MCP).

#### Scenario: Linear manifest renders only the linear HTTP server
- **GIVEN** a manifest with `provider = "linear"` and `team_key = "ROB"`
- **WHEN** sync renders the MCP configs
- **THEN** the `linear` server MUST be rendered with `type = "http"` and `url = "https://mcp.linear.app/mcp"`
- **AND** no `trello` server, no `mcp-remote`, no `npx` dependency, and no `TRELLO_*` variable MUST be rendered or required

#### Scenario: Trello manifest renders only the trello HTTP server
- **GIVEN** a manifest with `provider = "trello"` and a valid `board_id` (shortLink, board URL, or ARI)
- **WHEN** sync renders the MCP configs
- **THEN** the `trello` server MUST be rendered with `type = "http"` and `url = "https://mcp.trello.com/v1"`
- **AND** no `linear` server, no `npx` dependency, and no `TRELLO_*` variable MUST be rendered or required

Pinned: `TestBuildRecipeMCPRendersOnlyTheBoundProviderPreset` (`internal/sync/tracker_flow_when_test.go`),
`TestTrackerFlowCatalogPresetsPerProvider` (`internal/schema/tracker_flow_catalog_test.go`),
`TestTrackerFlowProseLinearNeedsNoEnvKey` and `TestTrackerFlowProseRemoteHTTPPresets`
(`internal/blackbox/tracker_flow_prose_test.go`).

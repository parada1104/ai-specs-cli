## ADDED Requirements

### Requirement: mcp_descriptions follow the preset's when_config

A `[[provides.brief.mcp_descriptions]]` entry whose `key` names one of the recipe's own
`[[provides.mcp]]` presets SHALL be kept only while that preset is in force for the recipe's
effective config (its `when_config` holds, declared defaults applied). Such an entry is dropped
from the resolved-config `brief_fragments` and therefore from the AGENTS.md MCP section. An entry
whose key names no preset of the recipe is kept unchanged. Traces S1 and S2 (the `trello` and
`linear` descriptions of `tracker-flow`).

#### Scenario: Trello description is dropped for a linear project
- **GIVEN** `tracker-flow` declares `mcp_descriptions` for `trello` and `linear`, and presets `trello` (`when_config = { provider = "trello" }`) and `linear` (`when_config = { provider = "linear" }`)
- **AND** the manifest sets `provider = "linear"`
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the `linear` description MUST be listed and the `trello` description MUST NOT

#### Scenario: Keys without a matching preset are kept
- **GIVEN** a recipe declares an `mcp_descriptions` entry whose key names no `[[provides.mcp]]` preset
- **WHEN** the AGENTS.md renderer renders the MCP section
- **THEN** the entry MUST be rendered as before

Pinned: `TestTrackerFlowBriefMcpDescriptionFollowsProvider` (`internal/blackbox/tracker_flow_brief_test.go`).

## ADDED Requirements

### Requirement: Config fields required when another config value matches

A `[config.<field>]` table MAY declare `required_when = { <config key> = "<value>" }`. The
value is a table from declared `[config]` keys to expected string values. The field is required
when `required = true`, or when every pair holds over the effective config, where a key missing
from the manifest takes its declared default. The table follows the `when_config` parsing rules:
it MUST be a table, every key MUST name a declared `[config]` field, and every value MUST be a
string. Otherwise validation fails naming `[config.<field>].required_when`. Sync's `validate-config`
hook and the merge-config missing-required check enforce the field with this one rule.
Traces S1 and S2: "`team_key` (Linear) and `board_id` (Trello) are required per provider."

#### Scenario: Field required under a matching provider
- **GIVEN** `board_id` declares `required_when = { provider = "trello" }` and `team_key` declares `required_when = { provider = "linear" }`
- **WHEN** the manifest sets `provider = "linear"` with `team_key` and no `board_id`
- **THEN** sync MUST accept the config
- **AND** with `provider = "trello"` and no `board_id`, sync MUST fail naming `board_id`

#### Scenario: Declared default applies to the condition
- **GIVEN** a manifest that sets no `provider`
- **WHEN** `board_id` is checked
- **THEN** the default `trello` applies and `board_id` is required

#### Scenario: Undeclared key and non-table are refused
- **GIVEN** `required_when = { team = "linear" }` where `team` is not a `[config]` field
- **WHEN** the recipe is parsed
- **THEN** validation MUST fail naming the field and the key `team`
- **AND** a `required_when` value that is not a table MUST fail validation

Pinned: `TestRequiredWhenParsesAndValidatesItsKeys`, `TestRequiredWhenRejectsUndeclaredKey`,
`TestRequiredWhenRejectsNonTable`, `TestFieldRequiredForFollowsRequiredWhen`
(`internal/schema/tracker_flow_when_test.go`), `TestTrackerFlowCatalogProviderContract`
(`internal/schema/tracker_flow_catalog_test.go`), `TestValidateConfigEnforcesRequiredWhen`
(`internal/sync/tracker_flow_when_test.go`) and `TestMergeConfigRequiredWhenHoldsReportsMissingLikeRequired`
(`internal/sync/tracker_flow_seams_test.go`). The non-string value refusal runs through the shared
parser; `TestMcpPresetWhenConfigRejectsNonStringValue` pins that parser on `[provides.mcp]`.

### Requirement: MCP presets carry when_config

A `[[provides.mcp]]` preset MAY declare `when_config = { <config key> = "<value>" }`, with the
same key, table and string rules as `required_when`. A preset whose condition does not hold over
the effective config is not in force: it is not rendered into the derived MCP configs, not
counted by `doctor`, and its env variables are neither scaffolded nor required. The `when_config`
key is never rendered: it is stripped with `id`. A preset without `when_config` is always in
force. `[[deps.cli]].when_config` uses the same parser and rule. Traces S2 (the `linear` preset
is in force only for `provider = "linear"`) and S4 (`jinna` declares no preset).

#### Scenario: Only the bound preset is rendered
- **GIVEN** a recipe with presets `trello-srv` (`when_config = { provider = "trello" }`) and `linear-srv` (`when_config = { provider = "linear" }`)
- **WHEN** the manifest sets `provider = "linear"` and sync renders the MCP configs
- **THEN** `linear-srv` MUST be rendered and `trello-srv` MUST NOT
- **AND** no rendered server MUST carry a `when_config` key

#### Scenario: Undeclared key or non-table is refused
- **GIVEN** a preset whose `when_config` names a key that is not a `[config]` field, or is not a table
- **WHEN** the recipe is parsed
- **THEN** validation MUST fail naming `[provides.mcp][<n>].when_config`

Pinned: `TestMcpPresetWhenConfigParsesOutOfTheRenderedConfig`, `TestMcpPresetWhenConfigRejectsNonTable`,
`TestMcpPresetWhenConfigRejectsNonStringValue`, `TestMcpPresetWhenConfigRejectsUndeclaredKey`,
`TestMcpPresetsForFiltersByEffectiveConfigAndDefaults` (`internal/schema/tracker_flow_when_test.go`),
`TestBuildRecipeMCPRendersOnlyTheBoundProviderPreset` and `TestBuildRecipeMCPUsesTheConfigDefaultWhenUnset`
(`internal/sync/tracker_flow_when_test.go`), `TestCollectEnvVarsFollowsTheBoundTrackerProvider` and
`TestRecipeMcpCountFollowsTheBoundTrackerProvider` (`internal/doctor/tracker_flow_provider_test.go`).

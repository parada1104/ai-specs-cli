# tracker-flow Specification

## Purpose

Provider-neutral tracker integration for ai-specs SDD/ODD workflows. One recipe, `tracker-flow`,
selects its provider with `provider = trello | linear | jinna`; the provider chooses the MCP server,
the config keys and the item kind, while the workflow, the tags and the tracker ledger stay the same.
It replaces the retired `trello-mcp-workflow` recipe (ROB-14).

## Requirements

### Requirement: One tracker-flow recipe replaces trello-mcp-workflow

The catalog MUST ship one recipe `tracker-flow` (id `tracker-flow`, tag `tracker`, exactly one
capability `tracker`) for every tracker provider. The recipe `trello-mcp-workflow` and its four
`trello-*` capabilities MUST NOT remain in the catalog or be declared by any recipe. `jinna-mcp-recipe`
stays a separate MCP recipe. No `jinna-tracker` recipe exists: provider `jinna` is an adapter of
`tracker-flow`.
Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."
Traces S4: "`jinna-tracker` (`#30`) queda cubierto bajo este mismo contrato."

#### Scenario: Catalog declares one tracker recipe
- **GIVEN** the catalog is listed
- **WHEN** the tracker recipes are checked
- **THEN** `tracker-flow` MUST declare exactly the capability `tracker` and tag `tracker`
- **AND** `trello-mcp-workflow` MUST be absent

Pinned: `TestTrackerFlowCatalogIdentityAndCapabilities` (`internal/schema/tracker_flow_catalog_test.go`).

### Requirement: Provider enum selects the adapter

`[config.provider]` MUST be an optional string with default `trello`, enum `trello | linear | jinna`
and regex `^(trello|linear|jinna)$`. It is the only provider switch: it selects the adapter, the MCP
preset, the item kind and the provider config keys. The shared workflow skill `tracker-flow` and one
adapter per provider (`adapters/trello.md`, `adapters/linear.md`, `adapters/jinna.md`) hold every
provider rule.
Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."

#### Scenario: Unset provider takes trello
- **GIVEN** a manifest that sets no `provider`
- **WHEN** the config is resolved
- **THEN** `provider` MUST be `trello`

#### Scenario: Value outside the enum is refused
- **GIVEN** `provider = "github"`
- **WHEN** sync validates the config
- **THEN** validation MUST fail naming `provider`

Pinned: `TestTrackerFlowCatalogProviderContract` (`internal/schema/tracker_flow_catalog_test.go`) for the
default and enum; the refusal is the shared `validate-config` regex rule, not separately pinned.
`TestTrackerFlowProseAdaptersNameTheirMCPAndReconcile` (`internal/blackbox/tracker_flow_prose_test.go`)
pins the adapter files.

### Requirement: Provider-scoped config keys

Every trello config key keeps its name, type, and default (`board_id`, `default_list`,
`epic_list`, `review_list`, `done_list`, `published_list`, `board_isolation`, `gate_mode`, `ledger_mode`,
`[config.reconcile]`). `board_id` is `required_when = { provider = "trello" }` and MUST validate as
an 8-char shortLink, a Trello board URL (`https://trello.com/b/<shortLink>/...`), or a board ARI
(`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`); bare legacy 24-hex objectIds MUST be
rejected with a migration error. `team_key` (regex `^[A-Z][A-Z0-9_]*$`) is
`required_when = { provider = "linear" }`. `project` is an optional jinna project identifier.
Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."
Traces S2: "Linear integrado como provider de `tracker-flow`."

#### Scenario: Required key follows the provider
- **GIVEN** a manifest with `provider = "linear"`, `team_key = "ROB"` and no `board_id`
- **WHEN** sync validates the config
- **THEN** sync MUST accept it
- **AND** a manifest with `provider = "trello"` and no `board_id` MUST fail naming `board_id`

Pinned: `TestTrackerFlowCatalogProviderContract`, `TestValidateConfigEnforcesRequiredWhen`
(`internal/sync/tracker_flow_when_test.go`), `TestMergeConfigRequiredWhenHoldsReportsMissingLikeRequired`
(`internal/sync/tracker_flow_seams_test.go`).

### Requirement: Per-provider MCP presets and dependencies

The `trello` preset MUST be native Streamable HTTP (`type = "http"`, `url = "https://mcp.trello.com/v1"`,
`timeout = 30000`, no `env` / no `oauth` block) with `when_config = { provider = "trello" }` (OAuth 2.1
DCR, zero `TRELLO_API_KEY` / `TRELLO_TOKEN` in `ai-specs.env`). The `linear` preset MUST be native
Streamable HTTP (`type = "http"`, `url = "https://mcp.linear.app/mcp"`, `timeout = 30000`, no `env` /
no `oauth` block) with `when_config = { provider = "linear" }` (OAuth 2.1 DCR, zero API keys in
`ai-specs.env`). `tracker-flow` MUST declare zero `[[deps.cli]]` (`npx` / Node.js) entries across all
three providers (`trello`, `linear`, `jinna`).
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

### Requirement: Jinna provider reuses the jinna MCP

`provider = "jinna"` ships no MCP preset. Its MCP server is the `jinna` server that the separately
enabled `jinna-mcp-recipe` provides. `tracker-flow` with provider `jinna` contributes no `trello` or
`linear` server and renders no tracking section.
Traces S4: "`jinna-tracker` (`#30`) queda cubierto bajo este mismo contrato."

#### Scenario: Jinna contributes no preset
- **GIVEN** a manifest with `provider = "jinna"`
- **WHEN** the presets in force are computed
- **THEN** no `tracker-flow` preset MUST be returned

Pinned: `TestTrackerFlowCatalogPresetsPerProvider` and `TestTrackerFlowBriefMcpDescriptionFollowsProvider`
(`internal/blackbox/tracker_flow_brief_test.go`, jinna lists neither server).

### Requirement: Provider-neutral ledger contract and brief rules

The tracker ledger contract is one for every provider: checkpoints, `ledger_mode`/`gate_mode`, the decline
and the reconcile observation shape are unchanged. The item kind comes from the adapter (`native_type`
`card`, `issue` or `work-package`). Brief workflow rules name the "tracker item" and never render a provider
name as the item noun. The context source key is `tracker-source-of-truth`. Only `mcp_descriptions` name a
provider, and they are filtered by their preset (see `recipe-brief-fragments`).
Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."

#### Scenario: Phase rule names the tracker item
- **GIVEN** a manifest with `provider = "linear"`
- **WHEN** the brief renders the phase-transition rule
- **THEN** the rule MUST read "move the tracker item"

Pinned: `TestTrackerFlowBriefWorkflowRuleNamesTheTrackerItem` (`internal/blackbox/tracker_flow_brief_test.go`),
`TestTrackerFlowProseSharedSkillIsProviderNeutral` and `TestTrackerFlowProseNoLegacyRecipeIDInLiveSurfaces`
(`internal/blackbox/tracker_flow_prose_test.go`).

### Requirement: Per-provider reconcile mappings

`[config.reconcile_providers.{trello,linear,jinna}]` declares each provider's reconcile mapping, and
`ai-specs sync` stamps the active one into `[recipes.tracker-flow.config.reconcile]`. Trello maps
`board_id` with `default_list`, `review_list`, and `done_list` (or `published_list` when set). Linear
maps `team_key` with `default_state`, `review_state`, and `done_state`. Jinna maps `project` with
`default_status`, `review_status`, and `done_status`. When a mapping or its scope field is absent, a
reconcile comparison reports the explicit non-agreeing outcome `unconfigured` and never guesses a
mapping.
Traces S2: "Linear integrado como provider de `tracker-flow`."

#### Scenario: Missing mapping or scope is unconfigured, never agreed
- **GIVEN** a manifest with no reconcile mapping or no configured scope value
- **WHEN** a reconcile comparison is requested
- **THEN** the outcome MUST be `unconfigured`
- **AND** it MUST NOT be `agree`

Pinned: `TestLedgerReconcileUnconfiguredIsExplicitNonAgree` (`catalog/recipes/worktree-flow/gate/runner/ledger_reconcile_test.go`).
`TestTrackerFlowProseAdaptersNameTheirMCPAndReconcile` pins the adapter prose.

### Requirement: Hooks follow the provider

The recipe declares the hooks `validate-config`, `bootstrap-board`, `link-tracker-item`, `sync-item-state`
and `comment-verification`, and no hook script. `bootstrap-board` writes the `bootstrap-ready` marker only
when the provider is `trello` (an unset provider is trello); other providers bootstrap from config. The
three item hooks are deferred to the agent runtime, and sync prints a deferred notice for each. The
CLI-served `tracker-card-gate` hooks are unchanged and keep working under the new id. `[init] needs_mcp`
is dropped because it cannot be conditional.
Traces S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."

#### Scenario: Marker is written only for trello
- **GIVEN** a manifest with `provider = "linear"`
- **WHEN** sync runs the `bootstrap-board` hook
- **THEN** no `bootstrap-ready` marker MUST be written under `.recipe/tracker-flow/`

Pinned: `TestRecipeHooksBootstrapBoardProviderRule` (`internal/sync/hooksrunner_test.go`) and
`TestTrackerFlowCatalogIdentityAndCapabilities` (`needs_mcp` dropped). The no-hook-script point is
catalog inspection only, not a test.

### Requirement: Doctor and env checks follow the bound provider

`doctor` MUST count only the MCP servers, and collect only the env variables, of the presets in force for
the bound provider. The `[[deps.cli]]` probe MUST run only for the bound provider's CLI. A project with no
`provider` key follows the trello default.
Traces S2: "Linear integrado como provider de `tracker-flow`."

#### Scenario: Linear project expects no trello env
- **GIVEN** a manifest with `provider = "linear"`
- **WHEN** `doctor` collects env variables
- **THEN** `TRELLO_API_KEY` MUST NOT be collected

Pinned: `TestCollectEnvVarsFollowsTheBoundTrackerProvider`, `TestRecipeMcpCountFollowsTheBoundTrackerProvider`
(`internal/doctor/tracker_flow_provider_test.go`), `TestCheckProjectProbesOnlyTheSelectedProviderCLI`
(`internal/deps/when_config_test.go`).

### Requirement: Items never migrate between providers

`tracker-flow` MUST NOT migrate, copy or move existing items between providers. No command, hook or
document offers or performs copying Trello boards or cards into Linear, Linear issues into Trello, or items
into OpenProject. Switching `provider` starts fresh in the new tracker, and the old tracker keeps its items
where they are. Each adapter states this explicitly. Stored ledger items keep the `provider_id` they were
written with.
Traces S5: "No migrar tableros antiguos de Trello a Linear."

#### Scenario: Switching provider copies nothing
- **GIVEN** a project bound to trello with a card linked in the ledger
- **WHEN** `provider` is changed to `linear` and sync runs
- **THEN** no board or card MUST be read, copied or moved into Linear
- **AND** the existing ledger row MUST keep its stored `provider_id`

Pinned: `TestTrackerFlowProseS5NeverMigratesTrelloItems` and `TestTrackerFlowProseOffersNoCrossProviderCopy`
(`internal/blackbox/tracker_flow_prose_test.go`). The `provider_id` retention is not pinned by a
tracker-flow test; it follows from the unchanged ledger.

### Requirement: Retired trello-mcp-workflow manifests migrate on sync

`ai-specs sync` MUST rewrite `[recipes.trello-mcp-workflow]` and each `[recipes.trello-mcp-workflow.*]` table,
including `[[recipes.trello-mcp-workflow.*]]` array-of-tables headers, to `[recipes.tracker-flow]`, adding
`provider = "trello"` to its config table. Every other key keeps its value verbatim, and a `[[bindings]]`
entry whose `recipe` names the retired id is renamed to `tracker-flow`. The rewrite prints one notice and is
idempotent. The migration fails closed, leaving `ai-specs.toml` byte-identical, when: `provider` is already
set under the retired section; both `trello-mcp-workflow` and `tracker-flow` are declared; the retired id is
not a table; or the rewrite would change the table beyond the provider key or leave a binding unchecked. The
migration is a trello-only rewrite: `jinna-mcp-recipe` is never migrated. The S3 wording "`jinna-tracker`"
has no source id to migrate (decision L2), so the jinna branch of S3 is satisfied by the adapter, not by a
rewrite.
Traces S3: "`ai-specs sync` detecta proyectos con `trello-mcp-workflow` (y/o `jinna-tracker` si aplica), migra el TOML a `tracker-flow` (`provider = trello` / `jinna`) y hereda toda su configuración sin pérdida."

#### Scenario: Trello manifest migrates verbatim
- **GIVEN** `[recipes.trello-mcp-workflow.config]` with `board_id`, `default_list` and a `[[recipes.trello-mcp-workflow.config.reconcile.expectations]]` entry
- **WHEN** `ai-specs sync` runs
- **THEN** the manifest MUST declare `[recipes.tracker-flow.config]` with `provider = "trello"` and every original key and value
- **AND** the binding that named the old id MUST name `tracker-flow`

#### Scenario: Ambiguous or non-table manifest is refused
- **GIVEN** the manifest declares both `[recipes.trello-mcp-workflow]` and `[recipes.tracker-flow]`, or `trello-mcp-workflow = false`
- **WHEN** `ai-specs sync` runs
- **THEN** sync MUST exit non-zero and `ai-specs.toml` MUST be byte-identical

Pinned: `TestMigrateTrackerRecipeRenamesTheTrelloSectionVerbatim` (includes the array-of-tables header),
`TestMigrateTrackerRecipeRewritesTheBindingNamingTheOldID`, `TestMigrateTrackerRecipeAddsAConfigTableWhenNoneIsDeclared`,
`TestMigrateTrackerRecipeRefusesAndLeavesTheManifestUntouched`, `TestMigrateTrackerRecipeIsANoOpWithoutTheTrelloSection`,
`TestMigrateTrackerRecipeNeverMigratesJinnaMCPRecipe` (`internal/config/migrate_tracker_test.go`),
`TestTrackerFlowMigrationRewritesTheTrelloSectionAndMovesOverrides`, `TestTrackerFlowMigrationIsIdempotent`,
`TestTrackerFlowMigrationFailsClosedWhenProviderAlreadySet`, `TestTrackerFlowMigrationFailsClosedWhenBothIDsDeclared`,
`TestTrackerFlowMigrationKeepsADisabledTrelloSectionDisabled`, `TestTrackerFlowMigrationRewritesBindingsNamingTheOldID`
(`internal/blackbox/tracker_flow_migration_test.go`).

### Requirement: Retired overrides tree moves with its lock ownership

On every sync, when `ai-specs/recipes/trello-mcp-workflow/overrides/` exists and
`ai-specs/recipes/tracker-flow/overrides/` does not, the tree MUST move to the new path, even when the
manifest was not rewritten in that sync. The lock records under the old path are re-keyed to the new path with
`recipe = "tracker-flow"`, keeping their sha256, source, kind and policy, so an unmodified template stays owned
and user-modified bytes are preserved. When both trees exist nothing moves, and sync prints a notice to merge
them by hand. A symlink at the old or new overrides path, or at a parent directory of either, refuses the move
and moves nothing. An unreadable lock refuses the move and moves nothing. If the lock write fails after the
rename, sync reports an error naming the lock; the templates are already moved.
Traces S3: "`ai-specs sync` detecta proyectos con `trello-mcp-workflow` … y hereda toda su configuración sin pérdida."

#### Scenario: Moved template keeps its ownership
- **GIVEN** an unmodified template under `ai-specs/recipes/trello-mcp-workflow/overrides/` with a lock record
- **WHEN** `ai-specs sync` runs
- **THEN** the template MUST move to `ai-specs/recipes/tracker-flow/overrides/`
- **AND** its lock record MUST name `recipe = "tracker-flow"` with the same sha256
- **AND** the next sync MUST NOT report it as unowned

#### Scenario: Both trees present
- **GIVEN** both overrides trees exist
- **WHEN** `ai-specs sync` runs
- **THEN** nothing MUST move and a notice MUST ask for a manual merge

Pinned: `TestMigrateRetiredRecipeOverridesMovesTheTree`, `TestMigrateRetiredRecipeOverridesRekeysTheLockRecords`,
`TestMigrateRetiredRecipeOverridesKeepsBothTreesWhenTheNewOneExists`, `TestMigrateRetiredRecipeOverridesRefusesASymlinkAndMovesNothing`,
`TestMigrateRetiredRecipeOverridesRefusesAnUnreadableLockAndMovesNothing`, `TestMigrateRetiredRecipeOverridesReportsALockWriteFailureAfterMoving`
(`internal/config/migrate_tracker_test.go`), `TestTrackerFlowMigrationMovesOverridesOnEverySync`,
`TestTrackerFlowMigrationKeepsAnUnmodifiedTemplateOwned`, `TestTrackerFlowMigrationKeepsAUserModifiedTemplateBytes`,
`TestTrackerFlowMigrationKeepsBothOverridesTreesWhenTheNewOneExists`, `TestTrackerFlowMigrationRefusesASymlinkedOverridesTree`
(`internal/blackbox/tracker_flow_migration_test.go` and `tracker_flow_overrides_ownership_test.go`).

### Requirement: Decoupled provider identity and per-provider reconcile (`item:248` S3)

`witness.json` (backward-compatible v1) and `tracker.Item` carry the concrete provider
(`trello | linear | jinna`) separately from `recipe_id` (`tracker-flow`). Canonical
`native_type` values are `card`, `issue`, and `work-package`. `[config.board_isolation]` is
scoped with `when_config = { provider = "trello" }`, and `[config.reconcile_providers.{trello,linear,jinna}]`
supplies provider-specific reconciliation mappings stamped into
`[recipes.tracker-flow.config.reconcile]` by `ai-specs sync`. `internal/doctor` reads
witness state solely through `shared.ReadTrackerBinding` (`ledger.ReadBinding`).
Doc↔CLI contract tests verify that documented commands/flags exist in the compiled binary
and prevent regressions of closed skill/adapter drifts.

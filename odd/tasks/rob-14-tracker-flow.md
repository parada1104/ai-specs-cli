# ODD Tasks: rob-14-tracker-flow

Linear ROB-14. One `tracker-flow` recipe with `provider = trello | linear | jinna`
replaces `trello-mcp-workflow`; `ai-specs sync` migrates old manifests. Branch
`feat/rob-14-tracker-flow` off `origin/development`. Precedent: ROB-6 `vcs-flow`.

## Specs

- S1: "`tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger."
- S2: "Linear integrado como provider de `tracker-flow`." Decision (L2): the Linear MCP is the official remote server through `npx -y mcp-remote https://mcp.linear.app/mcp` (OAuth, no API key in ai-specs.env), with a pinned mcp-remote version.
- S3: "`ai-specs sync` detecta proyectos con `trello-mcp-workflow` (y/o `jinna-tracker` si aplica), migra el TOML a `tracker-flow` (`provider = trello` / `jinna`) y hereda toda su configuración sin pérdida."
- S4: "`jinna-tracker` (`#30`) queda cubierto bajo este mismo contrato." Decision (L2): no `jinna-tracker` recipe exists; `tracker-flow` provider `jinna` tracks OpenProject work packages through the jinna MCP; `jinna-mcp-recipe` stays as a standalone MCP recipe and is not migrated.
- S5: "No migrar tableros antiguos de Trello a Linear."

## Contracts (parent-fixed)

- C1 recipe `catalog/recipes/tracker-flow` (replaces and deletes `catalog/recipes/trello-mcp-workflow`; `jinna-mcp-recipe` untouched):
  - `[recipe]` id `tracker-flow`, tags `["tracker"]`; one capability `tracker` (the four `trello-*` capabilities were declared only, never consumed, and are dropped).
  - `[config.provider]` string, required = false, default `"trello"`, enum `["trello", "linear", "jinna"]`, regex `^(trello|linear|jinna)$`.
  - Every trello config key keeps its name, type, default and validation (`board_id`, `default_list`, `epic_list`, `review_list`, `done_list`, `published_list`, `board_isolation`, `gate_mode`, `ledger_mode`, `[config.reconcile]`) so a migrated table is valid verbatim. `board_id` becomes `required_when = { provider = "trello" }`. New `team_key` (Linear team key, regex `^[A-Z][A-Z0-9_]*$`, `required_when = { provider = "linear" }`) and optional `project` (jinna/OpenProject project identifier).
  - New config-field key `required_when = { <config key> = "<value>" }`: validated like `[[deps.cli]].when_config` (keys must be declared config fields); a field is required when every pair matches the effective config (declared defaults applied). Enforced by sync's `validate-config` hook and by merge-config's missing-required check.
  - New `[[provides.mcp]]` key `when_config = { provider = "..." }`, same validation; a preset whose condition does not match is not rendered, not counted by doctor, and its env vars are not scaffolded/required; the key is never rendered into agent MCP config. trello preset unchanged (`npx -y @delorenj/mcp-server-trello@1.8.1`, TRELLO_* env) with `when_config = { provider = "trello" }`; linear preset `id = "linear"`, `command = "npx"`, `args = ["-y", "mcp-remote@0.18.3", "https://mcp.linear.app/mcp"]`, no env, `when_config = { provider = "linear" }`. provider `jinna` ships no preset: it uses the `jinna` MCP of the separately enabled `jinna-mcp-recipe`.
  - `[init] needs_mcp` dropped (it cannot be conditional). Hooks: `validate-config`, `bootstrap-board` (writes its marker only for provider trello), `link-tracker-item`, `sync-item-state`, `comment-verification` (deferred). CLI-served `tracker-card-gate` hooks unchanged under the new id; no hook script in the catalog.
  - Skill `tracker-flow` (shared workflow, provider-neutral) + `adapters/{trello,linear,jinna}.md`; command `tracker-workflow`; templates keep file names `card-*.md` under `ai-specs/recipes/tracker-flow/overrides/templates/`; brief rules provider-neutral ("tracker item", `{config.provider}`), context source `tracker-source-of-truth`, mcp_descriptions for trello and linear.
  - S5: no command, hook or doc offers to copy/move Trello boards or cards into Linear; the adapters say so explicitly.
- C2 ledger: unchanged and provider-neutral. Legacy fallback recipe id constants become `tracker-flow`; the gate item noun follows `provider` (trello card, linear issue, jinna work package). Existing ledger items keep their stored `provider_id`.
- C3 migration: `ai-specs sync` rewrites `[recipes.trello-mcp-workflow[.*]]` to `[recipes.tracker-flow[.*]]` with `provider = "trello"` and every other key verbatim, renames `[[bindings]] recipe`, fails closed like ROB-6 (`provider` already set, both ids declared, non-table, rewrite mismatch), and moves project-owned `ai-specs/recipes/trello-mcp-workflow/` files to `ai-specs/recipes/tracker-flow/` when the target does not exist. `jinna-mcp-recipe` is never migrated.

## Tasks

- [x] T1 (S1, S2, S4, S5; C1, C2): `tracker-flow` catalog recipe, schema `required_when` + mcp `when_config`, Go seams keyed on the old id, docs, goldens, test fixtures. Route: gentle-ai-worker (background). Commits: def889c0 (schema), 4b5806ad (recipe, seams, fixtures, docs)
  - T1a (partial, worker mxnpw6zi): schema `required_when`/mcp `when_config` (`WhenConfigHolds`, `McpPresetsFor`, `FieldRequiredFor`), recipe.toml per C1, sync MCP filter + validate-config + bootstrap-board trello-only + renamed hook actions, item noun per provider, legacy ids. Old catalog dir removed by the parent.
  - T1b: merge-config `required_when`, doctor MCP/env filtering, Linear tracking section, provider-neutral skill + `adapters/{trello,linear,jinna}.md` + S5 text, stale comments, docs/CHANGELOG/templates/env example.
  - T1c: test fixture sweep to `tracker-flow`, goldens, parity deviation N25; full `./internal/...` green.
- [x] T2 (S3, S5; C3): sync migration `trello-mcp-workflow` -> `tracker-flow`, generalising ROB-6's `MigrateVCSRecipe`. Route: parent refactor + gentle-ai-worker. Commit: b0c72c5d
- [x] T3 (S3): migrate this repo's manifest. Commit: 932a7423
- [ ] T4 (S1-S5): odd deltas promoted/archived, `bin/SHA256SUMS`, full checks. Commit: —

## Log

- L1 (user, verbatim):

  > Implement Linear ROB-14 on branch `feat/rob-14-tracker-flow` (off `origin/development`):
  >
  > ## Objetivo
  > Unificar las recipes de tracker en una sola recipe `tracker-flow` con `provider = trello | linear | jinna`, sumando Linear y migración automática en `ai-specs sync`.
  >
  > ## Criterios de aceptación
  > 1. `tracker-flow` soporta `provider = trello | linear | jinna` manteniendo un único contrato de tags y tracker ledger.
  > 2. Linear integrado como provider de `tracker-flow`.
  > 3. `ai-specs sync` detecta proyectos con `trello-mcp-workflow` (y/o `jinna-tracker` si aplica), migra el TOML a `tracker-flow` (`provider = trello` / `jinna`) y hereda toda su configuración sin pérdida.
  > 4. `jinna-tracker` (`#30`) queda cubierto bajo este mismo contrato.
  > 5. No migrar tableros antiguos de Trello a Linear.
  >
  > ## Verificación requerida
  > - Seguir el flujo ODD completo (change `rob-14-tracker-flow`).
  > - Correr `go test -timeout 30m ./internal/...`, `./scripts/build-cli.sh` + actualizar `bin/SHA256SUMS` si cambia el CLI y verificar con `./scripts/verify-cli-sums.sh`, y `ai-specs gates premerge --root . --base origin/development`.
  > - Commitear todo limpio en `feat/rob-14-tracker-flow` (NO hacer push ni abrir PR aún) y reportar commits, tests y riesgos al terminar.

- L2 (user decisions): Jinna scope = "Adapter in tracker-flow; keep jinna-mcp-recipe". Linear MCP = "Official remote MCP via mcp-remote". Exploration: no `jinna-tracker` id exists anywhere; GitHub #30 is an unrelated release PR; `jinna-mcp-recipe` declares no `tracker` capability.
- L3 (evidence, T2 prerequisite): `MigrateVCSRecipe` refactored into generic `migrateProviderRecipe` (internal/config/writes.go). gentle-ai-verify (Risk: item 3) PASS: diff equivalence, differential `ai-specs sync` base 9f9c0195 vs candidate over 8 VCS fixtures byte-identical (exit, stdout, stderr, manifest; refusals leave the manifest untouched), `go test ./internal/config/` and `-run VcsFlowMigration` (9 tests) pass.
- L4 (evidence, T2, worker mxnqs0hn): `internal/config/migrate_tracker.go` (`MigrateTrackerRecipe`, `MigrateRetiredRecipeOverrides`, `ErrOverridesBothExist`), sync wiring after the VCS step; RED (undefined symbols; 10 blackbox failures "recipe trello-mcp-workflow: recipe.toml not found"), GREEN `go test ./internal/config/` ok, `-run TrackerFlowMigration` 10/10, `-run VcsFlowMigration` ok. Found and fixed: the shared header regex missed `[[recipes.<old>.…]]` array-of-tables headers (now migrated for VCS ids too; still DeepEqual-checked) — pin with a VCS test in T1c. Pre-existing behaviour noted: sync stamps reconcile defaults (`review_list`, `done_list`, `reconcile`) into any tracker recipe table, as it did for trello-mcp-workflow.
- L5 (evidence, T1b, worker mxnqs0hj): merge-config `required_when`, doctor env/MCP count per provider, Linear tracking section, shared skill + adapters (trello/linear/jinna) with S5 text, docs/CHANGELOG. RED->GREEN: `TestMergeConfigRequiredWhenHoldsReportsMissingLikeRequired`, `TestSectionTrelloRendersTheBoundTrackerProvider`, `TestCollectEnvVarsFollowsTheBoundTrackerProvider`, `TestRecipeMcpCountFollowsTheBoundTrackerProvider`; prose tests incl. `TestTrackerFlowProseS5NeverMigratesTrelloItems` (15 pass). Remaining failures are old-id fixtures and frozen goldens (T1c).
- L6 (evidence, T1c partial, worker mxnrlszd): `go test -timeout 30m ./internal/...` green in 30/31 packages; blackbox fails 10 `TestTrelloPort*` prose tests. Real bugs fixed with RED->GREEN: `recipe add` dropped `# REQUIRED` for `required_when` fields (now `FieldRequiredFor`); bootstrap-board marker skipped when `provider` is undeclared (`TestRecipeHooksBootstrapBoardProviderRule`). Deviation N25 recorded (hook action rename, parity tree entries, goldens). VCS pin `TestMigrateVCSRecipeKeepsAnArrayOfTablesSubHeader` added. Decision (parent): the T1b rewrite dropped provider-neutral ledger-contract prose (bind payload, reconcile seam, ask path, closed-row rules) that S1 requires to stay one contract — restore it into the shared skill/command/README and repoint the port tests to tracker-flow paths; do not weaken assertions.
- L7 (evidence, T1d worker mxntw8c5): ledger-contract prose restored into the shared skill/command/README (assertions changed only by noun; one Trello-only token moved to a Trello adapter test); blackbox green except `TestTrelloPortTrackingDeclarationNamesASupportedTracker` (needs T3); gate module ok; evals/scenarios ids renamed (syntax-checked only).
- L8 (T3 dry run, parent, reverted): a real `ai-specs sync` of this repo migrated the manifest and moved the overrides, but exposed three defects: (1) AGENTS.md lists the `linear` mcp_description although provider = trello (descriptions not filtered by preset `when_config`); (2) the brief rule renders "move the trello item" from `{config.provider} item`; (3) the moved overrides lose their lock ownership ("override metadata missing ... preserving existing file without assigning ownership" on every sync) because the lock records stay keyed by the old path and are pruned. Outputs reverted to HEAD; fixes routed to T2b.
- L9 (evidence, T2b worker mxnuo6my): mcp_descriptions filtered by preset `when_config` (`attachBriefFragmentsToResolved`), rule text "move the tracker item", overrides move re-keys lock records (`tracker_flow_overrides_ownership_test.go`, `tracker_flow_brief_test.go`); `go test ./internal/config/ ./internal/sync/` ok.
- L10 (user decision): "Commit it separately, like ROB-6" — this repo's dogfood migration (manifest, lock, AGENTS.md, overrides) gets its own `chore(ai-specs)` commit. Dogfood sync evidence: sync 1 printed `✓ migrated [recipes.trello-mcp-workflow] to [recipes.tracker-flow] (provider = "trello")`, `✓ moved ai-specs/recipes/trello-mcp-workflow/overrides to ai-specs/recipes/tracker-flow/overrides` and `ℹ refreshed managed template …` ×6 (ownership kept); sync 2 exit 0 with no migration/override lines; AGENTS.md lists no `linear` MCP; the lock names no `trello-mcp-workflow`.
- L11 (evidence, T4 deltas, worker mxnv37tc): 20 domain deltas under odd/changes/rob-14-tracker-flow/specs; scratch `specs promote` → `spec-promotion: OK (20 domain spec(s) composed)`. Residual follow-ups: tracker-card-gate Purpose text still names the retired id (promoter never rewrites Purpose); a linear project with a leftover `board_id` would reconcile against trello fields (no linear reconcile mapping ships); legacy-id constants and stored `provider_id` not pinned by name.
- L12 (evidence, T4): full `go vet ./internal/...`, gofmt clean, `go test -count=1 -timeout 30m ./internal/...` rc=0 (14m12s), gate module `ledger`/`runner`/`shared` ok, before the commits. Commit slices: def889c0 schema (built and `go test ./internal/schema/` alone in a detached worktree), 4b5806ad recipe (built + vetted alone), b0c72c5d migration, 932a7423 dogfood manifest (user decision L10). The branch is far past ~400 lines per slice (2.9k lines in 4b5806ad, mostly goldens/fixtures); delivery shape is the user's choice when publishing.

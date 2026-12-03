# Barrido specs 4 — bindings y overrides de recetas (batch 2)

## Specs

- S1. `auto-binding` SHALL drop the claim that sync emits a log message naming the auto-bound capability
  (it binds silently; the binding is observable in resolved-config `bindings`), and its ambiguity
  requirement SHALL state the real warning `capability ambiguity: …`.
- S2. `capability-binding` SHALL merge the disabled-recipe and unknown-recipe scenarios into one whose
  error is `references disabled/unknown recipe`.
- S3. `capability-conflicts` SHALL state that an ambiguity is a warning naming the capability and all
  providers, and that sync fails only on a duplicate explicit binding.
- S4. `capability-declaration` SHALL state the `id` rule as "non-empty string, surrounding whitespace
  trimmed" (kebab-case is not enforced) and SHALL require tests for the missing/empty/duplicate errors.
- S5. `config-wizard-help` SHALL describe the native hidden-input prompt (not `questionary`), the Go
  `prompt_env_vars`/`_offer_envrc` names, and `ai-specs.env.example` (not `.envrc.example`).
- S6. `override-ownership` SHALL scope the gate-hook preservation requirements to materialized hook
  scripts and SHALL state that CLI-served gates are not materialized and a leftover launcher is removed
  with a notice when user-modified.
- S7. `recipe-conflict-resolution` SHALL state that a local hand-authored command wins over the recipe
  version with a warning, SHALL record the four-tier skill precedence, SHALL use the real
  `recipe conflict: <type>.id='<id>' claimed by <Name>, <Name>.` format and SHALL include `severity`
  in the serialized conflict.
- S8. `recipe-overrides-runtime` SHALL remove the `overrides/config.toml` loader and template-runtime
  requirements and the isolation requirement (no loader exists), SHALL state that templates are seeded
  under `overrides/templates/` and preserved per override-ownership, and SHALL record the legacy-migration
  case where an existing destination keeps the legacy tree with a warning.
- S9. `mcp-preset-merge` SHALL remove the "first recipe encountered wins" scenario: a duplicate `mcp.id`
  fails earlier with `recipe conflict` in `recipe-conflict-resolution`.

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S4 | worker | one |
| T2 | S5-S9 | worker | one |

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-specs-recipe-binding/plan.md)

````markdown
## Tasks

| ID | Spec | Domains | Commit |
|----|------|---------|--------|
| T1 | S1-S4 | auto-binding, capability-binding, capability-conflicts, capability-declaration | Commit: pending |
| T2 | S5-S9 | config-wizard-help, override-ownership, recipe-conflict-resolution, recipe-overrides-runtime, mcp-preset-merge | Commit: pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/sync/ -run TestNativeResolveBindings` |
| S2 | `python3 -m unittest tests.test_sync_pipeline.TestJudgmentDayFixes.test_resolved_config_only_invalid_binding_exits_nonzero` |
| S3 | `python3 -m unittest tests.test_gitlab_mr_flow_recipe.GitlabMrFlowBindingTests` |
| S4 | `go test ./internal/schema/ -run TestParseCapabilities` (tests to be added by T1: missing, empty, duplicate id) |
| S5 | `go test ./internal/sync/ -run TestPromptEnvVars && go test ./internal/cli/ -run TestConfigureRecipesFlow` |
| S6 | `go test ./internal/sync/ -run TestSyncPrunesRetiredGateLauncher && go test ./internal/doctor/ -run TestCheckGateProvenance` |
| S7 | `go test ./internal/projectcache/ -run TestMergeCommandsPrecedenceAndWarnings && go test ./internal/skills/ -run TestCollectSkillsPrecedence && go test ./internal/sync/ -run TestNativeConflict` |
| S8 | `go test ./internal/projectcache/ -run TestRemoveLegacyOrigin` |
| S9 | `go test ./internal/sync/ -run TestBuildRecipeMCPWarningStrings && python3 -m unittest tests.test_playwright_ui_flow_recipes.PlaywrightUiFlowRecipeTests.test_hybrid_enablement_has_no_fatal_primitive_conflicts` |
````

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: batch 2 of the sweep; T1-T2 land in one PR (`feat/specs-recipe-binding`).

L3 (evidence): PR #671 holds this change; `ai-specs gates premerge specs-recipe-binding --root .` reads `premerge-guardian: OK`. One review slice, no merge.

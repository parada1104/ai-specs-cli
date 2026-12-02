# Barrido specs 3 — recetas (batch 2)

## Specs

- S1. Requirements naming deleted `lib/_internal/*.py` SHALL be restated against `internal/schema/recipe.go`,
  `internal/recipe/init.go`, `internal/deps/plan.go` and `internal/sync/agentsrender.go`, keeping the
  behavioral claim unchanged.
- S2. English user-facing strings SHALL be quoted exactly as the CLI prints them: `No recipes available.`,
  `Project not initialized. Run: ai-specs init`, `Recipe 'x' is already in the manifest. Use ai-specs sync…`,
  `Recipe 'X' not found in catalog/recipes/: recipe directory not found: <path>`.
- S3. `recipe-schema` SHALL state the cache destinations for provided primitives (commands in
  `{cache}/commands/<id>.md`, recipe skills in `{cache}/.recipe/<recipe>/skills/`, dep skills in `.deps`),
  SHALL record that `[[provides.docs]]` is declared but the README path is not written, and SHALL state
  that `ConfigField.Validation` is an empty map when absent.
- S4. `recipe-config` SHALL record that a `[config.X]` table without `required` is a non-standard section
  (no error) while unknown field keys fail, and that hooks receive the merged config on `[[hooks]] event = "sync"`.
- S5. `recipe-cli-deps` SHALL add the `github-release` resolver bullet and SHALL drop `bb` from the
  guidance-only claim (only `npx` is guidance-only).
- S6. `recipe-manifest-contract` SHALL use the real unknown-recipe text
  (`recipe directory not found: <path>`) and SHALL state that only `doctor` rejects a non-boolean
  `[brief].render` (sync fail-safes to enabled), and that the scaffold carries a commented `[brief]` example.
- S7. `recipe-brief-fragments` SHALL record that `mcp_descriptions` entries are `key`/`text` pairs (a keyless
  entry is ignored) and that `workflow_rules` of unbound VCS-sibling recipes are excluded from the merge.
- S8. `project-recipe-cache` SHALL state the cache key `<12 hex>-<sanitized basename>` with `created_at`,
  the full layout split (`.bundled`, `backups`, `.deps` in-project), and that `.deps` is not leftover.
- S9. `recipe-evals` SHALL update the runtime/model list (`cursor-agent` included, `composer-2.5`,
  `cursorapi/…` for the opencode family) and SHALL describe hook wiring as re-running `ai-specs sync`
  for the runtime's agent.
- S10. `jinna-mcp-recipe` SHALL record the asset name as `jinna_<tag>_…` (the tag includes the `v`).
- S11. The non-canonical H1s of `recipe-evals` (`# Recipe Evals Specification`) SHALL become
  `# recipe-evals Specification` via its MODIFIED delta.

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S5 | worker | one |
| T2 | S6-S11 | worker | one |

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: batch 2 of the sweep; T1-T2 land in one PR (`feat/specs-recipe-core`).

L3 (evidence): PR #672 holds this change; `ai-specs gates premerge specs-recipe-core --root .` reads `premerge-guardian: OK`. One review slice, no merge.

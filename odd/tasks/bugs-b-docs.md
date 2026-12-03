### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-bugs-b-docs/plan.md)

````markdown
# bugs-b-docs

## Specs

- **S1.** The `jinna-mcp-recipe` spec states that a malformed `env_allowed` declaration is read entry by entry and
  keeps the allow-list constrained to its valid entries (fail closed), as `envscaffold.go` and `checks_env.go` do.
- **S2.** The plan-build-flow SKILL, README, recipe brief and `PR artifact gate` spec say that, in `openspec` mode,
  a `standard` change with no `## Verification` section is blocked until a dedicated `verify-report.md` exists, and
  that ODD never needs it.
- **S3.** Docs and specs describe the missing-`direnv` path as install guidance only, not an install offer.
- **S4.** Stale prose matches the shipped behaviour: `skills-as-rules`, `sync --help`, `session-bootstrap`,
  `harness-lifecycle`, the plan-build-flow recipe description and hook text, and the Purpose of the canonical specs
  that still named deleted `lib/` Python or retired tools.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1 | Delta for `jinna-mcp-recipe` (`env_allowed` fail-closed) | worker | pending |
| T2 | S2 | Correct plan-build-flow SKILL, README, recipe brief; delta for `plan-build-flow` | worker | pending |
| T3 | S3 | Delta for `harness-env-scaffold`: guidance only | worker | pending |
| T4 | S4 | Prose sweep, canonical Purpose edits, deltas for the touched domains | worker | pending |
| T5 | S2, S3, S4 | Regenerate `bin/SHA256SUMS` after the embedded-asset edits (R-c) | worker | pending |

## Verification

- **S1: PASS** — `grep -n "fail closed" odd/changes/bugs-b-docs/specs/jinna-mcp-recipe/spec.md`, matches the new rule
- **S2: PASS** — `grep -rn "dedicated verify-report.md\|dedicated \`verify-report.md\`" catalog/recipes/plan-build-flow`, matches in recipe.toml, SKILL and README
- **S3: PASS** — `grep -n "no install MUST be offered" odd/changes/bugs-b-docs/specs/harness-env-scaffold/spec.md`, matches the guidance-only scenario
- **S4: PASS** — `grep -rn "available_skills\|auto-invoke table\|depth classifier" bundled-commands bundled-skills catalog/recipes/plan-build-flow/recipe.toml`, no match

## Log

- **L1** — Lee y ejecuta .git/encargos/08-bugs-conciliacion.md (los 18 candidatos de tu informe triageados por Robert/Cody en 3 lotes: A1 contrato/pérdida de datos, A2 endurecimiento de validación, B specs/docs honestos; un change ODD + PR por lote, sin mergear). Cierra con LISTO bugs-conciliacion o LOTE LISTO por tanda.
- **L2** — you wrote the docs and the delta
````

- **L3** — Also corrected `odd/specs/recipe-init-contract` (the read-only requirement still named the deleted `lib/_internal/recipe-init.py`), `internal/sync/sync.go` help text, `docs/ai-specs-toml.md` (direnv guidance only) and `docs/recipes-catalog.md` (mandatory tracker consult).

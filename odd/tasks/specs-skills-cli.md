# Barrido specs 2 — skills, cli-literacy, contexto (batch 1)

## Specs

- S1. Every requirement naming a deleted `lib/*.sh` or `lib/_internal/*.py` SHALL be restated against the
  Go implementation, keeping the behavioral claim unchanged.
- S2. `skills-commands` SHALL state `skills list` prints four sections (Registered deps, Bundled skills
  (CLI-shipped), Local skills, Available catalog skills), and that a value-taking flag with no value
  exits 1.
- S3. `skill-registry-artifact` SHALL be removed as a domain: the registry writer is gone, only
  rules-audit reads `.atl/skill-registry.md`, and `<available_skills>` is not rendered into AGENTS.md.
- S4. `skill-source-precedence` SHALL record the four-tier order local > recipe (cache) > dep
  (`ai-specs/.deps` then cache) > bundled, and SHALL re-scope the "missing skill" failure to recipe
  materialization (`bundled skill not found: <src path>`).
- S5. `skill-frontmatter-contract` SHALL state the metadata is validated by `ai-specs skills validate`
  (invoked by the skill-sync bundled skill), never by sync.
- S6. `context-precedence` SHALL point at `catalog/skills/context-precedence/SKILL.md` and SHALL state
  that AGENTS.md carries the recipe's conflict-policy rules and does not repeat the precedence order.
- S7. `context-precedence` DELTA MODIFIED keeps its canonical H1; the `harness-cli-literacy`
  "materializes into projects (.new sidecars)" requirement SHALL be removed (init/sync only flatten into
  `{cache}/.bundled/skills/`).

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S2 | worker | one |
| T2 | S3-S5 | worker | one |
| T3 | S6-S7 | worker | one |

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-specs-skills-cli/plan.md)

````markdown
## Tasks

| ID | Spec | Tarea | Ruta | Commit |
|----|------|-------|------|--------|
| T1 | S1, S2 | Delta for skills-commands (list four sections, value-flag exit 1, remove, add-dep); S1 sweep across all six domains | worker | pending |
| T2 | S3, S4, S5 | Deltas for skill-registry-artifact, skill-source-precedence, skill-frontmatter-contract | worker | pending |
| T3 | S6, S7 | Deltas for context-precedence and harness-cli-literacy | worker | pending |

## Verification

- **S1: PASS** — `grep -rLE "lib/_internal|lib/[a-z-]+\.sh|skills-add\.sh|bin/ai-specs" odd/changes/specs-skills-cli/specs`, lists all six deltas (none names a deleted script)
- **S2: PASS** — `grep -n "ERROR: --id requires a value" odd/changes/specs-skills-cli/specs/skills-commands/spec.md`, matches the value-flag requirement
- **S3: PASS** — `grep -n "Skill registry artifact and writer are retired" odd/changes/specs-skills-cli/specs/skill-registry-artifact/spec.md`, matches the retirement requirement
- **S4: PASS** — `grep -n "bundled skill not found: <src path>" odd/changes/specs-skills-cli/specs/skill-source-precedence/spec.md`, matches the re-scoped failure
- **S5: PASS** — `grep -n "ai-specs skills validate" odd/changes/specs-skills-cli/specs/skill-frontmatter-contract/spec.md`, matches the validator statement
- **S6: PASS** — `grep -n "catalog/skills/context-precedence/SKILL.md" odd/changes/specs-skills-cli/specs/context-precedence/spec.md`, matches the new path
- **S7: PASS** — `grep -n "REMOVED Requirements" odd/changes/specs-skills-cli/specs/harness-cli-literacy/spec.md`, matches the removal block

## Log


- **L2** — batch-1 half; T1-T3 land in one PR (`feat/specs-skills-cli`). The `## Verification` rows are
  presence greps on the deltas; the real proof is `ai-specs specs promote specs-skills-cli --root .` (needs
  `--allow-removed` for the S7 REMOVED block), run by the parent.
````

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: batch-1 half; T1-T3 land in one PR (`feat/specs-skills-cli`).

L3 (evidence): PR #670 holds this change; `ai-specs gates premerge specs-skills-cli --root .` reads `premerge-guardian: OK`. One review slice, no merge.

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

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: batch-1 half; T1-T3 land in one PR (`feat/specs-skills-cli`).

L3 (evidence): PR #670 holds this change; `ai-specs gates premerge specs-skills-cli --root .` reads `premerge-guardian: OK`. One review slice, no merge.

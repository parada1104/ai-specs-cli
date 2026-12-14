# rob-7-session-context (ODD)

ROB-7: retire the `session-context` recipe and move the single context precedence and the
bilingual session bootstrap into the core bundled skills. Branch
`feat/rob-7-session-context`; local commits only, no push, no PR.

## Specs

- **S1** — «Recipe `session-context` retirada del catálogo.»
- **S2** — «Eliminadas las 4 listas de precedencia contradictorias y el espejo desfasado
  `catalog/skills/context-precedence` (`#77`).» The four lists: the `context-precedence`
  skill order, its drifted catalog mirror, the recipe `[[provides.brief.conflict_policy]]`
  hierarchy ("Tracker controls work state; vault controls…"), and the `session-bootstrap`
  Rules truth list ("tracker = work-state truth, SDD artifacts = spec truth…").
- **S3** — «Precedencia única y bootstrap bilingüe integrados en los skills base de
  `ai-specs`.» Bilingual = the referential-ambiguity triggers are listed in Spanish and English.
- **S4** — «`ai-specs sync` en proyectos que tenían `session-context` no falla y limpia la
  referencia obsoleta.»
- **S5** — Verification: «Implementa con tests y goldens/contratos, corre go test,
  scripts/verify-cli-sums.sh, ai-specs gates premerge --root . --base origin/development y
  validate.sh. Haz commits locales y avísame al terminar (sin push todavía).»
- Out of scope: «No agregar ledger nuevo para sesión (el estado vive en Engram + change +
  tracker).»

## Tasks

- [ ] T1 — S2, S3 — inline — core `bundled-skills/context-precedence` + `bundled-skills/session-bootstrap`, spec deltas — commit: _pending_
- [ ] T2 — S4 — inline — sync drops a retired `[recipes.session-context]` segment with a notice; orphan cleanup removes its cache — commit: _pending_
- [ ] T3 — S1, S2 — inline — delete the recipe and the catalog mirror; update init defaults, rules-audit, templates, docs, tests, goldens — commit: _pending_
- [ ] T4 — S5 — inline — rebuild `bin/SHA256SUMS`, promote/archive deltas, full gates — commit: _pending_

## Log

- **L1** — User request (verbatim): «Implementa ROB-7: [Bloque 3] Retirar session-context y
  absorber precedencia única + bootstrap bilingüe en core. Lee el ticket ROB-7 en Linear y los
  specs/recipes/código relevantes en el repo. Implementa con tests y goldens/contratos, corre go
  test, scripts/verify-cli-sums.sh, ai-specs gates premerge --root . --base origin/development
  y validate.sh. Haz commits locales y avísame al terminar (sin push todavía).»
- **L2** — Linear ROB-7 acceptance criteria quoted in S1–S4; GitHub issue #77 in this repo is an
  unrelated TOML-serialization fix, so `#77` is kept only as the ticket's own reference.
- **L3** — Decision: the single order lives only in the core `context-precedence` skill; the
  brief renderer keeps no built-in precedence text (the canonical spec forbids repeating the
  order in `AGENTS.md`). `session-bootstrap` points to that skill instead of its own list.

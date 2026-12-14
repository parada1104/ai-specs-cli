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

- [x] T1 — S2, S3 — inline + worker (test/golden fix-ups) — core `bundled-skills/context-precedence` + `bundled-skills/session-bootstrap`, spec deltas — commit: 25e68138
- [x] T2 — S4 — inline — sync drops a retired `[recipes.session-context]` segment with a notice; orphan cleanup removes its cache — commit: 192fd530 (with T3: alone it reds the init/sync goldens)
- [x] T3 — S1, S2 — worker — delete the recipe and the catalog mirror; update init defaults, rules-audit, templates, docs, tests, goldens — commit: 192fd530
- [x] T4 — S5 — inline — rebuild `bin/SHA256SUMS`, promote/archive deltas, full gates — commits: 7479250b (sums), de5d02e8 (delta fix), archive = the commit that records this line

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
- **L4** — Consequence of L3: a fresh project with no recipes renders no `## Conflict Policy`
  section (it came only from the retired recipe); delta `runtime-brief-rendering` records it.
  Fresh `init` and the init wizard pre-enable no recipe any more.
- **L5** — Dogfood isolation (`dogfood-verification-isolation`): the repo's own
  `ai-specs/ai-specs.toml`, `ai-specs/.ai-specs.lock` and `AGENTS.md` stay untouched by this
  branch. After release, an ordinary `ai-specs sync` drops `[recipes.session-context]` from them
  by itself (S4); trimming the repo's `[brief] conflict_policy` is a separate follow-up.
- **L6** — `./tests/validate.sh` failed only on go test's default 10m timeout in
  `internal/blackbox` (pre-existing, recorded in ROB-5 L7). `GOFLAGS=-timeout=30m
  ./tests/validate.sh` → `validate.sh: all 3 checks passed` (blackbox 800.704s).
- **L7** — `changes finish` blocked on the REMOVED requirement "Default template pre-enables
  session-context recipe"; the removal follows directly from S1 (the recipe leaves the catalog), so
  it was promoted with `ai-specs specs promote rob-7-session-context --root . --allow-removed`,
  replaced by the ADDED "Default template pre-enables no recipe". `changes finish` then archived
  to `odd/changes/archive/2026-12-14-rob-7-session-context/` with `premerge-guardian: OK`.

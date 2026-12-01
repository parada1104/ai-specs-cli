# artifact-scope-subrepo (ODD)

Under `repo_topology = "monorepo-submodules"` every ODD artifact lives today at the
superrepo root, so a change touching one subrepo still needs a superrepo PR just to
carry its plan and delta, and agent sessions start in the superrepo where stepping on
another repo's files is easy. A new project key `artifact_scope = "root" | "subrepo"`
(default `root`, retrocompatible) makes the whole ODD flow resolve its artifact root in
the repository where the session runs, keeps the manifest central, lets `sync` scaffold
`odd/` in each subrepo target, and lets `changes status` report the same change name in
sibling subrepos without blocking. Migration of existing projects is a documented
runbook plus a doctor report, never a destructive command.

Change name `artifact-scope`; units pair by branch as `feat/artifact-scope-t<N>` with
plans `odd/tasks/artifact-scope-t<N>.md`. Delta: `odd/changes/artifact-scope/specs/plan-build-flow/spec.md`.

## Specs

- **S1** — The superrepo is centralized configuration and nothing else for ODD.
  Verbatim: «El superrepo queda como configuración centralizada: manifiesto `ai-specs.toml`,
  recipes, deps, MCP y el fan-out de `sync` (skills/config derivada a los subrepos) siguen
  ahí. Además puede alojar **solo docs transversales** (README, runbooks); nada de artefactos
  ODD de changes.»
- **S2** — ODD artifacts live in each involved subrepo. Verbatim: «Los artefactos ODD viven
  en cada subrepo involucrado: specs canónicas del repo, `odd/tasks/<change>.md` y
  `odd/changes/<change>/` del repo. Sesiones, worktrees y PRs quedan aislados en ese repo.»
- **S3** — Cross-repo changes are one change per repo, coordinated by name. Verbatim:
  «Change que toca 2+ repos: un change por repo, coordinados por nombre (mismo nombre de
  change en cada repo involucrado). El wiring entre repos lo hace el agente/humano; el CLI
  no inventa un artefacto cross-repo.»
- **S4** — No migration of existing projects in this change, but leave the path. Verbatim:
  «Migración de salones-workspace y melon-alquimia: paso final, después de que el CLI
  soporte la topología. No migres esos proyectos en este change; sí deja el camino (comando
  o procedimiento documentado).»
- **S5** — A manifest option with retrocompatible `root` default drives artifact-root
  resolution. Verbatim: «Una opción de configuración en el manifiesto (nombre a tu criterio
  de diseño, p. ej. `artifact_scope = "subrepo" | "root"`, default retrocompatible `root`)
  que, en topología con subrepos, haga que todo el flujo ODD (plan-build-flow, gates,
  `changes status|next`, archive, ledgers) resuelva el root de artefactos en el subrepo
  donde corre la sesión, no en el superrepo.»
- **S6** — `sync` keeps fanning out derived config and scaffolds `odd/` in each subrepo
  target without duplicating superrepo specs. Verbatim: «`sync` sigue repartiendo config
  derivada desde el superrepo y, con la opción activa, asegura que cada subrepo objetivo
  tenga su estructura `odd/` utilizable (sin duplicar las specs del superrepo: las canónicas
  de cada repo viven en ese repo).»
- **S7** — With the option active the superrepo owes no ODD artifacts, so a transversal
  docs/config session in it needs no plan and no subrepo change. Verbatim: «El superrepo con
  la opción activa no exige artefactos ODD propios: una sesión en el superrepo para trabajo
  transversal de docs/config no debe pedir plan ni change de subrepo.»
- **S8** — Coordination by name: the CLI reports, without blocking, the same change name in
  other subrepos. Verbatim: «Coordinación por nombre: que el CLI pueda al menos informar
  (p. ej. en `changes status`) si detecta el mismo change name en otros subrepos del
  workspace; sin bloquear por eso.»
- **S9** — A migration path for a project whose artifacts live at the root, scope and
  justification decided by the implementer. Verbatim: «Camino de migración para un proyecto
  que hoy tiene los artefactos en la raíz (comando o guía paso a paso; tú decides el alcance
  y lo justificas).»
- **S10** — Tests, docs at repo level, CHANGELOG. Verbatim: «Pruebas y docs al nivel del
  resto del repo; CHANGELOG.»

## Tasks

- T1 — `artifact_scope` resolution core: `internal/planbuild/scope.go` (declared/resolved,
  subrepo detection, invalid value) plus manifest-root discovery used by the manifest
  readers, unit tests. Specs: S5. route: inline. commit: f9dd34d1.
- T2 — Plan-build gate: with the option active the hook looks for the plan in the session's
  own repository and the superrepo owes none; flow tests. Specs: S7, S5. route: inline.
  commit: 4a790a40.
- T3 — `sync` scaffolds `odd/{specs,tasks,changes}` in each subrepo target when active, and
  `doctor` validates the key and reports root-held artifacts. Specs: S6, S9. route: inline.
  commit: pending-this-unit.
- T4 — `changes status` reports the same change name in sibling subrepos (text note + JSON),
  never blocking; `changes next` inherits it. Specs: S8. route: inline. commit: 898e1a95.
- T5 — Docs (`docs/ai-specs-toml.md`, migration runbook, SKILL/README anchors), CHANGELOG,
  delta promotion into `odd/specs/plan-build-flow/spec.md` and archive. Specs: S9, S10.
  route: inline. commit: pending.
- T6 — Validation: both Go modules, full Python suite, real-flow scenario with a fake
  superrepo plus submodule. Specs: S5-S10. route: inline. commit: pending.

## Allowed edit surfaces

`internal/planbuild/**`, `internal/gates/**`, `internal/sync/**`, `internal/cli/**`,
`internal/doctor/**`, `internal/target/**`, `catalog/recipes/plan-build-flow/**`,
`catalog/recipes/worktree-flow/**`, `templates/**`, `docs/**`, `tests/**`, `odd/**`,
`CHANGELOG.md`, `README.md`.

## Log

- **L1** — «Lee y ejecuta el encargo completo en `.git/encargos/01-superrepo-artifact-topology.md`
  (topología: superrepo solo config, artefactos ODD en los subrepos). Sigue el harness de
  ai-specs de este repo de principio a fin.»
- **L2** — Encargo `.git/encargos/01-superrepo-artifact-topology.md`: decisions of Robert
  (2026-12-01), reproduced verbatim as S1-S4; expected outcome as S5-S9; closure line
  `LISTO superrepo-artifact-topology`; PRs per unit into `development`, no merge without
  Robert's authorization. Constraint: do not disturb the active `change-ledger-v2` change
  (T1-T11 merged, T12 pending) nor providers, credentials or gates outside this design.
- **L3** — Design decision (why a per-repo plan and not a cross-repo artifact): the manifest
  stays central and `[project].artifact_scope` declares the policy; artifact paths use the
  session's repository while manifest readers discover the central manifest from a submodule.
  Resolution only diverges when the option is active and the session runs inside a submodule,
  so `root` keeps today's behavior byte-identical.
- **L4** — Design decision (migration, S9): a runbook plus a `doctor` report, not a mover
  command. Moving artifacts spans repositories with independent branches, worktrees and PRs,
  so an automated mover would be destructive and untestable across real topologies; the
  report names exactly the files to move and the runbook orders the steps. Recorded here as
  the justification S9 asks for.
- **L5** — Promotion deferred, with reason (S10 satisfied for docs and CHANGELOG; the delta
  stays in `odd/changes/artifact-scope/`). `ai-specs specs promote artifact-scope` refuses
  because the merged-but-never-promoted change `odd/changes/plan-build-odd-companion/` also
  declares a delta on the same domain, and because the canonical `plan-build-flow` spec
  lives in `openspec/specs/plan-build-flow/spec.md` (30 requirements) while `odd/specs/`
  carries only `tracker-ledger` and `worktree-flow`. Promoting into `odd/specs/` now would
  fork the domain with a 3-requirement canonical file instead of composing it. The
  companion change still holds 3 unpromoted ADDED requirements (execution modes, ODD
  workspace, plan pairing), so archiving it as delivered would drop them. Which tree is
  canonical for `plan-build-flow` is the open decision recorded in
  `odd/tasks/change-ledger-v2.md` T12 (T10 L9) — not this change's to make. T5 therefore
  delivers the docs, the runbook, the SKILL/README rule and the CHANGELOG entry, and the
  promotion is carried as one unit after that decision.
- **L6** — Robert's decision on L5 (2026-12-01): keep the promotion deferred («Dejarlo
  diferido (estado actual)»). The delta stays in `odd/changes/artifact-scope/`, the
  companion change is not touched, and no second canonical `plan-build-flow` tree is
  created. The promotion is one unit to run after the odd↔openspec canonical decision
  (change-ledger-v2 T12 / T10 L9); until then the change carries its delta as evidence and
  `ai-specs gates premerge` reports `OK (light, change artifact-scope-t5)`.

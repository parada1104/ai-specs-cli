# rob-9-plan-build-trello (ODD)

ROB-9: `plan-build-flow` must work when the change lives in a subrepo (including a linked
worktree of a submodule), and `trello-mcp-workflow` loses its contradictions. Bug fix
against the existing canonical requirement "Artifact scope per repository" (a session
inside a submodule discovers the central manifest), so no spec delta. Branch
`feat/rob-9-plan-build-trello`; local commits only, no push, no PR.

## Specs

- **S1** — «`plan-build-flow` en subrepos: Opera correctamente cuando el cambio vive en un
  subrepo (rutas relativas/absolutas, resolución del ledger, `ai-specs changes`, y gates sin
  asumir siempre raíz standalone).»
- **S2** — «Pruebas unitarias / blackbox / PTY que cubran ejecución desde superrepo y desde
  worktree de subrepo.»
- **S3** — «Eliminada sintaxis rota de env `TRELLO_*` en `init.md` para `mcprender`/MetaMCP.»
- **S4** — «Resuelta contradicción con Board Guard en `SKILL.md`.»
- **S5** — «Unificado `Review` vs `In Review`.»
- **S6** — «Pineado `npx` (versión explícita / sin `@latest` o sin pin).»
- **S7** — «Corregidas menciones a `worktree-gate` sin `ai-specs`.»
- **S8** — Verification: «TDD estricto en código Go y validación de recetas/templates/skills
  afectados. Prueba real de CLI con PTY (...) verificando efectos reales de `plan-build-flow`
  en subrepo. Si cambió código Go o assets embebidos: regenerar `bin/SHA256SUMS` con
  `go1.24.13` (`scripts/build-cli.sh`) y verificar `verify-cli-sums.sh`. `ai-specs gates
  premerge --root . --base origin/development` en `OK`. `./tests/validate.sh` en verde.
  Árbol limpio y evidencia en `odd/tasks/rob-9-*.md` + Engram.»
- Out of scope: «No implementar todavía el soporte de Linear ni la migración automática a
  `tracker-flow` (cubierto en `ROB-14`).»

## Tasks

- T1 — Scope resolution recognizes a linked worktree of a submodule (inside or outside the
  superrepo) through the Git common dir `<super>/.git/modules/<name>`; unit tests with a real
  submodule + linked worktrees. Specs: S1, S2. route: inline. commit: pending.
- T2 — `changes status` sibling note does not list the session's own subrepo when the session
  runs in its linked worktree; `--root` relative paths resolve from superrepo and subrepo.
  Built-binary flow tests from superrepo and subrepo worktree. Specs: S1, S2. route: inline.
  commit: pending.
- T3 — PTY test against the built binary: plan-build gate in a subrepo worktree resolves the
  central `odd` mode. Specs: S2, S8. route: inline. commit: pending.
- T4 — `trello-mcp-workflow` prose fixes (init.md env, Board Guard, Review list, npx pin,
  `ai-specs worktree-gate`). Specs: S3-S7. route: inline. commit: pending.
- T5 — Regenerate `bin/SHA256SUMS`, `verify-cli-sums.sh`, `./tests/validate.sh`, premerge
  gate, CLI PTY run, evidence + Engram. Specs: S8. route: inline. commit: pending.

## Log

- L1 — User request (verbatim): «Lee /Users/robert/proyectos/nnodes/ai-specs-cli/.git/encargos/rob-9.md
  y ejecuta ROB-9 con TDD en esta rama feat/rob-9-plan-build-trello, commits locales y
  verificación completa (incluida prueba real CLI con PTY). Sin push ni PR; avísame al terminar.»
- L2 — Reproduced with the base binary (fixture: super with `artifact_scope="subrepo"`,
  `mode="odd"`, real submodule `apps/api`, linked worktrees `.worktrees/apps-api-feat-x` and
  `../outside-wt`): `changes status --json` in both worktrees reports a `tier` posture
  (openspec only) and `plan: none` despite `odd/changes/foo/specs/api/spec.md`; the
  submodule main checkout resolves correctly. Root cause: `planbuild.isSubrepoOf` /
  `centralManifestRoot` only match the main checkout path or `--show-superproject-working-tree`,
  which a linked worktree lacks.

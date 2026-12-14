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
  submodule + linked worktrees. Specs: S1, S2. route: inline. commit: 18d28127.
- T2 — `changes status` sibling note does not list the session's own subrepo when the session
  runs in its linked worktree; `--root` relative paths resolve from superrepo and subrepo.
  Built-binary flow tests from superrepo and subrepo worktree. Specs: S1, S2. route: inline.
  commit: af7def91.
- T3 — PTY test against the built binary: plan-build gate in a subrepo worktree resolves the
  central `odd` mode. Specs: S2, S8. route: inline. commit: 9db485c7.
- T4 — `trello-mcp-workflow` prose fixes (init.md env, Board Guard, Review list, npx pin,
  `ai-specs worktree-gate`). Specs: S3-S7. route: worker (context backstop) + parent fixups. commit: 761c34f3.
- T5 — Regenerate `bin/SHA256SUMS`, `verify-cli-sums.sh`, `./tests/validate.sh`, premerge
  gate, CLI PTY run, evidence + Engram. Specs: S8. route: inline. commit: 048dabe5 (sums) + this evidence commit.
- T6 — R1 (P1, PR #792 review): a foreign ancestor manifest never hides a submodule's Git
  owner; a nested submodule keeps its closer owner. Specs: S1, S2. route: inline (TDD).
  commit: c666f594 + f319592c (fix), 8752de35 (sums).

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
- L3 — T1/T2/T3 RED observed before each fix: unit `TestResolveScopeSubmoduleWorktree*`
  failed on the inner worktree; flow sibling case named `apps/api` from its own worktree;
  both PTY tests failed against the reverted base code (gate looked under
  `openspec/changes/thing/specs/`). GREEN after the fixes.
- L4 — T4 delegated (worker, partial): S3-S7 prose + `trello_prose_contract_test.go` (RED 5/6,
  GREEN 6/6). Parent added the `internal/schema/testdata/schema_golden.json` pin line
  (outside the worker surface), rewrote the `init.md` lines in Spanish to match the file, and
  kept the recipe version (recent recipe.toml changes T9/T10/F2 did not bump it). Pin source:
  `npm view @delorenj/mcp-server-trello version` = 1.8.1. Not fixed (out of scope):
  SKILL.md `ledger_mode` default `warn` vs recipe.toml `ask`.
- L5 — T5: `scripts/build-cli.sh` on go1.24.13, `verify-cli-sums.sh` ok (4 digests);
  `ai-specs gates premerge --root . --base origin/development` → `premerge-guardian: OK`.
  Real CLI PTY run (`python3 pty.fork` against `dist/ai-specs-darwin-arm64`, submodule +
  linked worktree fixture): status from the superrepo with relative `--root` and from the
  worktree both report `plan: delta only` (odd mode, no tier) and no `apps/api` sibling;
  `plan-build-gate` passes a canonical write with the odd delta present and refuses it
  (exit 2, R1 naming `odd/changes/foo/specs/`) without writing the file once the delta is gone.
- L6 — `GOFLAGS=-timeout=30m ./tests/validate.sh` exit 0 on the tree at 048dabe5 plus this
  document: `validate.sh: all 3 checks passed` (`run.sh: all 3 phases passed`).
- L7 — Native review (RDD, escalated item 3, lenses risk/readability/reliability) closed
  approved: lineage `review-dca40b37158bb5a7`, authority burned. One advisory, non-blocking:
  `internal/planbuild/scope.go` `submoduleSuperproject` marker heuristic could document why
  only `/.git/modules/` maps to a superproject and why index > 0.
- L8 — Independent verify (gentle-ai-verify): S1-S5, S7, S8 PASS; S6 closed by the parent
  (`npm view @delorenj/mcp-server-trello@1.8.1 version` → `1.8.1`). Differential base vs
  candidate identical for `artifact_scope` root/absent in submodule worktrees, standalone repos
  and their worktrees, and `sync`/`doctor` in the superrepo; a custom submodule name != path
  works. Advisory: a nested submodule (`super -> apps/mid -> libs/leaf`) whose only manifest is
  the outermost superproject now resolves that manifest (base stayed openspec); a closer
  manifest in `mid` still wins through the ancestor walk.
- L9 — User request (verbatim): «Lee /Users/robert/proyectos/nnodes/ai-specs-cli/.git/encargos/rob-9-r1.md
  y ejecuta con TDD el fix P1 de R1 en esta rama feat/rob-9-plan-build-trello, con commits locales y
  verificación completa. Sin push ni PR; avísame al terminar.» Finding: `centralManifestRoot`
  returned the nearest ancestor manifest first, so a linked worktree of project A's submodule
  inside project B (own `ai-specs.toml`) resolved B and lost A's odd gate. RED observed:
  `TestResolveScopeSubmoduleWorktreeInsideAForeignProjectKeepsTheGitOwner` (root scope, B) and
  `TestSubrepoWorktreeFlow/a_worktree_inside_a_foreign_project_keeps_its_owner's_odd_gate`
  (gate exit 2 naming `openspec/changes/foreign/specs/`). First fix (Git owner first, c666f594)
  regressed the L8 nested case: `TestResolveScopeNestedSubmoduleKeepsTheCloserOwner` RED
  (resolved outermost super, because `submoduleSuperproject` maps the first `/.git/modules/`).
  Final order (f319592c): owning ancestor (`isSubrepoOf`) → Git owner with manifest → bare
  ancestor (previous fallback). GREEN: `go test -count=1 ./internal/planbuild/...`,
  `TestSubrepoWorktreeFlow`; sums regenerated with go1.24.13, `verify-cli-sums.sh` ok (4 digests);
  `ai-specs gates premerge --root . --base origin/development` → `premerge-guardian: OK`.
- L10 — T6 closure: `GOFLAGS=-timeout=30m ./tests/validate.sh` exit 0 on 8752de35
  (`validate.sh: all 3 checks passed`, `run.sh: all 3 phases passed`). Native review (RDD,
  escalated item 3, lenses risk/reliability) closed approved: lineage `review-9409415564baeef8`,
  authority burned, no findings. Independent verify: finding, S1, S2 MET; RED reproduced on
  7618a7d3; differential base vs candidate byte-identical for 10/10 non-foreign scenarios
  (standalone, superproject, submodule checkout, inner/outer worktree, nested closer mid, nested
  outer-only, undeclared nested). Advisory (pre-existing, identical at base): a manifest-less Git
  owner's worktree inside a foreign `artifact_scope = "subrepo"` project still reports
  `Declared/Artifact = subrepo` from that project, with `ManifestRoot = session` and openspec mode;
  no caller routes on it.

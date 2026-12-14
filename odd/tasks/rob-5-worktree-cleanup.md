# ODD Tasks: ROB-5 worktree-flow cleanup.go

Linear ROB-5 (https://linear.app/iram-studios/issue/ROB-5/bloque-2-worktree-flow-cleanupgo-squash-gitlabbitbucket-detached-head).
Branch `feat/rob-5-worktree-cleanup` from `origin/development` `50e36672`. Local commits only: no push, no PR, no merge.

## Specs
- S1: "`cleanup.go` detecta correctamente merges por **squash en GitLab y Bitbucket** (hoy cubre bien GitHub)." Evidence must be local git state ("patch-id / diff vacío contra la rama de integración, o ancestros"); "Un cleanup nunca debe borrar trabajo no integrado." Negative: "rama que NO fue mergeada no se debe limpiar; squash falso positivo".
- S2: "Submódulos en **`detached HEAD`** no rompen ni dejan basura al limpiar el worktree." Negative: "submódulo con cambios sin commitear no se pierde".
- S3: "Worktrees de **superrepo** se limpian sin afectar el repo raíz ni otros subrepos."
- S4: "Al **desactivar `worktree-flow`**, `sync` elimina `runtime.toml` y los **hooks** asociados."
- S5: Out of scope: "lógica de `vcs-flow` o ledger de delivery/PR (es ROB-6)". `go.mod`/`go.sum` of the root module and of the gate module unchanged (zero new dependencies). E2E tests isolated in `mktemp -d` with real git repos; never touch `~/.ai-specs`, the main checkout or real containers.

## Tasks
- [ ] T1 (S1, S5) squash-commit patch-id proof in `gate/runner/cleanup.go` — inline — commit: pending
- [ ] T2 (S2, S5) linked worktree with initialized submodules in detached HEAD — inline — commit: pending
- [ ] T3 (S3, S5) superrepo worktrees in monorepo-submodules passes — inline — commit: pending
- [ ] T4 (S4, S5) sync removes `runtime.toml` and worktree-flow git hooks on disable — inline — commit: pending
- [ ] T5 closing checks: `./tests/validate.sh`, `ai-specs gates premerge --root . --base origin/development`, `bin/SHA256SUMS` if an embedded binary changes — commit: pending

## Log
- L1: "Lee y ejecuta el encargo de ROB-5 en /Users/robert/proyectos/nnodes/ai-specs-cli/.git/encargos/rob-5.md (trabaja solo en este worktree). Deja commits locales verificados, sin push ni PR; avísame al terminar."
- L2: Exploration: `runtime.toml` lives at `<cliHome cache>/runtime.toml` (`internal/projectcache/runtimesnapshot.go:47`) and is never removed when no contributing recipe is enabled; `.git/hooks/post-merge`/`post-checkout` (marker in `internal/sync/worktreecleanup.go:55`) are never removed; agent hook wiring is already pruned by `planRuntimeHookPrune`.
- L3: Existing `squashMergeFixture` tests pin "no gh → preserved" for a squash whose single base commit carries the branch's combined patch; S1 makes that local evidence sufficient, so the provider tests need a squash commit that differs from the branch patch (conflict-resolved squash).

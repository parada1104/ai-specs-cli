# artifact-scope-t3 (ODD)

Unit T3 of `odd/tasks/artifact-scope-subrepo.md`: `sync` gives every subrepo target its
own usable `odd/` tree when the policy is active, and `doctor` validates the key, names
the subrepos that still lack the tree, and reports the artifacts a migration still has to
move from the superproject.

## Specs

- **S6**, **S9** — verbatim in the master plan (`## Specs`); quote them from there.

## Tasks

- T3.1 — `internal/sync/oddscaffold.go`: `artifactScopeIsSubrepo` reads the policy from the
  source manifest and `ensureOddScaffold` creates `odd/{specs,tasks,changes}` in a target
  behind the same write containment as the rest of the mirror. Specs: S6. route: inline.
  commit: pending.
- T3.2 — `internal/sync/syncagent.go`: the scaffold runs as its own `odd/` step inside the
  non-root target branch, after the `ai-specs/.gitignore` step. Specs: S6. route: inline.
  commit: pending.
- T3.3 — `internal/doctor/checks_scope.go` + registration: an unknown value is an ERROR,
  the active policy is an INFO, and a topology without subrepos, a subrepo without `odd/`
  and a superproject still holding change artifacts are WARNs with their exit named.
  Specs: S5, S6, S9. route: inline. commit: pending.
- T3.4 — Coverage: `internal/sync/oddscaffold_test.go` (scaffolded, existing tree
  byte-identical, nothing copied, no scaffold under the default scope) and
  `internal/doctor/checks_scope_test.go` (default quiet, invalid value, scaffold plus
  migration report, quiet once migrated, missing submodule topology). Specs: S6, S9.
  route: inline. commit: pending.

## Log

- **L1** — Master plan T3 entry (scope, specs S6/S9, risk: writing into subrepo targets).
- **L2** — Design (S9, migration): `doctor` reports and `docs/artifact-scope.md` orders the
  steps; no command moves artifacts across repositories, because each move belongs to that
  repository's branch, worktree and PR. The report lists exactly the files involved.
- **L3** — The scaffold creates directories only, no `.gitkeep`: the structure is what a
  session there needs, and the first artifact written into it is what a repository commits.
  Existing content is never rewritten, and no canonical spec is copied.
- **L4** — Step output: `ensureTargetWorkspace` prints `syncing odd/`, and the step's own
  `✓ odd/` follows the compact filter every other step already obeys.

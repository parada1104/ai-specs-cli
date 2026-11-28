# change-ledger-t9 (ODD)

Unit T9 of the change-ledger-v2 redesign: tracker reconciliation, `always|ask|off` per
provider and the decision menu on disagreement. Master plan: `odd/tasks/change-ledger-v2.md`
(entry T9). Read T8b's plan (`odd/tasks/change-ledger-t8b.md`, L6-L8) first: it is the
immediate predecessor.

## Specs

- **S6**, **S7** — verbatim in the master plan (`## Specs`); quote them from there, never
  paraphrase.
- **S16** — A worktree that is not a change owes nothing (master plan, verbatim there).

## Tasks

- T9.1 — Tracker mode config `always|ask|off`, generic per provider (Trello card, Jira
  issue, OpenProject work package), `ask` by default once a tracker is enabled. Specs: S6.
  route: pending. commit: pending.
- T9.2 — `ask` reusing the worktree mechanics: no TTY ⇒ inform and continue, recording
  the answer once; a workstream is never asked for an item. Specs: S6, S16.
  route: pending. commit: pending.
- T9.3 — Disagreement tracker↔change: report and offer the decisions, recommending one
  from the facts; the chosen decision is appended once and not re-asked. Specs: S7.
  route: pending. commit: pending.
- T9.4 — Carried from T8b (L3 below): resolve or re-carry each with a reason.
  route: pending. commit: pending.
- T9.5 — Validation: real flow, RED with the base binary, both Go modules,
  `ledger_cleanup_flow.sh`, the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

To be confirmed when T9 starts (expected: `internal/cli/`, `internal/gates/`,
`catalog/recipes/worktree-flow/gate/ledger/`, `catalog/recipes/worktree-flow/gate/runner/`,
the tracker recipes' adapter code, `tests/`, `odd/tasks/change-ledger-t9.md`).

## Log

- **L1** — Mandate, verbatim (Robert, for T8b; same shape per unit): «implementar → GREEN →
  commit → validar con flujo real y RED → revisión nativa; si se traba (paso de
  validación, presupuesto de diff, etc.) no insistas: avísame con la línea LISTO
  REVISAR-T8b y reviso yo. Con aprobación (nativa o mía): PR a development (documenta la
  excepción si aplica) → merge → ai-specs sync del repo (PR si hay diff).» «Antes del
  merge: handoff en Engram y worktree de T9 desde development con su rama y plan (el hook
  retirará este worktree y tu cwd).» «Scratch único /private/tmp/change-ledger-v2/t8b. No
  retires worktrees ni ramas a mano.» «Si la revisión nativa se traba, Cody revisa
  directamente.»
- **L2** — Master plan entry T9 (scope, tests, risks — provider calls from the CLI stay
  behind the adapter and idempotent —, deps T5, T7, ~500 lines).
- **L3** — Carried from T8b's native review (lineage `review-59c95b1794899006`, approved
  on `ecd74752` after one correction; advisories kept out of T8b so its approved head
  stays exact), verbatim ids and locations:
  - `R1-cleanup-stale-authorization` (`gate/runner/cleanup.go:628`, refuted by the
    provider; kept as a note): cleanup snapshots the targets once per pass and the locked
    close does not re-check that the target used as proof is still current, so an override
    written mid-pass is not honoured by that pass.
  - `R2-cleanup-doc-split` (`gate/runner/cleanup.go:316-319`): `cleanupTargets` was
    inserted between `closeLedgerBeforeRemoval`'s doc comment and the function; move the
    comment back onto its function.
  - `R2-premerge-test-slug` (`internal/cli/gates_test.go:385`):
    `TestGatesPremergeResolvesTheChangeWithoutASlug` now passes a positional `child`; restore
    the no-slug path or rename the test with the reason.
  - `R2-target-value-duplicate` (`internal/cli/changesstatus.go:786-791`): `statusTargetValue`
    duplicates `targetValue` (`internal/cli/changestarget.go`); keep one.
  - Resolved inside T8b's correction (no carry): `R2-task-dangling-L8`, `R3-002`, `R3-003`.
- **L4** — Also carried from T8b (parent's own reservations): the write gate
  (`plan-build-gate`) still grades an epic child against the project base, not its recorded
  target (hot path, left out of T8b on purpose; candidate for T10/T11); an older binary
  that saves the worktree section drops the new `targets` field (accepted: versions ship
  together); the CHANGELOG `[Unreleased]` entry for `changes target` and the premerge
  posture rides the post-merge docs/sync PR of T8b if it is not there yet.
- **L5** — This branch was cut from `development@c0cf0ceb` before T8b merged; rebase it onto
  `development` after that merge before starting. Traps carried from T7/T8/T8b: pi-lens LSP
  binds the MAIN worktree (only `go build`/`vet`/`test` count); the gate is its own Go
  module; fixture repos must commit `ai-specs/ai-specs.toml` in their base; synced hooks in a
  real-flow fixture run cleanup on every merge/checkout (use `git -c core.hooksPath=/dev/null`
  for the steps a check must control); run the Python suite directly
  (`python3 -m unittest discover -s tests -p 'test_*.py'`, ~10 min, one pre-existing failure
  `test_skill_never_recommends_delete_branch`); a merge retires the worktree and the cwd;
  `gentle_review` needs a full 40-character `baseRef`; `gentle_review_run` with `escalate` +
  `requestContextPath` runs the whole review in one call.

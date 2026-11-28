# change-ledger-t8b (ODD)

Unit T8b of the change-ledger-v2 redesign: the integration target per worktree, recorded
in the worktree ledger and read by `changes status`/`next`, the local merge proof and
`worktree-cleanup`. Master plan: `odd/tasks/change-ledger-v2.md` (entry T8b); T8's plan
(`odd/tasks/change-ledger-t8.md`, L5-L7) is the immediate predecessor and must be read
first.

## Specs

- **S1** — Integration target per worktree, verbatim (Robert, relayed by Cody at T7's
  close): «destino de integración por worktree en el ledger de worktree (inferido de la
  rama de origen, p. ej. las ramas que salen de una épica integran en epic/x; override
  explícito por CLI; el toml del proyecto queda como default y no se toca; status/next,
  prueba de merge y cleanup lo usan).»
- **S16** — A worktree that is not a change owes nothing (master plan, verbatim there).

## Tasks

- T8b.1 — The integration-target fact per worktree row, inferred from the branch it was
  cut from and recorded when the row is written; never guessed at removal time. Specs: S1.
  route: pending. commit: pending.
- T8b.2 — The explicit CLI override, recorded as a worktree-ledger decision; it wins over
  the inference. The project's toml (`base_branch`/`integration_branch`) stays the default
  and is never rewritten. Specs: S1. route: pending. commit: pending.
- T8b.3 — Consumers: `changes status`/`next` (the `integration` phase and the merge
  proof), the local merge proof and `worktree-cleanup` read the per-worktree target;
  `gates premerge` applies the `require` posture (carried from T8 L7). Specs: S1, S16.
  route: pending. commit: pending.
- T8b.4 — Carried from T8 (L3 below): resolve or re-carry each one with a reason.
  route: pending. commit: pending.
- T8b.5 — Validation: real flow (a branch cut from `epic/x` reports `epic/x` and is proven
  merged only into it; the override wins; a project without either keeps the toml default;
  cleanup removes a worktree merged into its own target and keeps one merged only into the
  project default), RED with the base binary, both Go modules, `ledger_cleanup_flow.sh`,
  the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

To be confirmed when T8b starts (expected: `internal/cli/`, `internal/gates/`,
`internal/planbuild/`, `catalog/recipes/worktree-flow/gate/ledger/`,
`catalog/recipes/worktree-flow/gate/runner/`, `tests/`, `odd/tasks/change-ledger-t8b.md`).

## Log

- **L1** — Mandate, verbatim (Robert, for T8; same shape per unit): «implementar → GREEN →
  commit → validar con flujo real y RED → revisión nativa; si se traba (paso de
  validación, presupuesto de diff, etc.) no insistas: avísame con la línea LISTO
  REVISAR-T8 y reviso yo. Con aprobación (nativa o mía): PR a development (documenta la
  excepción si aplica) → merge → ai-specs sync del repo (PR si hay diff).» «Antes del
  merge: handoff en Engram y worktree de T8b desde development con su rama y plan (el
  hook retirará este worktree y tu cwd).» «Scratch único /private/tmp/change-ledger-v2/t8.
  No retires worktrees ni ramas a mano.» «si la revisión nativa se traba, Cody revisa
  directamente (no se lanzan revisores aparte).»
- **L2** — Master plan entry T8b (scope, tests, risks — cleanup is destructive, the target
  must be a recorded fact —, deps T8, ~400 lines) plus its T8 carry: `gates premerge` does
  not apply the `require` posture yet.
- **L3** — Carried from T8's native review (lineage `review-7ca5c5c142da591e`, approved
  on `fe536255`; five non-blocking advisories kept out of T8 so its approved head stayed
  exact), verbatim ids and locations:
  - `R2-next-test-duplicate-call` (`internal/cli/changesnext_test.go:142-145`): a repeated
    `nextFlowRun` call under a comment about `--ledger`, which `next` does not take; drop it
    and move the comment to the `status --ledger plan` assertion.
  - `R2-posture-none-advice` (`internal/cli/changesstatus.go:436-445`): merge facts and
    R3-R5 are collected for every phase with a change, so a phase with no checkpoint
    (merged, cleaned, integration) can print advice beside `posture none` and pays the
    numstat call; guard the collection on `report.Checkpoint != ""`.
  - `R2-root-comment-merged` (`internal/cli/changesstatus.go:219`): the `report` field's
    doc comment got joined onto the `root string` line; restore both.
  - `R3-001` (`internal/gates/posture.go:73-75`): an unreadable or malformed manifest
    silently selects the default advise posture; a project that opted into `require` must
    get a note saying enforcement could not be loaded.
  - `R3-002` (`internal/planbuild/git.go:99-104`): numstat records that do not parse, and
    binary files, count zero lines while the size is reported known; note an unmeasurable
    size instead of letting a binary-only change pass R3 silently.
- **L4** — This branch was cut from `development@1daa0408` before T8 merged (PR #630,
  head `fe536255`); rebase it onto `development` after that merge before starting.
  Traps carried from T7/T8: pi-lens LSP binds the MAIN worktree (only `go build`/`vet`/
  `test` count); the gate is its own Go module; fixture repos must commit
  `ai-specs/ai-specs.toml` in their base, and editing it in a fixture is itself a product
  change (a workstream fixture must carry its config in the base commit); run the Python
  suite directly (`python3 -m unittest discover -s tests -p 'test_*.py'`, ~10 min, one
  pre-existing failure `test_skill_never_recommends_delete_branch`); a merge retires the
  worktree and the cwd; `gentle_review` needs a full 40-character `baseRef`.

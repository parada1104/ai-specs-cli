# change-ledger-t10 (ODD)

Unit T10 of the change-ledger-v2 redesign: the removals cleanup — the pieces the redesign
deletes, with the use-case migration spelled out. Master plan: `odd/tasks/change-ledger-v2.md`
(entry T10, which holds the scope, the migration of `changes start --none`, tests, risks
and T8's carried items). Read T9's plan (`odd/tasks/change-ledger-t9.md`, L7-L9) first: it
is the immediate predecessor.

## Specs

- **S1**, **S9**, **S16** — verbatim in the master plan (`## Specs`); quote them from there,
  never paraphrase.

## Tasks

- T10.1 — Delete `PersistConflict` and `AppendDecisionToPrimary` (no production caller),
  the `archive-close` duplicate checkpoint, the folder matcher as a flow trigger, the
  retired `worktree-gate.sh` launcher and its README promise. Specs: S1, S9.
  route: pending. commit: pending.
- T10.2 — `## Tracker` stops being a bind requirement: the change↔item link is the
  ledger row `ai-specs changes tracker --link` writes (T9). Remove the md bind fallback
  (`trackerGateApplyStartBind`, `tracker.ResolveProviderItem`) and the md-sourced evidence,
  or give the code side a non-md source; decide from facts. Specs: S1, S9.
  route: pending. commit: pending.
- T10.3 — Migrate the two uses of `changes start --none` (master plan L8 inventory, 12
  call sites) and retire the verb once its deprecation window has passed. Specs: S16.
  route: pending. commit: pending.
- T10.4 — Carried items (L3, L4): resolve or re-carry each with a reason.
  route: pending. commit: pending.
- T10.5 — Validation: real flow, RED with the base binary, both Go modules,
  `ledger_cleanup_flow.sh`, the full Python suite, and a grep guard proving that the
  retired symbols are gone. route: pending. commit: pending.

## Allowed edit surfaces

To be confirmed when T10 starts (expected: `internal/cli/`, `internal/tracker/`,
`internal/gates/`, `catalog/recipes/worktree-flow/gate/`, `catalog/recipes/*/README.md`,
`tests/`, `docs/`, `odd/tasks/change-ledger-t10.md`).

## Log

- **L1** — Mandate, verbatim (Robert, for T9; same shape per unit): «implementar → GREEN →
  commit → validar con flujo real y RED → revisión nativa; si se traba (paso de
  validación, presupuesto de diff, etc.) no insistas: avísame con la línea LISTO
  REVISAR-T9 y reviso yo. Con aprobación (nativa o mía): PR a development (documenta la
  excepción si aplica) → merge → ai-specs sync del repo (PR si hay diff).» «Antes del
  merge: handoff en Engram y worktree de T10 desde development con su rama y plan (el hook
  retirará este worktree y tu cwd). Después del merge no sigas en esta sesión: responde con
  la línea LISTO T9 sola. Scratch único /private/tmp/change-ledger-v2/t9. No retires
  worktrees ni ramas a mano.» Robert's T9 decision that binds T10.2: «El vínculo
  change↔card lo resuelve el CLI, nunca un texto en un md.»
- **L2** — Master plan entry T10 (scope, migration of `start --none`, tests, risks — delete
  nothing still reachable, search callers before each removal —, deps T2, T3, T6, T9,
  ~350 lines).
- **L3** — Carried from T9's native review (lineage `review-ef388a43a23b7c02`, approved on
  `ce44cfce` after one correction; advisories kept out of T9 so its approved head stays
  exact), verbatim ids and locations:
  - `R1-unquoted-root-in-advice` (`internal/cli/trackercardgate.go:822`, refuted by the
    provider) / `R3-002` (`trackercardgate.go:815`): the suggested `changes tracker`
    commands interpolate the root without shell quoting; a checkout path with spaces
    breaks a copied command. Quote it and cover a path with spaces.
  - `R2-off-detected-by-message-prefix` (`trackercardgate.go:406-408`): the host
    recognizes a deliberate `off` by the predicate's skip text; expose the resolved mode
    instead of matching prose.
  - `R2-tracker-payload-marshal-triplicate` (`internal/cli/changestracker.go:247-277`):
    three dead marshal-error branches; one helper or literal.
  - `R2-tracker-recorded-claim-on-silent-off` (`changestracker.go:291-294`): resolved by
    T9's correction (`ce44cfce`); `Mode: "off"` is still hardcoded from an empty output.
  - `R2-value-helper-redundant-ok` (`changestracker.go:88-95`): the `(string, bool, bool)`
    helper carries a redundant `ok`.
- **L4** — Carried from T9 (L9) and earlier: `R1-cleanup-stale-authorization`
  (`gate/runner/cleanup.go`, cleanup snapshots targets once per pass; kept as a note since
  T8b); the code side of the tracker evidence is read only from an active openspec change
  (`tracker.ChangeSlug`), so ODD worktrees cannot show a disagreement (T10.2 decides its
  source); the retired reference script `catalog/recipes/trello-mcp-workflow/hooks/
  tracker-card-gate.sh` still holds the pre-T9 text (T10.1 or T11); the write gate still
  grades an epic child against the project base (T8b L4); T8's carried notes in the master
  plan T10 entry.
- **L5** — This branch was cut from `development@e2d270a8` before T9 merged; rebase it onto
  `development` after that merge before starting. Traps carried from T7-T9: pi-lens LSP
  binds the MAIN worktree (only `go build`/`vet`/`test` count); the gate is its own Go
  module; fixture repos must commit `ai-specs/ai-specs.toml` in their base; synced hooks in a
  real-flow fixture run cleanup on every merge/checkout (`git -c core.hooksPath=/dev/null`);
  run the Python suite directly (`python3 -m unittest discover -s tests -p 'test_*.py'`,
  ~10 min, one pre-existing failure); a deliberate recipe schema change needs its entry in
  `internal/schema/testdata/schema_golden.json`; a merge retires the worktree and the cwd;
  `gentle_review` needs a full 40-character `baseRef`; `gentle_review_run` with `escalate` +
  `requestContextPath` runs the whole review in one call, and resuming by lineageId after the
  correction commit runs the validator and the acknowledgement.

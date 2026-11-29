# change-ledger-t11 (ODD)

Unit T11 of the change-ledger-v2 redesign: real-flow coverage and docs for the composed flow
and the workstream. Master plan: `odd/tasks/change-ledger-v2.md` (entry T11: scope, tests,
risks, carried items from T8 and T10). Read T10's plan (`odd/tasks/change-ledger-t10.md`,
L6-L8) first: it is the immediate predecessor and it re-carried its leftovers here.

## Specs

- **S15**, **S16** — verbatim in the master plan (`## Specs`); quote them from there, never
  paraphrase.

## Tasks

- T11.1 — Extend `tests/scenarios/ledger_cleanup_flow.sh` and add
  `tests/scenarios/change_status_flow.sh` (including the workstream case). Specs: S15, S16.
  route: pending. commit: pending.
- T11.2 — Docs for the composed flow: `docs/{recipes-catalog,runtime-hooks}.md`, the recipe
  READMEs and the `plan-build-flow` SKILL; each doc edit tied to an S#. Specs: S15, S16.
  route: pending. commit: pending.
- T11.3 — T8 carried items (master plan T11 entry): `.ai-specs/` in the managed ignore
  block; `product_exclude`, `require`, `risk_thresholds` documented; `changes workstream`
  printing the scope notes. route: pending. commit: pending.
- T11.4 — T10 carried items (L3): resolve or re-carry each with a reason.
  route: pending. commit: pending.
- T11.5 — Validation: the scenarios themselves, RED with the base binary where behaviour
  changes, both Go modules, the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

To be confirmed when T11 starts (expected: `tests/scenarios/`, `docs/`, `catalog/recipes/*/`,
`internal/sync/` for the ignore block, `internal/cli/changes*.go` for the workstream notes,
`odd/tasks/change-ledger-t11.md`).

## Log

- **L1** — Mandate, verbatim (Robert, for T10; same shape per unit): «implementar → GREEN →
  commit → validar con flujo real y RED → revisión nativa; si se traba (paso de validación,
  presupuesto de diff, etc.) no insistas: avísame con la línea LISTO REVISAR-T10 y reviso yo.
  Con aprobación (nativa o mía): PR a development (documenta la excepción si aplica) → merge
  → ai-specs sync del repo (PR si hay diff).» «Antes del merge: handoff en Engram y worktree
  de T11 desde development con su rama y plan (el hook retirará este worktree y tu cwd).
  Después del merge no sigas en esta sesión: responde con la línea LISTO T10 sola. Scratch
  único /private/tmp/change-ledger-v2/t10. No retires worktrees ni ramas a mano.» «Si la
  revisión nativa se traba, Cody revisa directamente.»
- **L2** — Master plan entry T11 (scope, tests: the scenarios themselves, risks: docs drift is
  what caused this audit — tie each doc edit to an S#, deps T7-T9, ~400 lines).
- **L3** — Carried from T10 (its L6-L8, approved by Cody's direct review on `f04d0dc7`):
  - The reference script `catalog/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh`
    keeps its own `lib catalog bin src` list and `TRACKER_CARD_GATE_PATHS`; the
    schema-required `script =` still names it and two Python suites drive it. Retire it like
    T10 retired `worktree-gate.sh` and `plan-build-gate.sh` (keep the `script =` path as the
    CLI-served selector / prune marker), or record why it stays.
  - `openspec/specs/worktree-flow/spec.md` still specifies the materialized launcher
    («both shims MUST invoke the same materialized worktree-gate.sh script»): canonical-spec
    drift.
  - The read-only `ai-specs tracker evidence|slug` verbs still read `## Tracker` from md;
    after T10 nothing in the gate consumes that evidence. Decide whether they stay.
  - A non-md source for the code side of the tracker evidence (T10 made it unavailable).
  - T8's notes: the shadowed-row note printed once across invocations (needs a recorded
    acknowledgement, a write), `--rebuild`, one note owner per gate invocation.
  - The write gate still grades an epic child against the project base (T8b L4).
  - `R1-cleanup-stale-authorization` (`gate/runner/cleanup.go`): kept as a note since T8b.
- **L4** — This branch was cut from `development@28e0fc72` before T10 merged; rebase it onto
  `development` after that merge before starting (T10 also updates the master plan's T10/T11
  entries). Traps carried from T7-T10: pi-lens LSP binds the MAIN worktree (only
  `go build`/`vet`/`test` count); the gate is its own Go module; fixture repos must commit
  `ai-specs/ai-specs.toml` in their base; synced hooks in a real-flow fixture run cleanup on
  every merge/checkout (`git -c core.hooksPath=/dev/null`); run the Python suite directly
  with Python 3.11+ (`/opt/homebrew/bin/python3 -m unittest discover -s tests -p 'test_*.py'`,
  ~10 min, one pre-existing failure); a deliberate recipe text change needs its mirror in
  `internal/schema/testdata/schema_golden.json` (apply it by diffing old/new `recipe.toml`
  values) and may move `tests/behavior/goldens/*` hashes (`tests/behavior/run.py --update`);
  Go VCS stamping in a linked worktree shows the main checkout's HEAD (prove a binary by
  behaviour); native review cannot run above ~3,000 changed lines
  (`lens_context_budget_exceeded`), so keep the unit small or split it into chained commits.

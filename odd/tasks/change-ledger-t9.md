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
  route: gentle-ai-worker (L8). commit: `15f765b3`.
- T9.2 — `ask` reusing the worktree mechanics: no TTY ⇒ inform and continue, recording
  the answer once; a workstream is never asked for an item. Specs: S6, S16.
  route: gentle-ai-worker (L8). commit: `15f765b3`.
- T9.3 — Disagreement tracker↔change: report and offer the decisions, recommending one
  from the facts; the chosen decision is appended once and not re-asked. Specs: S7.
  route: gentle-ai-worker (L8). commit: `15f765b3`.
- T9.4 — Carried from T8b (L3 below): resolve or re-carry each with a reason.
  route: gentle-ai-worker (L8). commit: `2870e868` (R1 re-carried, L9).
- T9.5 — Validation: real flow, RED with the base binary, both Go modules,
  `ledger_cleanup_flow.sh`, the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

- `internal/cli/**`
- `catalog/recipes/worktree-flow/gate/ledger/**`
- `catalog/recipes/worktree-flow/gate/runner/**`
- `catalog/recipes/trello-mcp-workflow/recipe.toml`
- `internal/sync/**` (tests that pin the ledger default or the advisory text only)
- `tests/**` (Python pins of the tracker gate text or default only)
- `docs/**`, `CHANGELOG.md`
- `odd/tasks/change-ledger-t9.md` (parent only)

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
- **L6** — Robert's decisions for T9, verbatim: «crear la card/item con modo always|ask|off
  genérico por proveedor (Trello card, Jira issue, OpenProject work package), ask por defecto
  al habilitar un tracker, off sin tracker, y la respuesta queda registrada para no
  repreguntar; ante desacuerdo tracker↔change el CLI informa, ofrece decisiones de
  reconciliación y recomienda una según los hechos. El vínculo change↔card lo resuelve el
  CLI, nunca un texto en un md. Si la revisión nativa se traba, Cody revisa directamente.»
  Mandate for T9: same shape as L1, with `LISTO REVISAR-T9`, scratch
  `/private/tmp/change-ledger-v2/t9`, the T10 worktree before the merge, and `LISTO T9`
  alone after the merge.
- **L7** — Design (parent, from the exploration of 2026-11-28). Facts it rests on: modes
  today are `always|ask|warn` (`gate/ledger/verdict.go:21-23`); `off` exists only through
  the legacy `gate_mode` (`gate/runner/ledger_mode.go`); sync stamps the hint `warn` when no
  `gate_mode` is configured (`internal/sync/runtimesnapshot.go:85`), so the stamped hint is
  in practice the default; only `trello-mcp-workflow` exists as a tracker recipe; ask offers
  only the y/N opt-out and, without a TTY, records nothing and names no command; a conflict
  already carries the six `DecisionChoices` (`gate/ledger/decide.go:9`) and an adjudication
  is appended once per checkpoint (`PersistDecision`), but nothing recommends a choice; the
  tracker gate never checks for a workstream.
  1. **Mode (T9.1, S6).** `ledger_mode` is the one key for every provider, vocabulary
     `always|ask|off` (`warn` stays accepted as a deprecated report-only value).
     `validLedgerMode` accepts `off` from `TRACKER_LEDGER_MODE` and from the configured
     `ledger_mode`, and returns the existing `ledgerModeOff` short-circuit. The grader's
     `ledger.LedgerModes` is unchanged. Default: a stamped legacy hint `warn` no longer pins
     the posture (stamped `off`/`always` are still honoured) and the final fallback is `ask`.
     No tracker bound means dormant, which is `off`. The Trello recipe's
     `[config.ledger_mode]` gets enum `always|ask|off|warn`, default `ask`, and new help.
  2. **Ask (T9.2, S6, S16).** The tracker gate prints nothing for a workstream
     (`gates.WriteFactsFor(...).Workstream`, computed only when the verdict would ask or
     report needs-item). Without a TTY, a needs-item ask names the two commands that record
     the answer once: `ai-specs changes tracker --root <root> --link <item-id>` after
     creating the provider's item, or `--skip` to record the decline (lifecycle opt-out, not
     asked again). The item noun comes from the bound provider: `card` (Trello), `issue`
     (Jira), `work package` (OpenProject). The needs-item and missing-section lines point to
     the CLI verb instead of asking for a `## Tracker` text. The md fallback bind stays
     until T10.
  3. **Disagreement (T9.3, S7).** A pure `ledger.Recommend(Evidence) (choice, why)`: the
     value most available sides name wins; ties go remote, local, code, git; with no evidence
     it recommends `continue`. The ask prints the sides, the six decisions and
     `recommended: <choice> — <why>`. With a TTY it reads one of the six choices (Enter
     records nothing) and persists an adjudication. Without a TTY it names
     `ai-specs changes tracker --root <root> --decide <choice> --checkpoint <cp>`.
  4. **Verb `ai-specs changes tracker`** `--root <r> [--checkpoint <cp>] [--link <id> [--url
     <u>]] [--skip] [--decide <choice>] [--json]`. It takes at most one action and then
     reports the provider, effective mode, item, verdict and, on a conflict, the decisions
     with the recommendation. A workstream reports `owed: nothing (workstream)`.
- **L8** — Routing: the context backstop fired at the end of exploration, so T9.1-T9.4 go
  to one `gentle-ai-worker` in one handoff, because they depend on each other. The parent
  keeps T9.5 (real flow, RED, suites), the commits, and the review.
- **L9** — Evidence and decisions after the worker (parent):
  - The worker's interaction about the frozen recipe-schema oracle was answered by the
    parent. That technical decision belongs to the parent: the deliberate `ledger_mode`
    change is projected into `internal/schema/testdata/schema_golden.json`, which touches
    only that one entry (3 insertions, 2 deletions).
  - The real flow found a defect: a configured `ledger_mode = "off"`, or the env `off`,
    printed `could not be graded`, because the host recognized only a stamped `off`. Fixed
    in the gate host with a RED test (`TestTrackerCardGateLedgerModeOffIsSilent`).
  - Flow (`/private/tmp/change-ledger-v2/t9/flow.sh` → `flow3.log`): FLOW OK, 10 checks.
    The base binary (`e2d270a8`) supplies the RED: `unknown subcommand 'tracker'`, the
    `## Tracker` text advisory, no recommendation, and `off` not honoured.
  - The code side of the evidence is read only from an active openspec change
    (`tracker.ChangeSlug`), so an ODD-only worktree feeds no code side and cannot show a
    disagreement today. That is pre-existing behaviour; T10, which removes the md link,
    owns it.
  - Re-carried: `R1-cleanup-stale-authorization` goes to T10 with the other cleanup and
    note work. The retired reference script
    `catalog/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh` is not materialized
    (the hook is served by the CLI) but still holds the old text; T11 retires or aligns it.
  - Without a terminal, the ask names the commands; with one, a needs-item ask keeps the
    y/N opt-out and a conflict reads one of the six choices.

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
  route: worker (context backstop). commit: `7a8abb7c`.
- T11.2 — Docs for the composed flow: `docs/{recipes-catalog,runtime-hooks}.md`, the recipe
  READMEs and the `plan-build-flow` SKILL; each doc edit tied to an S#. Specs: S15, S16.
  route: worker (context backstop). commit: `6d343076`.
- T11.3 — T8 carried items (master plan T11 entry): `.ai-specs/` in the managed ignore
  block; `product_exclude`, `require`, `risk_thresholds` documented; `changes workstream`
  printing the scope notes. route: inline. commit: `92926f66` (docs in `6d343076`).
- T11.4 — T10 carried items (L3): resolve or re-carry each with a reason.
  route: worker for the spec move, inline decisions (L5, L7). commit: `afd81dbb` + the archive.
- T11.5 — Validation: the scenarios themselves, RED with the base binary where behaviour
  changes, both Go modules, the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

Confirmed at start (L5): `internal/cli/changes.go` + `workstream_test.go`, `templates/gitignore-root.tmpl`,
`internal/sync/gitignore_test.go` and the goldens that pin the root block
(`internal/sync/testdata/gitignore_golden.json`, `internal/cli/testdata/skills_add_golden.json`,
`tests/fixtures/init-native/golden.json`, `tests/behavior/goldens/**`, `tests/parity/goldens/**`),
`tests/scenarios/`, `docs/{recipes-catalog,runtime-hooks}.md`, `catalog/recipes/{plan-build-flow,
trello-mcp-workflow,worktree-flow}/README.md`, the plan-build-flow SKILL, `openspec/specs/worktree-flow/**`
→ `odd/specs/worktree-flow/**`, `odd/changes/change-ledger-t11/**`, `odd/changes/archive/**`,
`CHANGELOG.md`, the T11 and master plans.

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
- **L5** — Start (rebased onto `development@1db1cc60`, T10 #633 merged; the post-T10
  `ai-specs sync` produced no diff per the T10 handoff, main checkout clean). Decisions on
  the L3 carried items (T11.4):
  - Worktree-flow canonical drift: RESOLVED here — the domain moves to `odd/specs/` (Cody's
    T10 decision) with a delta that rewrites only the launcher wording to the CLI-served
    command, promoted and archived with this change.
  - Reference script `trello-mcp-workflow/hooks/tracker-card-gate.sh` and the read-only
    `tracker evidence|slug` verbs (its only caller): RE-CARRIED to a removal unit after T11.
    Reason: generated hooks already exec the CLI (`cliServedHookCommand`), so the script is
    unreachable from them; deleting it with the four Python suites that drive it is a removal
    of the T10 shape, which blew the native lens budget at ~3,000 lines — it gets its own
    candidate. The docs say the verbs feed no grade.
  - Non-md code-evidence source: RE-CARRIED — a new fact needs a design decision (which fact
    names an item in code); not coverage or docs.
  - T8 notes (shadowed-note-once needs a recorded acknowledgement, `--rebuild`, one note
    owner per gate invocation): RE-CARRIED — new behaviour, not coverage.
  - Write-gate base for epic children: RE-CARRIED — a write-gate behaviour change; T11 pins
    the composed view (`changes target` → status/next) in the scenario only.
  - `R1-cleanup-stale-authorization`: stays a note.
  - The 54-domain migration: PENDING on the odd↔openspec migration command.
- **L6** — T11.3 RED→GREEN (`92926f66`): `TestChangesWorkstreamPrintsTheScopeNotes` RED (stderr
  empty) → GREEN; `TestRootGitignoreBlockIgnoresThePlanLedger` RED → GREEN. Fan-out of the one
  template line: frozen oracles `gitignore_golden.json` (base64 + sha256), `skills_add_golden.json`,
  `init-native/golden.json` (content + tree hash), behavior golden `sync-plan-build-hook`, and the
  `.gitignore` tree hash in 36 parity goldens. Parity: 28/35 failing on base and on head, identical
  logs (pre-existing). Root Go module: only the 3 oracles frozen at 0.28.0 fail (same as base).
- **L7** — T11.4 worktree-flow: `git mv openspec/specs/worktree-flow odd/specs/`, delta with 4
  MODIFIED (launcher wording → the CLI-served `ai-specs worktree-gate` command; `script =
  "hooks/worktree-gate.sh"` kept because the recipe still declares it as the selector) and 2
  REMOVED (`Forced Latest-Canonical Refresh for Governed Worktree-Flow Assets`, `Current Gate
  Asset and Release Freshness`: every sentence graded a retired asset — launcher `6b8cce44`,
  Bash gate `faa0903d`, trust root `d2c05c7c`, cleanup override pruned by sync). Parent decision
  (REMOVED over a wording-only edit that would keep false MUSTs, or a rewrite with new normative
  text). Identity: 16 untouched requirements byte-identical, 4 modified only in the wording.
  Findings RE-CARRIED (master plan T12 entry):
  - `specs promote` panics when one delta removes the last two consecutive requirements
    (`internal/specs/compose.go:159`, offsets from the canonical text applied to the shrinking
    result); worked around by promoting the two removals in two calls. Needs a RED and a fix.
  - Requirement `worktree-cleanup.sh submodule enumeration` (~:209) grades the retired script and
    a `--base` flag the `ai-specs worktree-cleanup` verb does not have; it needs a MODIFIED
    rewrite to the verb, not a removal.
- **L8** — Evidence (scratch `/private/tmp/change-ledger-v2/t11`): `change_status_flow.sh` head
  PASS 20/20 (`scenario-head.log`); base `SOURCE_REF=1db1cc60` RED exactly a7 (`?? .ai-specs/`)
  and b1 (no scope note), 18/20 (`base-final2.log`). Scenario finding: the declaration lands in
  the versioned ledger's plan section, `.ai-specs/plan-ledger.jsonl` is the read-only predecessor
  (T6b), so the ignore line covers the predecessor and its one-shot copies (CHANGELOG worded so).
  The gate's `--ledger-mode` help now says `always|ask|off` (was `always|ask|warn`).


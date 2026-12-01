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
  route: W2 (launcher) + W3 (host alias, matcher); see L6. commit: `6b8cce44` (launcher),
  `dbc03108` (alias, matcher).
- T10.2 — `## Tracker` stops being a bind requirement: the change↔item link is the
  ledger row `ai-specs changes tracker --link` writes (T9). Remove the md bind fallback
  (`trackerGateApplyStartBind`, `tracker.ResolveProviderItem`) and the md-sourced evidence,
  or give the code side a non-md source; decide from facts. Specs: S1, S9.
  route: W3; see L6. commit: `dbc03108`.
- T10.3 — Migrate the two uses of `changes start --none` (master plan L8 inventory, 12
  call sites) and retire the verb once its deprecation window has passed. Specs: S16.
  route: W1; see L6. commit: `4115130c`.
- T10.4 — Carried items (L3, L4): resolve or re-carry each with a reason.
  route: W3 (L3) + parent (L4, T8 notes); see L6. commit: `dbc03108` (L3); L4 and T8
  notes re-carried to T11 (L6).
- T10.5 — Validation: real flow, RED with the base binary, both Go modules,
  `ledger_cleanup_flow.sh`, the full Python suite, and a grep guard proving that the
  retired symbols are gone. route: gentle-ai-verify (real flow) + parent (suites, guard).
  commit: `dbc03108` (guard); evidence L7.

## Allowed edit surfaces

Confirmed at start (L6), split into three disjoint writer surfaces; the parent alone
edits `internal/schema/testdata/schema_golden.json`, `CHANGELOG.md`, `AGENTS.md`, the
retired-symbol guard test and this plan.

- W1 (T10.3): `internal/cli/changes.go`, `internal/cli/changes_test.go`,
  `internal/cli/cli.go`, `internal/cli/help.txt`, `internal/planbuild/ceremony.go`,
  `internal/planbuild/ceremony_test.go`, `internal/cli/planbuildgate_test.go`,
  `internal/cli/planbuildgate_flow_test.go`, `catalog/recipes/plan-build-flow/**`,
  `tests/test_plan_build_flow_recipe.py`, `tests/parity/parity.py`,
  `tests/test_eval_runner_primitives.py`, `tests/evals/**`.
- W2 (T10.1 launcher): `catalog/recipes/worktree-flow/**`, `internal/doctor/**`,
  `internal/sync/**`, `tests/test_worktree_gate_*.py`,
  `tests/test_worktree_root_propagation.py`, `tests/parity/goldens/**`.
- W3 (T10.1 alias + matcher, T10.2, T10.4 L3): `internal/cli/trackercardgate*.go`,
  `internal/cli/changestracker*.go`, `internal/tracker/**`,
  `internal/gates/docs_contract_test.go`, `catalog/recipes/trello-mcp-workflow/**`,
  `docs/**`, `openspec/specs/tracker-ledger/spec.md`,
  `tests/test_tracker_card_gate_hook.py`, `tests/test_tracker_ledger_host.py`,
  `tests/scenarios/ledger_cleanup_flow.sh`.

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
- **L6** — Start (rebased onto `development@28e0fc72`, plan commit `49f033aa`; the post-T9
  `ai-specs sync .` produced no diff per handoff #556, main checkout clean at `28e0fc72`).
  Explorer map facts and the decisions taken from them:
  - `PersistConflict`/`AppendDecisionToPrimary` were already deleted by T6b (no hit in any
    source file): nothing to delete; the retired-symbol guard pins their absence.
  - `archive-close` is a LIVE ledger checkpoint (cleanup's `CloseBranchItem` writes it,
    `changes status` reads it, `changes tracker --checkpoint` accepts it, the 14 history
    rows carry it). Only the host alias duplicates it: `tracker-card-gate --checkpoint
    archive-close` / `--stage pre-archive`. Decision: retire the host alias only; the
    host accepts `--checkpoint pre-merge` (and `--stage pre-merge`); `archive-close` there
    is a usage error naming the replacement (item closure is recorded by
    `worktree-cleanup` after the merge). The ledger checkpoint stays.
  - Folder matcher: `trackerGateProductionPath` (`lib catalog bin src`,
    `TRACKER_CARD_GATE_PATHS`) is the hook's only apply-start trigger. Decision: the one
    product predicate `gates.LoadProductScope(root).Path(rel)` (T7 L7-1) replaces it; the
    env and the default list go.
  - `## Tracker`: Robert's rule (L1) «El vínculo change↔card lo resuelve el CLI, nunca un
    texto en un md.» Decision: delete the md bind (`trackerGateApplyStartBind`,
    `tracker.ResolveProviderItem`, the missing-section advisory); an unlinked
    apply-start prints the `changes tracker --link` advice. The md-sourced code (and
    `pr:`-sourced git) evidence also stops feeding the gate and `changes tracker`:
    keeping it would let md text contest a CLI-recorded link and drive a
    recommendation. The sides stay in the payload as unavailable (no JSON shape change);
    a non-md code source is re-carried to T11. The read-only `tracker evidence|slug`
    verbs are not bind requirements and stay (re-carried to T11 with the reference script).
  - `changes start --none` was deprecated in 0.28.0 and shipped inert in 0.28.0 and 0.29.0:
    the one-version window has passed. Decision: remove the verb, `planbuild/ceremony.go`
    (no production caller) and their tests; migrate every live mention (the L8 count of
    12 is stale; ~25 doc and ~25 test sites) to (a) nothing to declare or (b)
    `changes workstream`; frozen goldens keep only normalizations that name no live verb.
  - `worktree-gate.sh` still exists and recipe.toml still points both hooks at it while
    the hooks are CLI-served; the README both promises and denies the launcher. Decision:
    delete it and its promise, keeping the recipe and doctor coherent.
  - Re-carried with reason (not removals): T8's shadowed-note-once (needs a recorded
    acknowledgement, a write), `--rebuild`, one note owner per gate invocation →
    T11; the write gate's base for epic children → T11; `R1-cleanup-stale-authorization`
    stays a note (refuted, T8b); the retired `trello-mcp-workflow/hooks/tracker-card-gate.sh`
    reference script → T11 unless W3 deletes it within surface.
  - Size: the explorer estimates 600-900 lines over ~40 files, above the master plan's ~350;
    deletions dominate. Routed as three parallel writers with disjoint surfaces.
- **L7** — Implementation and evidence (scratch `/private/tmp/change-ledger-v2/t10`).
  Commits: `4115130c` (T10.3), `6b8cce44` (launcher), `dbc03108` (tracker + integration);
  61 files, +997/−2247 against `5d3eabee`. The parent also migrated two callers outside
  the writer surfaces: `tests/test_ledger_mode_config.py` (no archive-close host; four
  hosts) and `tests/test_trello_mcp_workflow_recipe.py` (brief names `changes tracker
  --link`), and regenerated `tests/behavior/goldens/sync-plan-build-hook.json` (hashes only:
  the brief text and the recipe hash). Shared integration files (schema golden, AGENTS.md,
  help + parity surface-verbs, CHANGELOG) ride in `dbc03108`, so `4115130c` alone leaves the
  schema differential red.
  - Real flow (independent verifier): `flow.sh` → `flow-head.log` FLOW OK 8/8;
    `flow-base.log` 6 expected RED (`changes start` inert, archive-close accepted,
    `internal/x.go` silent, md binds the card, unquoted advice breaks in `sh -c`, help lists
    the retired forms) + 2 preserve checks (sync writes no launcher, S1 tier none).
  - Guard `TestRetiredSymbolsStayGone`: RED on the `28e0fc72` tree, GREEN on head.
  - Go: `vet` clean; root module fails only the 3 oracles frozen at 0.28.0 (as base); gate
    module green. `ledger_cleanup_flow.sh` 7/7. Python: 1906 tests, failures only
    `test_skill_never_recommends_delete_branch` (pre-existing) and
    `test_sync_plan_build_hook` (fixed by the golden regeneration above, rerun ok).
  - Left for T11 with reason: the reference scripts `plan-build-flow/hooks/plan-build-gate.sh`
    (still names `changes start --none`) and `trello-mcp-workflow/hooks/tracker-card-gate.sh`
    (own folder list) are frozen references a schema-required `script =` still names;
    `openspec/specs/worktree-flow/spec.md` still specifies the materialized launcher
    (canonical spec drift); the read-only `tracker evidence|slug` verbs; a non-md code
    evidence source.
- **L8** — Native review blocked at START preflight by `lens_context_budget_exceeded`
  (lineage `review-d85f70a264df9f15` minted, no authority created); per the mandate the
  review went to Cody. Cody's review of `229fb7a8`, verbatim: «Antes del merge corrige tres
  restos de lo que se retira: (1) ALTA: catalog/recipes/plan-build-flow/hooks/plan-build-gate.sh
  sigue bloqueando (exit 2) una escritura de producción sin plan en openspec y manda a correr
  'ai-specs changes start --none' (líneas ~239 y ~244), que ya no existe. Si el hook lo sirve el
  CLI y ese .sh no se materializa ni ejecuta, retíralo (con sus tests) como parte de T10; si algo
  lo ejecuta todavía, alínéalo con la regla (sin plan nunca bloquea; solo refutaciones) y quita
  la mención al comando retirado. (2) MEDIA: catalog/recipes/session-context/skills/
  session-bootstrap/SKILL.md:44 todavía dice que la card del change se registra en la sección
  '## Tracker' del proposal/tasks; el vínculo lo lleva el CLI (fila del ledger): corrige ese
  texto, y revisa trello-mcp-workflow/README.md para que '## Tracker' quede solo como
  presentación opcional, sin instrucción. (3) BAJA: el script de recipe.toml de worktree-flow
  sigue apuntando a hooks/worktree-gate.sh a propósito (selector del route servido por el CLI);
  está bien, solo confirma que sync/doctor no lo reportan como faltante.»
  Fixes (worker + parent): (1) nothing shipped materializes or runs `plan-build-gate.sh`
  (runtimesnapshot routes the script pair to the CLI verb, orphans prunes it, doctor calls a
  copy stale): deleted with `tests/test_plan_build_gate_hook.py`; `script =` kept as the
  CLI-served selector/prune marker; `TestCatalogShipsNoPlanBuildGateLauncher` RED→GREEN;
  `tests/test_ledger_mode_config.py` keeps the three Tracker hosts (work-start is graded
  in-process, pinned by `internal/cli/planbuildgate*_test.go`);
  `tests/test_tracker_ledger_parity.py` bridge rows now run `ai-specs plan-build-gate`. (2)
  session-bootstrap SKILL.md links through `changes tracker --link`; the trello README and
  `docs/capabilities.md` keep `## Tracker` only as optional presentation. (3) Real fixture
  (`init`, worktree-flow + plan-build-flow, `sync`, `doctor`): sync names no hook/script,
  doctor `17 OK, 1 INFO, 4 WARN, 0 ERROR`, neither retired script reported missing.
  Validation: Go vet clean, root fails only the 3 frozen oracles, gate module green, behavior
  goldens ok, Python 1853 tests with only the pre-existing failure.
- **L9** — Cody approved T10 on `f04d0dc7`. PR #633's `pr-gate` and the local pre-merge
  guardian then blocked on R-a: the branch edited canonical
  `openspec/specs/tracker-ledger/spec.md` without a delta, and in odd mode `specs promote`
  writes `odd/specs/`, which did not exist. Cody's decision, verbatim (recorded as his, on
  Robert's 24-Nov decision that in odd mode the canonical specs live in `odd/specs/`): «ni A
  ni C tal cual. Haz A sin duplicar: MUEVE (git mv) el dominio tracker-ledger de
  openspec/specs/ a odd/specs/ con su contenido base, aplica el delta con ai-specs specs
  promote, verifica que el resultado sea idéntico a lo aprobado, commitea y archiva la carpeta
  del change. Así cada dominio tiene una sola fuente y la spec deja de describir lo retirado.
  Los otros 54 dominios se migran después con el comando de migración odd↔openspec que Robert
  pidió (queda como pendiente en el plan maestro, junto con el desfase de la spec de
  worktree-flow).»
  Done: `git mv openspec/specs/tracker-ledger odd/specs/tracker-ledger` with the base
  (`28e0fc72`) content; delta `specs/tracker-ledger/spec.md` (5 MODIFIED, the rename as
  REMOVED+ADDED because RENAMED is rejected); `ai-specs specs promote change-ledger-t10
  --allow-removed` applied the 7 operations; `ai-specs changes archive` moved the folder to
  `odd/changes/archive/2026-11-29-change-ledger-t10/`. Identity check against the approved
  file: preamble and all 21 requirement blocks byte-identical. The only differences are layout:
  the renamed requirement sits last (ADDED appends) and 4 `---` separators after replaced
  blocks are gone (the composer strips a replaced block's trailing separator). The promoter's
  output is kept as written, so the promoter stays the only writer.
  `internal/gates/docs_contract_test.go` now reads `odd/specs/tracker-ledger/spec.md`.

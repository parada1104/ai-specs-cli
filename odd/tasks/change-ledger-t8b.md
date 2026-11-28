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
  route: inline (parent). commit: 987b98c1.
- T8b.2 — The explicit CLI override, recorded as a worktree-ledger decision; it wins over
  the inference. The project's toml (`base_branch`/`integration_branch`) stays the default
  and is never rewritten. Specs: S1. route: gentle-ai-worker (context backstop). commit: see L8.
- T8b.3 — Consumers: `changes status`/`next` (the `integration` phase and the merge
  proof), the local merge proof and `worktree-cleanup` read the per-worktree target;
  `gates premerge` applies the `require` posture (carried from T8 L7). Specs: S1, S16.
  route: gentle-ai-worker. commit: see L8.
- T8b.4 — Carried from T8 (L3 below): resolve or re-carry each one with a reason.
  route: gentle-ai-worker (all five resolved). commit: see L8.
- T8b.5 — Validation: real flow (a branch cut from `epic/x` reports `epic/x` and is proven
  merged only into it; the override wins; a project without either keeps the toml default;
  cleanup removes a worktree merged into its own target and keeps one merged only into the
  project default), RED with the base binary, both Go modules, `ledger_cleanup_flow.sh`,
  the full Python suite. route: pending. commit: pending.

## Allowed edit surfaces

`internal/cli/`, `internal/gates/`, `internal/planbuild/`,
`catalog/recipes/worktree-flow/gate/ledger/`, `catalog/recipes/worktree-flow/gate/runner/`,
`catalog/recipes/worktree-flow/commands/worktree-new.md`, `tests/`,
`odd/tasks/change-ledger-t8b.md`.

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
- **L5** — Mandate for T8b, verbatim (Robert): «implementar → GREEN → commit → validar con
  flujo real y RED → revisión nativa; si se traba (paso de validación, presupuesto de
  diff, etc.) no insistas: avísame con la línea LISTO REVISAR-T8b y reviso yo.» Context,
  verbatim: «el caso típico es una épica: las ramas que salen de epic/x deben integrar en
  epic/x, no en development; la épica integra en development. El destino es un hecho del
  ledger de worktree (inferido de la rama de origen, override por CLI), no del toml (que
  viaja a development al mergear la épica).» Rebased onto `development@c0cf0ceb`.
- **L6** — Design decisions (exploration found worktree rows are lazy: written only by the
  gate's `ledger --write` at apply-start, i.e. only for tracker-backed changes; nothing
  recorded the cut-from branch):
  - The target is its own entry in the worktree section, `WorktreeStore.Targets
    []WorktreeTarget{common_dir, branch, target, source inferred|override, from, reason,
    at, closed}` (`gate/ledger/target.go`). One open decision per commonDir+branch; a new
    one closes the previous (history kept). `TargetFor`, `OpenTargets`, `RecordTarget`.
  - Inference = git's own recorded fact: the first line of
    `<common>/logs/refs/heads/<branch>`, `branch: Created from <start>`, mapped to a local
    branch, or a remote-tracking ref minus its remote. HEAD, a sha, a start that names no
    branch now, or the branch itself infer nothing (the toml default applies).
  - Recorded (a) automatically when `ApplyWrite` writes a branch's first row (T8b.1 as
    written) and (b) by the new verb `ai-specs changes target --root <r>` (records the
    inference if no open decision; idempotent), which `/worktree-new` runs right after
    `git worktree add`. `--set <branch> [--reason <t>]` records the override (T8b.2); it
    replaces any differing open decision; an inference never replaces an open decision.
  - Cleanup closes the branch's open target in `CloseBranchItem` (same locked save), so a
    reused branch name never inherits it.
  - `worktree-cleanup` reads the open targets once per pass; each linked worktree and
    stale branch is proven against its own target (candidates resolved once per target);
    every recorded target joins the protected set, and a linked worktree whose branch is a
    recorded target is skipped (`integration target of an open branch`). Absent store →
    no targets → project default; an unreadable store already fails the pre-removal close.
  - `changes status`/`next` and `gates premerge` use the recorded target as their base
    (in place of `git-pr-flow base_branch`) and print it with its source. The write gate
    (`plan-build-gate`) keeps the project base: not touched in T8b (hot path).
  - Compatibility: an older binary that saves the worktree section drops `targets`
    (unknown field); accepted, versions ship together.
- **L7** — T8b.2/T8b.3/T8b.4 implemented test-first. Files (lines added, net):
  `internal/cli/changestarget.go` (new, 310) with the verb `changes target` (inference
  recorded once, `--set` override with `--reason`, detached/self/unknown-branch refusals
  before any store write, `--json` `{branch,target,source,from,reason,recorded}`), the
  shared `targetDecision`/`targetOf`/`gatesTarget` helpers; `internal/cli/cli.go` +12/-5
  (route + arm); `internal/cli/changes.go` +6 and `internal/cli/help.txt` +1 (family and
  root usage, with `tests/parity/parity.py` N20 and `parityHelpSnapshot` adding the
  matching normalization); `internal/cli/changesstatus.go` +61/-29 (the target as the
  collection's base via `WriteFactsFor(..., base)`, `target:`/`target_source` in the
  report and `--json`, and R2-posture-none-advice: the merge facts and R3-R5 are collected
  only when the phase has a checkpoint); `internal/cli/changesnext.go` +5 (`target:` line);
  `internal/cli/gates.go` +44/-2 (recorded target as base when no `--base`, posture applied:
  `require` makes R3-R5 blockers with exit 2, advise prints them as NOTE); the doc
  `catalog/recipes/worktree-flow/commands/worktree-new.md` step 4 (`changes target` right
  after `git worktree add`). Advisories: R2-next-test-duplicate-call (duplicate
  `nextFlowRun` dropped, comment moved), R2-posture-none-advice, R2-root-comment-merged
  (both doc comments restored), R3-001 (`internal/gates/posture.go`: an unreadable or
  malformed manifest, not an absent one, notes that `advise` was applied and a declared
  `require` is unenforced), R3-002 (`internal/planbuild/git.go` `DiffLines` returns the
  paths git cannot measure and refuses an unreadable numstat; `MergeFacts.Unmeasured` +
  `MergeNotes` name them instead of counting a binary as zero).
  Tests added: `internal/cli/changestarget_test.go` (inference recorded and idempotent,
  project default writes nothing, override wins and never rewrites the toml, three
  refusals byte-identical, remote-tracking override accepted, argument errors, route and
  family usage), `internal/cli/changesstatus_target_test.go` (status reads the target as
  base, the epic's 1200 lines leave the child's diff and R3 stops advising, `--json`
  target/target_source, override wins; next prints the target),
  `internal/cli/changesstatus_test.go` (+R2-posture-none-advice: a merged phase prints no
  advice; the flow test's pinned `--json` key list gains target/target_source),
  `internal/cli/gates_test.go` (+the recorded target is the premerge base and `--base`
  still wins; +required posture exits 2 with the R3 blocker),
  `internal/gates/posture_test.go` (+R3-001, +R3-002),
  `catalog/recipes/worktree-flow/gate/runner/cleanup_test.go` (+
  `TestCleanupProvesAgainstTheRecordedTarget`: merged into the project base only is kept,
  merged into `epic/x` is eligible, and the `epic/x` worktree is skipped as an integration
  target — this one passed on the committed T8b.1 code, so no defect was found there).
  RED observed: `undefined: routeChangesTarget` before the verb existed; status/next
  reporting the project default and grading the epic's work before the target was read;
  premerge printing no R3 and exiting 0 before the target/posture wiring; `MergeFacts has
  no field Unmeasured`; and, by temporarily reverting only the guard, `advice: R5` beside
  a phase with no checkpoint and `an unreadable manifest selected the advise posture in
  silence`.
  Validation: root module `go build ./...` + `go vet ./...` clean; `go test ./...` fails
  only on the pre-existing environment oracles — the three frozen at 0.28.0
  (`TestDifferentialSmoke`, `TestRecipeConfigureDifferentialAgainstScript`,
  `TestSkillsAddDifferentialAgainstShell`) and the python3-dependent parity tests in
  `internal/toml`/`internal/target` (`TestParseDifferentialCorpus`,
  `TestDateTimePythonParity`, `TestBigIntPythonParity`,
  `TestPyReprNestedDepthDifferential`), all reproduced on the base commit 987b98c1 in a
  scratch copy. Gate module `go vet ./...` + `go test ./...` clean. `gofmt -l` clean.
- **L8** — Commits: T8b.1 `987b98c1`; T8b.2-T8b.4 `36865251` (worker, plus the parent's
  check of the verb). Real flow `/private/tmp/change-ledger-v2/t8b/flow.sh` FLOW OK, 10
  checks, RED against the base binary (`unknown subcommand 'target'`; base cleanup
  `would remove child` and `would remove epic/x`). Native review `review-59c95b1794899006`
  (high, escalated item 1) asked for one correction (4 findings). Fixes, each with its RED
  observed on `36865251`: unmeasured (binary) paths count toward R3's modules and premerge
  prints the merge notes; a remote-tracking target is kept as given (`origin/epic/y`), by
  `--set` and by inference; a target decision carries `born` (the branch's first reflog
  entry), so a branch deleted and recreated outside cleanup never inherits it.

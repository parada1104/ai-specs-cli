# change-ledger-t12 (ODD)

Unit T12 of the change-ledger-v2 redesign: the repository's own dogfood sync and CHANGELOG
after the release that carries T1-T11. Master plan: `odd/tasks/change-ledger-v2.md` (entry T12,
updated by T11). Read T11's plan (`odd/tasks/change-ledger-t11.md`, L5-L8) first:
it is the immediate predecessor and it re-carried its leftovers here.

## Specs

- **S15** — verbatim in the master plan (`## Specs`); quote it from there, never paraphrase.

## Tasks

- T12.1 — Release the CLI carrying T1-T11 (VERSION, CHANGELOG `[Unreleased]` → version,
  `bin/SHA256SUMS`, the three version-pinning differential goldens), on the release path this
  repo uses (release/vX.Y.Z → main, tag on main; see the T3 handoff). Specs: S15.
  route: pending. commit: pending.
- T12.2 — `ai-specs sync` of this repository with the released CLI in its own branch: lock-only
  PR (the #605/#609 shape), upgrade note. Specs: S15. route: pending. commit: pending.
- T12.3 — Evidence: `doctor` 0 ERROR; `changes status` on a real merged branch and on a real
  workstream; refresh the oracles frozen at 0.28.0 (T8 carry). route: pending. commit: pending.
- T12.4 — Items carried from T11 (L3): schedule each as its own candidate or re-carry with a
  reason; none rides in the lock-only PR. route: pending. commit: pending.

## Allowed edit surfaces

To be confirmed when T12 starts (expected: `VERSION`, `CHANGELOG.md`, `bin/SHA256SUMS`, the
version-pinning goldens, `ai-specs/.ai-specs.lock` and synced targets, `odd/tasks/change-ledger-t12.md`).

## Log

- **L1** — Mandate, verbatim (Robert, for T11; same shape per unit): «implementar → GREEN →
  commit → validar con flujo real y RED → revisión nativa; si se traba (paso de validación,
  presupuesto de diff, etc.) no insistas: avísame con la línea LISTO REVISAR-T11 y reviso yo.
  Con aprobación (nativa o mía): PR a development (documenta la excepción si aplica) → merge
  → ai-specs sync del repo (PR si hay diff).» «Antes del merge: handoff en Engram y worktree
  de T12 desde development con su rama y plan (el hook retirará este worktree y tu cwd).
  Después del merge no sigas en esta sesión: responde con la línea LISTO T11 sola. Scratch
  único /private/tmp/change-ledger-v2/t11. No retires worktrees ni ramas a mano.» «Si la
  revisión nativa se traba, Cody revisa directamente.»
- **L2** — Master plan entry T12 (scope: sync with the released CLI, lock-only PR, CHANGELOG
  and upgrade note; tests: `doctor` 0 ERROR, `changes status` on a real merged branch and a
  real workstream; risks: mixing product and project state — isolate in its own branch; deps:
  T11 merged and released; ~150 lines).
- **L3** — Carried from T11 (its L5 and L7; T11 approved natively, lineage
  `review-8e65005f05e3d4dc`):
  - Retire the reference script `catalog/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh`
    with the read-only `tracker evidence|slug` verbs (its only caller) and the four Python
    suites that drive it; keep the `script =` path as the CLI-served selector / prune marker.
    A removal of the T10 shape: split it to stay under the native lens budget (~3,000 lines).
  - A non-md source for the code side of the tracker evidence (needs a design decision).
  - T8's notes: shadowed-row note once across invocations (a recorded acknowledgement),
    `--rebuild`, one note owner per gate invocation.
  - The write gate's base for epic children (T8b L4).
  - `R1-cleanup-stale-authorization` (`gate/runner/cleanup.go`): a note since T8b.
  - The 54-domain odd↔openspec migration with the migration command Robert asked for
    (`tracker-ledger` and `worktree-flow` are already in `odd/specs/`).
  - `specs promote` panics when one delta removes the last two consecutive requirements
    (`internal/specs/compose.go:159`: offsets from the canonical text applied to the shrinking
    result); T11 promoted its two removals in two calls. Needs a RED and a fix.
  - worktree-flow requirement «worktree-cleanup.sh submodule enumeration»: grades the retired
    script and a `--base` flag `ai-specs worktree-cleanup` does not have; MODIFIED rewrite to
    the verb.
  - T11 native advisories (non-blocking, kept out of the T11 PR so the approved head stays exact):
    - `R1-plan-ledger-ignore-not-root-anchored` (`templates/gitignore-root.tmpl:22`): `.ai-specs/`
      ignores the name at every depth; anchor it as `/.ai-specs/` and test that a nested
      directory stays visible (moves the same goldens T11 moved).
    - `R1-scenario-inherited-git-context` (`tests/scenarios/change_status_flow.sh:156`): clear
      inherited `GIT_DIR`/`GIT_WORK_TREE` (and the other repository-selection variables) before
      the fixture's git commands; `ledger_cleanup_flow.sh` shares the shape.
    - `R2-orphaned-test-doc-comment` (`internal/sync/gitignore_test.go:474-476`): the new
      `TestRootGitignoreBlockIgnoresThePlanLedger` sits between
      `TestGitignoreDifferentialUnmatchedBeginMarker` and its doc comment; move it.
- **L4** — Traps carried from T7-T11: pi-lens LSP binds the MAIN worktree (only
  `go build`/`vet`/`test` count); the gate is its own Go module; fixture repos must commit
  `ai-specs/ai-specs.toml` in their base; synced hooks in a real-flow fixture run cleanup on
  every merge/checkout (`git -c core.hooksPath=/dev/null`); run the Python suite directly with
  Python 3.11+ (`/opt/homebrew/bin/python3 -m unittest discover -s tests -p 'test_*.py'`,
  ~10 min, one pre-existing failure); a recipe text change needs its mirror in
  `internal/schema/testdata/schema_golden.json`; a change to `templates/gitignore-root.tmpl`
  moves `internal/sync/testdata/gitignore_golden.json` (base64 + sha256),
  `internal/cli/testdata/skills_add_golden.json`, `tests/fixtures/init-native/golden.json`,
  `tests/behavior/goldens/sync-plan-build-hook.json` and the `.gitignore` hash in
  `tests/parity/goldens/**`; a release branches from the ref that CONTAINS the bump and moves
  `bin/SHA256SUMS` plus the three version-pinning goldens; the installed binary syncs with its
  own embedded catalog, so check a post-release sync diff does not revert unit text.

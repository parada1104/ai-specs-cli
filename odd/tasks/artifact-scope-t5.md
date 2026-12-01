# artifact-scope-t5 (ODD)

Unit T5 of `odd/tasks/artifact-scope-subrepo.md`: the key is documented in the manifest
reference, the migration runbook exists, the recipe tells agents which `--root` to pass,
the CHANGELOG records the feature, and the delta is promoted into the canonical
`plan-build-flow` spec and archived.

## Specs

- **S9**, **S10** — verbatim in the master plan (`## Specs`); quote them from there.

## Tasks

- T5.1 — `docs/ai-specs-toml.md`: `[project].artifact_scope` in the field table and the
  `[project]` prose (values, default, which roots split, central manifest, what the
  superproject owes, unknown value, sibling reporting). Specs: S10. route: inline.
  commit: pending.
- T5.2 — `docs/artifact-scope.md` (new): the ordered migration runbook and the
  justification for having no mover command. Specs: S9. route: inline. commit: pending.
- T5.3 — Recipe `plan-build-flow` SKILL/README, `docs/recipes-catalog.md`, `README.md`:
  under `artifact_scope = "subrepo"` the `--root` is the repository the session runs in.
  Specs: S9, S10. route: inline. commit: pending.
- T5.4 — `CHANGELOG.md` entry under `## [Unreleased]` / `### Added`. Specs: S10.
  route: inline. commit: pending.
- T5.5 — `ai-specs specs promote artifact-scope` into `odd/specs/plan-build-flow/spec.md`,
  then archive `odd/changes/artifact-scope` as `odd/changes/archive/<date>-artifact-scope`.
  Specs: S10. route: inline. commit: pending.

## Log

- **L1** — Master plan T5 entry (docs, CHANGELOG, promotion, archive; specs S9/S10).
- **L2** — Design (S9): no mover command, justified in `docs/artifact-scope.md`: each move
  belongs to the receiving repository's branch, worktree and PR, so the CLI reports
  (`artifact-scope-migration`) and the operator moves.
- **L3** — The SKILL keeps its superproject-root wording for `root` scope and adds the
  `subrepo` rule next to it (Section 10), so the default flow reads as before.

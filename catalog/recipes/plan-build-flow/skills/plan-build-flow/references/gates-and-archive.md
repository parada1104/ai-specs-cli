# Plan / Build Flow — Gates, Verify Receipt, Archive & Guardian

Expanded reference for [SKILL.md](../SKILL.md). Consult this file when running
`ai-specs verify`, `ai-specs specs promote`, `ai-specs changes archive`, or
`ai-specs gates premerge`, or when diagnosing a hard blocker.

## Pre-merge Archive Mechanics

Archive-tail MUST run on the **review branch** before merge — never defer until
after the merge lands on the base branch, in both modes. In `openspec`, standard
changes require conforming verification evidence before this step; light
verification is advisory.

The archive move itself is mechanical and mandatory before merge whenever the
change carries a change folder, in both modes:
`ai-specs changes archive [<slug>] --root <planning-root>` (optional
`--date YYYY-MM-DD`, default today in UTC). It refuses while a delta is
unpromoted, refuses when a dated archive for the change already exists, refuses
a destination that resolves through a symlink or outside the repository, and
never deletes anything. A change with no delta folder is still archived: the
dated folder is created holding an `archived.md` marker that names the change
and the date, and the original plan stays where it is. `--change`
accepts a branch-shaped value — CI passes `GITHUB_HEAD_REF` — and keeps its last
path segment, the same normalization the branch pairing applies. An empty
`<slug>` or an explicitly empty `--change=` is a usage error, never "omitted".
A change name that is not a single path segment (`..`, `../../../offtree`,
`a/b`) is a usage error too: the guardian exits `2` with
`ERROR: invalid change name: <name> (expected a single path segment)` and never
grades a folder outside the change tree. A change with no folder and no
archive owes no archive and passes unless its diff is refuted (in `openspec` it
derives `none`; `odd` derives no tier).

## Verify Receipt Contract

The evidence of a `standard` change is the **verify receipt** of its committed HEAD.
Run `ai-specs verify --root <root>` on the commit: it runs every declared test command
(`[project].test_command`, and the subrepo `[project.test_commands]`) with `sh -c` in its
scope directory and records each exit code as `<git-common-dir>/ai-specs/verify/<head_sha>.json`.
The pre-archive gate and the pre-merge guardian pass only when that receipt exists for HEAD,
every command exits `0`, and the declared commands are the ones the receipt records. The
blocker names the fix: `run \`ai-specs verify --root <root>\``.

`ai-specs verify` refuses, writing nothing, when no test command is declared, the
declaration is invalid, there is no git HEAD, or tracked changes are uncommitted. The
`## Verification` rows and `verify-report.md` are not graded. See `docs/verify-receipt.md`
for the store, the shape and the migration.

`light` may warn when the receipt is absent but MUST NOT block for it. `odd` mode grades the
receipt only when `[project].test_command` is declared; without a declaration the odd behavior
is unchanged. There is no bypass flag.
Verification enforcement is advisory for Light and blocking for Standard at
both stages.

## Promotion Composition Rules

Composition follows the archive contract: `## ADDED Requirements` appends,
`## MODIFIED Requirements` replaces the full canonical block with the exact
same requirement name, unrelated canonical requirements and sections survive,
a missing canonical domain is created from the delta, and a rerun after an
interruption is a no-op. A colliding `ADDED`, a `MODIFIED` target that does
not exist, or an unsupported `## RENAMED Requirements` delta blocks without
writing. A destructive `## REMOVED Requirements` delta blocks unless the
removal was explicitly approved, in which case re-run with `--allow-removed`.
Only the promoter writes canonical specs; the guardian only validates them
and never mutates `openspec/specs/`. Light and changes with no `specs/`
deltas have nothing to promote.

## Review-Branch Pre-merge Details

- Commit and push: one commit per `## Tasks` row, or one per work unit when a
  row runs past roughly 400 authored changed lines. That figure is a planning
  heuristic for slicing: it is never a cap, a counter-trigger or a forced
  split, and a single reviewable unit may exceed it with its reason stated.
  Every commit is a Conventional Commit, and tests and docs land in the same
  commit as the behavior they cover. Write each commit's sha into the `Commit`
  cell of its row. When native review is on, grade each work-unit commit as it
  lands — `assess --base-ref <last reviewed boundary> --committed-only` — so a
  candidate never grows into the accumulated branch.
- Open a PR only when the artifact gate is satisfied.
- Pre-archive check: `--root` is the resolved planning root from the request
  context — required, never the process cwd; a subrepo request passes the
  proven superproject root (with `artifact_scope = "subrepo"` the rule is the
  opposite). `--stage pre-archive` grades the OpenSpec tree, so `odd` mode skips
  it and goes straight to archiving the change folder.
- Archive move: `ai-specs changes archive <slug> --root <planning-root>` moves
  `openspec/changes/<slug>/` (plan included) →
  `openspec/changes/archive/YYYY-MM-DD-<slug>/`, defaulting to today in UTC and
  validating `--date`. In `odd` mode only `odd/changes/<slug>/` moves and
  `odd/tasks/<slug>.md` stays as the feature record. The exact undated
  `openspec/changes/archive/<slug>/` form remains readable only as a legacy
  fallback for historical archives; new archives use the dated provider form.
  The guardian fails closed when multiple dated candidates, dated-plus-undated
  candidates, invalid dates, or near-match names are present.
- The commit check has two declared limits. It holds only on the review branch,
  because a squash-merge rewrites the shas and the guardian never runs on the
  base branch. And the CLI grades the recorded sha, never whether a slice was a
  reasonable size: the granularity stays in prose, and only the record is graded.

## Project Config (`openspec/config.yaml`) — Optional and Ungraded

`openspec/config.yaml` is an optional project artefact, and the premerge neither
requires nor grades it: the CLI does not depend on the OpenSpec CLI, so a missing
file never blocks and its `schema:`, `testing.runner:` and `strict_tdd:` keys are
not validated. `odd` mode has no config file and never grades one. OpenSpec and
agents may still read `context`, `rules.*` and `ai_specs_guidance`; the `tracking:`
block is read by the Tracker domain (`internal/doctor`, the ledger witness) and
must be kept intact.

The gate reads one piece of evidence: the verify receipt of the committed HEAD (see
`docs/verify-receipt.md`). A light change is advisory and needs no receipt, so it
owes none.

## Pre-merge Guardian Flags & Hard Blockers

Prefer the shared helper when available. `--root` is the propagated planning
root from the request context (required, never the process cwd): for a
subrepo-context change whose planning root is the proven superproject (and
`artifact_scope` is not `"subrepo"`; under `"subrepo"` pass the repository the
session runs in), pass `<super>/openspec`'s parent — the superproject root — so
the guardian inspects the canonical tree and never a subrepo-local change folder.

```bash
ai-specs gates premerge <slug> --root <planning-root>
# optional: --tier none|light|standard   (openspec only; coherence assertion, never a choice)
# optional: --base <ref>                (ref the objective refutations grade against)
```

In `openspec`, `--tier` is graded against the tier the artifacts derive: a value
that contradicts them blocks naming the derived tier and both exits, and
`--tier full` blocks with the migration message. In `odd`, `--tier` is refused
(exit 2, `--tier is openspec-only: odd mode derives no tier from the artifacts; drop the flag (the change's spec artifacts are graded instead)`). `--base` pins the ref the
objective refutations are graded against; without it the guardian
uses the project's `[recipes.vcs-flow.config] base_branch`, resolved as
`origin/<base>`, `<base>`, then `main` or `master`.

The helper ships with the CLI install under `~/.ai-specs` (not copied into
consumer projects).

Hard blockers (do **not** merge):

1. `openspec/changes/<slug>/` still exists (active, not archived).
2. No exact valid archive candidate exists at
   `openspec/changes/archive/YYYY-MM-DD-<slug>/`; the exact undated
   `openspec/changes/archive/<slug>/` form is accepted only as a legacy
   fallback when no dated candidate exists, is graded by the same plan grammar,
   and must hold the plan or the delta like any other archive.
3. The archive holds nothing of the change — its plan, its delta, or the
   `archived.md` marker — or its `tasks.md` does not parse as the plan, or a
   standard change has no `## Log` with `L1`. There are no per-tier file minima
   beyond the plan's own grammar. `proposal.md` and
   `design.md` are accepted and honoured when present, but they are not
   required. A `standard` change additionally needs a passing verify receipt for HEAD.
4. Standard verification is incomplete: HEAD has no passing verify receipt
   (`ai-specs verify --root <root>`).
5. A Standard delta under `specs/<domain>/spec.md` is not promoted into
   `openspec/specs/<domain>/spec.md`, or cannot be composed (collision, missing
   `MODIFIED` target, unsupported `RENAMED`, destructive `REMOVED` without
   explicit approval). Run the promoter first; the guardian only validates and
   never writes canonical specs or tracker state.
6. A plan declaring the removed full tier (`Depth: full`, or `--tier full`)
   blocks with the migration message that points at `Depth: standard`; it is
   never downgraded silently.
7. Standard: a verification row names a command that does not resolve. The
   blocker names the plan and the offending command; `openspec/config.yaml` is
   neither required nor graded.

The promotion check is delta-scoped: a light change and a change with no
`specs/` deltas are never blocked by it.

The plan grammar is graded on **every** archive, whatever its folder is called:
the folder name never decides which rules apply, so an undated `archive/<slug>/`
is graded exactly like a dated one. An archive also has to prove it holds
something of the change — its delta, its plan, or the `archived.md` marker; an
empty folder, dated or not, blocks with
`archive candidate <path> is empty: an archive must hold the change's plan (tasks.md) or its delta (specs/**/*.md)`.
An archive that predates this contract and still has a free-form `tasks.md`
must be re-worded into the plan shape if anyone needs to re-run the guardian on
it; historical archives are otherwise never rewritten.

In `odd` mode the guardian grades the ODD tree instead: an active
`odd/changes/<change>/` folder must be gone, the dated archive must exist and
hold the plan, the delta, or the `archived.md` marker, and every
`odd/changes/<change>/specs/` delta must be promoted into `odd/specs/` — read
from the archived folder once the change is archived, so a delta that is not
promoted blocks after archiving with the same "is not promoted into
odd/specs/..." wording. It never grades `odd/tasks/<change>.md`: ODD owns that
document's shape and its evidence. The archive is owed only by a change that
carries a folder, in both modes; in `openspec` a change with no folder and no
archive is `none` and passes with `OK (none, change <change>)`, and in `odd` it
passes with `OK`, or `OK (change <change>)` when a name was supplied, and never
a tier. Because `odd/tasks/<change>.md` survives the archive, the branch still
pairs the change after archiving; in `openspec` pass the slug or `--change`,
since the plan moved into the archive with the change folder.

## Local Grade Layer Details

The guardian has two assurance layers, and the agent is the second one: the CLI
verb is the first, this skill that obeys it is the second. **There is no third
layer in CI.**

A `.github/workflows/pr-gate.yml` workflow used to re-run `gates premerge` on
every pull request against `development`. It was retired on 2026-12-03: its
`pull_request_target` event began returning `startup_failure` with zero jobs, so
the check was never created and no pull request could satisfy it. Moving it onto
`pull_request` would have handed the workflow file to the candidate and weakened
the boundary the gate existed for, so the CI layer was dropped — it only re-ran a
verb that runs locally anyway.

So the grade is produced locally, before the pull request exists, by
`ai-specs changes finish --root .`, and reproduced with the evaluator built from
the branch the change merges **into** — never from the candidate:

```bash
go build -o /tmp/evaluator ./cmd/ai-specs
/tmp/evaluator gates premerge \
  --root <candidate-worktree> --change <branch-last-segment> \
  --base <integration-branch-sha>
```

`--base` matters: without it there is no base ref to resolve and the refutations
degrade to none. A branch-shaped `--change` is accepted as is (`feat/alpha` keeps
`alpha`). The grade covers committed state only, so the archive commit must be
pushed before it can pass. See `catalog/recipes/plan-build-flow/README.md`.

`.github/workflows/release-binaries.yml` is untouched: verifying the published
binaries is a different job, and the only place `bin/SHA256SUMS` is exercised.

## In-flight Plans and Stale PRs

Plans already in flight when this contract ships are grandfathered through
their current work: a plan that no longer matches the grammar is rewritten before
its PR or archive, without restarting the plan. The one mandatory edit is the
removed tier: a plan still declaring `Depth: full` rewrites it to
`Depth: standard` and keeps its spec delta, otherwise the guardian blocks with
the migration message; a `Depth:` line that no longer matches the artifacts is
either corrected or dropped.
Historical archives are never rewritten; a stale PR is handled by its owning
agent when that change resumes.
Missing `explore.md` is never a guardian blocker. The guardian evaluates only
the slug under check; older archived changes and stale PRs are not rewritten.

Post-merge archive is **rejected** — if merge already happened, do not treat the
merged base branch as the archive boundary.

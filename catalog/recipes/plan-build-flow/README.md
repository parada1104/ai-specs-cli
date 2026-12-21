# Plan / Build Flow (Ambient)

An invisible change workflow: the bundled skill auto-invokes on substantial
requests, **derives the change's tier from its artifacts (openspec mode; odd has
no tier)**, produces the plan and its optional delta, waits for authorization, then implements, validates,
and closes — **without** `/plan` or `/build` commands.

## What it provides

- **Skill `plan-build-flow`** (bundled) — artifact-derived tiers in openspec mode
  (none / light / standard), ambient planning/build contract, PR artifact gate, pre-merge
archive gate, and graceful degradation without an orchestrator.
- **Promoted-spec loop** — explore, plan, and verify read the touched promoted
  specs first (explorer subagents included); `ai-specs changes status` lists them.
- **Doc** — this README at `ai-specs/recipes/plan-build-flow/README.md`.

## Planning tier (openspec mode, derived from the artifacts)

In `openspec` mode the tier is never declared and never estimated from size. The
CLI reads it from the artifacts the branch carries, at the gate and at the
pre-merge guardian. `odd` mode has no tier: ODD owns the plan and the
small/large judgment, and ai-specs grades only the spec artifacts and the
objective refutations (see the odd mode below):

| Tier | Artifacts | What the guardian grades |
|------|-----------|--------------------------|
| **none** | no plan, no delta, no change folder — a small change | nothing; only the diff refutations R-a and R-b apply |
| **light** | a plan alone, or a delta alone | the plan grammar (`## Specs`, `## Tasks`), every `Commit` cell an ancestor of `HEAD` and, when there is a delta, its promotion |
| **standard** | a plan and a delta | the plan grammar, `## Log` with `L1`, a passing verify receipt for HEAD (`ai-specs verify`), promotion parity, and every `Commit` cell an ancestor of `HEAD` |

Direct "implement this" requests still write the artifacts the change needs
first. Whether a change needs a plan at all is ODD's Task Size: understood
outcome, contained risk, and resumable from the diff. File, line, command and
test counts never decide, and no line count forces a split — the ~400
authored-line figure slices work units and never decides a tier.

In `openspec`, `Depth: <tier>` in the plan and `--tier <tier>` on the guardian are coherence
assertions, never a choice: a value that contradicts the artifacts blocks,
naming the derived tier and both exits.

## Removed: the full tier

The former **Full** tier no longer exists. A change that declares `Depth: full`
(or is graded with `--tier full`) blocks instead of being downgraded silently,
with a migration message that points at standard:

```text
archive/<folder>: the full tier was removed: migrate the change to `Depth: standard` (the plan plus at least one `specs/` delta)
```

Migrate by rewriting `Depth: full` to `Depth: standard` and keeping the plan
plus at least one `specs/` delta. The former explore → proposal → spec/design →
tasks phase machine is no longer part of this recipe; standard and light remain
collapsed and unchanged.

Preflight is one session-level authority for execution mode, artifact store,
review budget, delivery strategy, and chain strategy. Plan-build consumes those
values without recollecting or overriding them. Its final artifact-derived
presentation covers intent, scope, key decisions, affected areas, risks, open
questions, and labeled recommendations/assumptions. Interactive mode asks
questions after the phase that exposed them; automatic mode records assumptions
and blocks unresolved product decisions. The final review requires explicit
accept, adjust, or stop.

In `openspec` the tier is what the artifacts say, so there is no signal tier to compare and no
depth conflict to ask about: write the plan when the change needs one and the
delta when it changes an observable rule, and keep any `Depth:` line matching
what you wrote.

## Spec loop: read → plan → verify → promote

Promoted specs (`odd/specs/<domain>/spec.md` in `odd` mode,
`openspec/specs/<domain>/spec.md` in `openspec` mode) are the canonical,
already-merged contract of each domain. The skill closes the loop around them so
every promoted spec pays for itself in later explores:

1. **Read** — before any broad codebase scan in explore or plan, discover the
   promoted specs (`ai-specs changes status --root <root> --json` lists them as
   `promoted_specs`; the text report prints a `specs:` line when there are any;
   the list never blocks) and read the ones the request touches. When the
   orchestrator delegates exploration to an explorer subagent, the prompt names
   those spec paths and tells the explorer to read them **first** — extracting
   invariants, API contracts, schemas/tables, state transitions, error codes,
   and entry-point file paths — so code inspection verifies details and gaps
   instead of rediscovering the domain. Historical task logs, evidence, and
   archives (`odd/tasks/`, `odd/evidence/`, `openspec/changes/archive/`) are
   not bulk-read; they are opened only to trace a specific historical rationale.
2. **Plan** — the delta (`ADDED` / `MODIFIED` / `REMOVED`) is authored
   against the touched promoted specs, keyed by their requirement names. Specs
   orient; code stays ground truth for current signatures and line numbers, and
   any drift between them is surfaced and reconciled in the delta.
3. **Verify** — the implementation is checked against both the change's
   delta/tasks and the existing invariants of every touched promoted spec, so a
   contract regression is caught before review.
4. **Promote** — the promoter composes the delta into the canonical tree (see
   the gates below). Promoted specs stay concise and scannable — invariants,
   contracts, state transitions, error codes, entry points — never narrative
   changelogs or code dumps.

Details: `skills/plan-build-flow/references/promoted-specs.md`.

## Execution modes

Plan Build resolves exactly one execution mode per repository from the project
manifest, keyed `mode` under `[recipes.plan-build-flow.config]`:

```toml
[recipes.plan-build-flow.config]
mode = "auto"   # auto | odd | openspec
```

- **`auto`** (default) infers the mode from the Gentle AI state directory inside
the Git common directory (`<git-common-dir>/gentle-ai/`): present resolves to
`odd`, absent to `openspec`. An explicit `odd` or `openspec` wins over the
inference, and a project where that directory does not exist yet resolves to
`openspec` while it stays absent. The schema declares `mode` with
`auto | odd | openspec`, so `ai-specs recipe configure --set mode=odd` sets it and
an absent value means `auto`. Setting `mode` alone moves no artifact: to convert
an existing project's planning tree between `openspec/` and `odd/` and set `mode`
in one step, use `ai-specs migrate` (dry run by default; skill `harness-migrate`).
- **`odd`** keeps every planning artifact under `odd/`: canonical specs at
`odd/specs/<domain>/spec.md`, the change plan at `odd/tasks/<change>.md`, and a
delta at `odd/changes/<change>/specs/<domain>/spec.md` only for a change that
adds, modifies or removes an observable rule. `<change>` is the branch name's
last path segment after stripping any prefix, so `feat/thing` and `fix/thing`
both pair with the plan `odd/tasks/thing.md`. `ai-specs specs promote` composes
`odd/changes/<slug>/specs/<domain>/spec.md` into
`odd/specs/<domain>/spec.md`. `ai-specs gates premerge` pairs the change from the branch and grades only
what the folder and the delta say: every `odd/changes/<slug>/specs/` delta must
be promoted, and an archived dated folder is required only when the change still
carries `odd/changes/<slug>/`. It never reads `odd/tasks/<change>.md`: ODD owns
that document. A change with
no folder and no archive passes with `premerge-guardian: OK` (`OK (change <slug>)`
when a name was supplied) unless its diff is refuted (see below); odd derives and
prints no tier, and `--tier` is refused there. The
pre-tool-use hook requires no plan for a production write; the only protected
odd path is the canonical tree `odd/specs/`, written by promotion and refused to
a hand write unless the paired change carries a delta under
`odd/changes/<slug>/specs/`, active or archived.
There is no `odd/config.yml`: the mode lives in the project manifest.
- **`openspec`** is the OpenSpec-centered flow described below. Its hook infers
  the tier from the artifacts the change carries — no plan and no delta is
  `none`, a plan alone is `light`, a plan plus a delta is `standard` — so a
  production write needs no plan, no declaration and no authorization. The
  ledger `work-start` checkpoint still runs and the pre-merge refutations still
  grade the diff. A worktree that is not a change at all (an audit, an
  exploration, a spike) owes nothing: `ai-specs changes workstream` reports the
  facts, and `--reason <text>` records the decision when they cannot separate an
  audit from unfinished product work. A `product_exclude` the predicate cannot
  read is named once on stderr as `changes workstream: note: …`, the way
  `changes status` names it. `ai-specs sync` renders `.ai-specs/` into the
  managed root `.gitignore` block, so the plan ledger's predecessor file and its
  one-shot copies never show up as untracked in a consumer project.

## Project config (`config.yaml`) — optional and ungraded

`config.yaml` configures the **project**, not the change. It is an `openspec`
artefact only, at `openspec/config.yaml` (`odd` mode has no config file, and
`.yml` is not read). The premerge neither requires nor grades it: the CLI does
not depend on the OpenSpec CLI, so a missing file never blocks and its
`schema:`, `testing.runner:` and `strict_tdd:` keys are not validated. OpenSpec
and agents may still read `context`, `rules.*` and `ai_specs_guidance`; the
`tracking:` block is read by the Tracker domain (`internal/doctor`, the ledger
witness) in `openspec` mode and must be kept intact; in `odd` mode the same
declaration is the `[tracking]` table of `ai-specs/ai-specs.toml`.

### Verify receipt

A standard change is graded by the verify receipt of its committed HEAD. Run
`ai-specs verify --root <root>` on the commit: it runs every declared test command
(`[project].test_command`, and the subrepo `[project.test_commands]`) with `sh -c`
in its scope directory and records each exit code as
`<git-common-dir>/ai-specs/verify/<head_sha>.json`. The gate passes only when that
receipt exists for HEAD, every command exits `0`, and the declared commands are the
ones the receipt records. Otherwise the blocker names the fix:
`run \`ai-specs verify --root <root>\``.

`ai-specs verify` refuses, writing nothing, when no test command is declared, the
declaration is invalid, there is no git HEAD, or tracked changes are uncommitted: a
receipt certifies a commit. The `## Verification` rows and `verify-report.md` are no
longer graded, and a row records nothing the gate reads. See `docs/verify-receipt.md`.

## PR and merge gates

- **No PR** until the change's plan parses: `openspec/changes/<slug>/tasks.md`
  with `## Specs` and `## Tasks`, plus `## Log` with `L1` from standard up (a
  change with a plan and a delta). `proposal.md` and `design.md` are still
  accepted, but they are not required. Every
  archive is graded by that grammar whatever its folder is called, and it must
  hold the plan or the delta: an empty folder blocks.
- **Verify before archive:** a standard change is verified on its committed HEAD:
  `ai-specs verify --root <root>` records the receipt before `changes finish`, and
  again on the archive commit before the pull request, because a receipt binds one
  HEAD. Light is advisory only.
- **Promote canonical specs before archiving:** Deltas are composed into the
  canonical spec tree by the promotion helper
  `ai-specs specs promote <slug> --root <planning-root>` — in `odd` mode from
  `odd/changes/<slug>/specs/<domain>/spec.md` into `odd/specs/<domain>/spec.md`,
  and in `openspec` mode (Standard deltas) from
  `openspec/changes/<slug>/specs/<domain>/spec.md` into
  `openspec/specs/<domain>/spec.md`. ADDED
  requirements are appended, MODIFIED requirements replace the full canonical
  block with the exact same requirement name, unrelated canonical requirements
  and sections survive, a missing canonical domain is created from the delta, and
  a rerun after an interruption is a no-op. A colliding ADDED requirement, a
  MODIFIED target that does not exist, and an unsupported RENAMED delta block
  without writing; a destructive REMOVED delta blocks unless the removal was
  explicitly approved, then re-run with `--allow-removed`. Only the promoter
  writes canonical specs; the guardian only validates them and never mutates
  `odd/specs/` (in `odd` mode) or `openspec/specs/` (in `openspec` mode). In
  `openspec` mode, Light changes and changes with no deltas are unaffected; in
  `odd` mode, any unpromoted delta blocks pre-merge regardless of change size.
- **Two enforcement points:** in `openspec` mode run the pre-archive gate
  (`--stage pre-archive`) before archive-tail and run the pre-merge guardian
  again after archive; `odd` mode grades the tree at pre-merge only. Both points
  block a standard delta that is unpromoted or unresolved. Missing `explore.md`
  is never a guardian blocker.
- **Archive before merge** on the review branch — never after merge lands on the
  base branch. OpenSpec's canonical destination is
  `openspec/changes/archive/YYYY-MM-DD-<slug>/` with a valid ISO calendar date.
  The exact undated `archive/<slug>/` directory remains a legacy fallback only
  when no dated candidate exists; it is graded by the same plan grammar as a
  dated archive, and it must hold the plan or the delta like any other archive
  (an empty folder blocks). Multiple dated candidates, dated-plus-undated
  candidates, invalid dates, and near-match names fail closed with named
  blockers.
- **Archive with the verb:** `ai-specs changes archive [<change>] --root
  <planning-root> [--date YYYY-MM-DD]` is the mechanical archive step in both
  modes. It resolves the change with the same ladder as the guardian, refuses
  while a delta is unpromoted, refuses to create a second archive for a change,
  refuses a destination that resolves through a symlink or outside the
  repository, and moves with one `os.Rename` (never deletes). In `openspec` the
  plan lives inside the change folder and moves with it; in `odd` only
  `odd/changes/<change>/` moves and `odd/tasks/<change>.md` stays as the feature
  record. A change with no delta folder is still archived: the dated folder is
  created holding an `archived.md` marker that names the change and the date,
  and `--change` keeps the last path
  segment of a branch-shaped value, so CI passes `GITHUB_HEAD_REF` unchanged;
  an empty `<change>` or `--change=` is a usage error, never "omitted", and so
  is a name that is not a single path segment (`..`, `../../../offtree`, `a/b`):
  the guardian exits `2` with `ERROR: invalid change name: <name> (expected a
  single path segment)` instead of grading a folder outside the change tree.
- **Tracker item closure is not this archive.** The Tracker-domain checkpoint is
  `pre-merge` (`ai-specs tracker-card-gate --root <root>
  --checkpoint pre-merge [slug]`); it
  never moves the change folder, never infers closure from OpenSpec archive
  state, and writes nothing. Tracker item closure itself is recorded by
  `ai-specs worktree-cleanup` after the merge. Plan Build's artifact guardian is
  tracker-free.
- **Verify receipt:** a standard change is graded by the verify receipt of HEAD (see
  "Verify receipt" above). `config.yaml` is neither required nor graded.
- **Objective refutations (R-a, R-b, R-c):** a change with no folder and no
  archive passes unless its diff contradicts the declaration, graded at the
  pre-merge guardian and in CI, in both modes and without reading the ODD plan. **R-a** blocks when the branch changes
  `odd/specs/**` or `openspec/specs/**` and the change carries no delta (write the
  delta and run `ai-specs specs promote`); a pure move between the two canonical
  trees — an added spec with the exact blob of a spec the same diff deletes from
  the other tree — changes no rule and does not count. **R-b** blocks when the branch changes
  a path the project declares in `[recipes.plan-build-flow.config]
  high_risk_paths` of `ai-specs/ai-specs.toml` — an opt-in array of path patterns
  read by the CLI and deliberately not declared in the recipe schema, so write it
  by hand; a trailing `/**` covers a prefix and anything else matches the whole
  path. In `openspec` the exit is a plan (tier light), enforced at both the write
  gate and the pre-merge guardian; in `odd` it is a commit in the range carrying
  a `Risk: item N (<reason>)` trailer, N in 1..6, which a bare `Risk: none` does
  not satisfy — the write gate never blocks a pending write before a commit can
  exist, and enforces `Risk:` once a high-risk edit is committed (as does
  `gates premerge`). The six items, in order: 1 data or irreversible
  effects that cannot be rebuilt (migrations, rewriting or deleting stored data,
  format changes, writing stored data without validation); 2 security (auth,
  permissions, credentials, secrets, guards, sandbox); 3 contracts others
  already consume (public API, CLI flags, config formats, exports, mirrored
  prompts; adding a flag or a command is not); 4 concurrency; 5 delivery or
  environment (installers, release, CI, deploy, dependencies); 6 no test would
  catch a regression in what changes. The change's author records the trailer:
  choosing the item is part of the change's evidence, exactly like naming its
  artifacts, and never a permission the user has to grant first — a blocked
  agent picks the item that actually applies and closes the change with it.
  No diff computable means no refutation, so a shallow clone never blocks every
  small change: `gates premerge --base <ref>` pins the ref, and CI passes the
  pull request's base sha.
- **`gates premerge` flags:** `--tier none|light|standard` is openspec-only (odd
  mode refuses it: no tier is derived) and a coherence assertion, never a choice; a value that contradicts the derived tier blocks
  naming the derived tier and both exits, and `--tier full` blocks with the
  migration message. `--base <ref>` pins the diff the refutations grade; without
  it the guardian uses the project's `[recipes.vcs-flow.config] base_branch`,
  tried as `origin/<base>`, `<base>`, then `main` or `master`.
- **Posture is `advise` unless the project requires it:** `ai-specs changes next
  --root <repo-root>` prints the one next step, the `target:` the answer was
  graded against, the `checkpoint:` it heads to with its posture (or
  `posture: none` where no checkpoint applies) and every `blocked:` / `advice:` /
  `unknown:` line behind it; `ai-specs changes status` reports the same facts and
  the same exit. The merge-time rules are R3 (the product diff over the size or
  module threshold), R4 (a deleted path the project declares in
  `high_risk_paths`) and R5 (a plan whose `S#` requirements HEAD does not certify
  with a verify receipt): by default they are advice and never change the exit. A project
  declares `require = ["merge"]` in `[recipes.plan-build-flow.config]` of
  `ai-specs/ai-specs.toml` to turn them into blockers (exit `2`), and
  `risk_thresholds = { lines = 1000, modules = 5 }` overrides the CLI defaults —
  either key may be omitted, and a malformed value is reported as a note and not
  applied, so a declaration that could not be read never looks like one that was.
  Both are written by hand like `high_risk_paths`, because the recipe
  schema models scalars only. The exit is `0` when the next step is available,
  `2` when the facts refuse it, `3` when a fact it needs is unknown; a workstream
  has no checkpoint, so no posture applies to it.
- **Product scope is one predicate, not a folder list:** product work is any
  graded path — so never agent configuration and never the planning artifacts —
  outside the planning trees `odd/` and `openspec/`. The write gate's
  `work-start` checkpoint, the workstream discriminator, the divergence list and
  `ai-specs changes status` all read it, so a change that only touches
  `internal/` or `cmd/` is a change like any other. A project that generates,
  vendors or otherwise does not own a tree names it in `[recipes.plan-build-flow.
  config] product_exclude` of `ai-specs/ai-specs.toml` — an array of path globs
  where `**` covers any number of segments and `*` stays inside one, written by
  hand like `high_risk_paths`. A malformed value is reported as a note and never
  applied, so the scope never changes silently.

## Assurance without a pull-request CI gate

The merge decision is the human's, and the assurance is layered so a merge
cannot happen by hand without the archive: the CLI verb is layer one, and the
skill that obeys it is layer two.

There is **no third layer in CI**. A `pr-gate` workflow used to re-run
`gates premerge` on every pull request against `development`; it was retired on
2026-12-03 because its `pull_request_target` event began returning
`startup_failure` with zero jobs, so the check was never created and no pull
request could satisfy it. Moving it to `pull_request` would have handed the
workflow file to the candidate and weakened the very boundary the gate existed
for, so the CI layer was dropped instead: it only re-ran a verb that runs
locally anyway.

The grade is produced locally, by the agent, before the pull request exists:

```bash
ai-specs changes finish --root .        # promotes, verifies, archives, grades
```

and reproduced by anyone with the evaluator built from the branch the change
merges **into** — never from the candidate, or a branch that rewrites the rules
would approve itself:

```bash
go build -o /tmp/evaluator ./cmd/ai-specs
trust/…/evaluator gates premerge --root <candidate-worktree> \
  --change <branch-last-segment> --base <integration-branch-sha>
```

`--base` matters: without it there is no base ref to resolve and the objective
refutations degrade to none. `--change` takes the branch's last path segment
(`feat/alpha` → `alpha`) through the same helper the branch pairing uses. The
grade covers committed state only, so push the archive commit or it cannot pass.

The evidence a reviewer reads is the `premerge-guardian: OK` line recorded in the
change's plan, together with the pull-request diff. Nothing waits on CI, which is
also why this project works the same on Bitbucket.

`.github/workflows/release-binaries.yml` stays: building and verifying the
published binaries is a different job from grading a pull request, and it is the
only place `bin/SHA256SUMS` is exercised.

Plans already in flight when this contract ships are renamed into the plan shape
and given the evidence their tier asks for before their PR/archive; no replan or
restart is needed. One edit is mandatory: a plan still declaring `Depth: full`
rewrites it to `Depth: standard` and keeps its spec delta, otherwise the guardian
blocks with the migration message, and a `Depth:` line that no longer matches the
artifacts is corrected or dropped. Historical archives are never rewritten. A
stale PR is handled by its owning agent, which fixes its artifacts when that
change resumes.

## Capability

- `plan-build-flow` — ambient plan/build workflow (skill-only surface).

## Enable

```toml
[recipes.plan-build-flow]
enabled = true
version = "1.8.0"
```

Then run `ai-specs sync`.

## Delivery contracts

`artifact_store_default` is an optional string configuration that declares the
external-session persistence preference for this project's planning artifacts.
It accepts `openspec`, `engram`, or `both`, and defaults to `openspec` when the
project manifest does not override it.

```toml
[recipes.plan-build-flow.config]
artifact_store_default = "both"
```

The value is a persistence preference only: plan-build readiness is always
proven by file-backed artifacts under the canonical `openspec/changes/<slug>/`
tree — `tasks.md` and, from standard up, its `## Log` and a passing verify receipt for HEAD
— and never by the store selection. Engram MAY mirror artifacts but never replaces
them; a memory-only presence cannot satisfy any readiness check.

During `ai-specs sync`, the resolved value is materialized into the generated brief as a
workflow rule. An external session runtime may consume that rule when asked where planning
artifacts should live; this recipe declares the repository default but does not control that
runtime's session behavior.

> **Note on `mode = "odd"`:** Even when `mode = "odd"` is configured, `AGENTS.md` still
> renders `Default artifact store for this project's planning artifacts: \`openspec\`.` without
> printing the active `mode` key. Three existing contracts pin that behavior:
> `config.mode` must declare no default (`internal/blackbox/planbuildflow_recipe_port_test.go`),
> `[provides.brief]` fragments have no `when_config` filtering (`internal/sync/agentsrender.go`),
> and blackbox/eval tests assert the rendered `Default artifact store` line verbatim.

## Worktree coexistence

Implementation defers to `worktree-flow` when enabled. The recipe syncs
standalone without a hard dependency.

`ai-specs changes target --root <repo-root>` records the branch this worktree
integrates into: it is inferred from the branch the worktree was cut from — a
branch cut from `epic/x` integrates into `epic/x` — and `--set <branch> --reason
<text>` records an explicit override. The project's `integration_branch` stays
the default for every branch with no record and is never rewritten; `changes
status`/`next`, the local merge proof and `ai-specs worktree-cleanup` read the
per-worktree target when one is recorded.

## Cross-repository planning boundaries

When a recognized submodule code worktree is used, repository topology identifies
the containing **superproject** and its **central** planning tree. Central active
plan lookup and artifact writes stay within that planning tree; they never grant a
superproject-wide production-write bypass. A **standalone** repository continues
to use its own nearest planning root. If the topology cannot be proven, resolution
is **fail-safe** and retains nearest-repository behavior. The recipe has **no
duplication** and **no orchestration** boundary: it does not copy, synchronize, or
create per-repository plans or change worktrees and branches.

With `[project].artifact_scope = "subrepo"` the planning root is the repository
the session runs in instead: `--root` is the submodule, the central
`ai-specs.toml` is still discovered from the superproject, and the superproject
owes no plan or change of its own. See
[`docs/artifact-scope.md`](../../../docs/artifact-scope.md).

# Delta for plan-build-flow

## MODIFIED Requirements

### Requirement: Pre-merge archive gate

Archive-tail MUST run on the review branch before merge. The canonical OpenSpec
archive destination is:

```text
openspec/changes/archive/YYYY-MM-DD-<slug>/
```

where the date is a valid ISO calendar date selected by the archive operation
and `<slug>` is the exact change slug. Post-merge archive as the change boundary
MUST remain rejected. This aligns with the bound `vcs-pr-flow` contract.

An exact undated destination,
`openspec/changes/archive/<slug>/`, remains a legacy compatibility form for
historical archives. New archive operations MUST use the dated form. Historical
archive directories MUST NOT be renamed, moved, or rewritten to satisfy this
contract. The one recorded exception is the manifest migration: an archive that
still carries a copy of its promoted delta MAY be rewritten into the manifest
form, which rewrites only the archive's own bookkeeping and never a canonical
spec.

#### Scenario: OpenSpec archive-tail uses the dated provider path

- **GIVEN** a change is ready to close on the review branch
- **WHEN** archive-tail moves the active change folder
- **THEN** it creates `openspec/changes/archive/YYYY-MM-DD-<slug>/`
- **AND** the date prefix is a valid calendar date
- **AND** the active `openspec/changes/<slug>/` folder is removed on that review branch

#### Scenario: Historical undated archive remains readable

- **GIVEN** an existing historical archive is exactly
  `openspec/changes/archive/<slug>/`
- **WHEN** the pre-merge flow evaluates that change
- **THEN** the exact undated path remains a valid legacy archive destination
- **AND** no historical directory is renamed or rewritten

#### Scenario: Post-merge archive rejected

- GIVEN a PR has already merged to the base branch
- WHEN archive-tail is invoked
- THEN the skill treats post-merge archive as invalid for the change boundary

### Requirement: Promotion and archive ownership

Plan Build owns the review-branch tail of a change and MUST run it in this order:
verify evidence → promote canonical delta specs → run the read-only artifact
guardian → archive the change folder. Canonical delta-spec promotion is the
explicit writer (`ai-specs specs promote <slug> --root <root>`): before the first
pre-archive guardian and before the change folder moves, it composes every
applicable ADDED/MODIFIED/REMOVED delta requirement into the matching canonical
spec, preserving unrelated canonical requirements and sections and staying
idempotent on a rerun. The composer, its blockers, its collision rule and its
idempotence are mode-independent; only the roots follow the resolved execution
mode. In `openspec` mode it reads `openspec/changes/<slug>/specs/<domain>/spec.md`
and writes `openspec/specs/<domain>/spec.md`. In `odd` mode it reads
`odd/changes/<slug>/specs/<domain>/spec.md` and writes
`odd/specs/<domain>/spec.md`, and it SHALL NOT read or write `openspec/specs/`.

The pre-archive guardian (`ai-specs gates premerge --stage pre-archive`) grades
`openspec/changes/<slug>/` and is an `openspec` stage: in `odd` mode it is refused as
a usage error, the change folder is archived with `ai-specs changes archive`, and
the archived result is graded by the pre-merge guardian.

In `odd` mode the pre-merge guardian SHALL pair the change from the branch, or from
`--change`, and grade only the spec artifacts: the promotion parity of the change's
deltas, the archive rules and the objective refutations. It SHALL NOT read the plan
at `odd/tasks/<change>.md` and applies no tier and no tier minimum.

The artifact guardian validates **promotion parity** — every delta requirement of a
change that carries a delta, active or archived, is present in its canonical spec.
An archived ODD change records its delta as the archive manifest instead of keeping
a copy: the manifest is what proves the change promoted, and the guardian SHALL NOT
re-grade the historical requirement names it lists against the current canonical
text, because a rule may legitimately be renamed or retired after its change
merged.
and no destructive or unresolved delta remains. Promotion parity is a read-only
check: the guardian MUST NOT write, rewrite, promote, or repair canonical specs,
change folders, or tracker state. The parity root is the canonical root of the
resolved mode.

A change that carries no delta has nothing to promote: a Light change that is a
plan alone, and ODD task-only work, carry no spec deltas, so promotion and
promotion-parity validation apply only to a change that carries a delta, in either
mode, and neither a canonical spec nor a promotion blocker is invented for the
others.

#### Scenario: Ordered tail promotes before the guardian

- GIVEN an authorized `openspec` change with at least one delta
- WHEN the review-branch tail runs
- THEN verify evidence is produced first
- AND the deltas are composed into canonical specs before the pre-archive guardian
- AND the change folder is archived only after the guardian passes

#### Scenario: Guardian validates parity without writing

- GIVEN an archived change whose delta requirement is absent from the matching canonical spec
- WHEN the pre-archive or pre-merge guardian runs
- THEN it blocks with a promotion-parity blocker
- AND the canonical specs of the resolved mode are byte-identical afterward

#### Scenario: Light and ODD task-only work have no promotion step

- GIVEN a Light change that is a plan alone, or an ODD change that carries no delta
- WHEN the tail runs
- THEN no canonical promotion is required
- AND no promotion-parity blocker is raised

#### Scenario: ODD mode promotes into the odd canonical tree

- GIVEN the resolved mode is `odd` and the change carries a delta at
  `odd/changes/<slug>/specs/<domain>/spec.md`
- WHEN `ai-specs specs promote <slug> --root <root>` runs
- THEN the requirement is composed into `odd/specs/<domain>/spec.md`
- AND `openspec/specs/<domain>/spec.md` is byte-identical afterward

#### Scenario: ODD mode refuses the pre-archive stage

- GIVEN the resolved mode is `odd`
- WHEN `ai-specs gates premerge --stage pre-archive --root <root>` runs
- THEN the command exits with the usage failure
- AND stderr states that `--stage pre-archive` is an openspec stage and names `ai-specs changes archive`

### Requirement: Pre-merge merge guardian

Before merge, a still-active change folder, an unresolvable or empty archive, a plan
that does not parse, a failing promotion-parity check, incomplete `standard`
verification, a contradicted tier declaration, or a proven refutation of the diff is
a hard stop. Agents MUST invoke `ai-specs gates premerge` with the propagated
planning root as defined by this requirement. Sync MUST NOT materialize a
per-project copy under `ai-specs/bin/`.

The guardian MUST take the resolved planning root only from the explicit `--root`
argument and MUST NOT depend on the process cwd to locate the canonical change tree.
`--root` is required: a request without it is refused with a usage error (exit `2`)
before any change is graded.

For the slug under check, the guardian MUST resolve the archive using only
direct child directories of `openspec/changes/archive/` and these exact forms:

1. One dated candidate named `YYYY-MM-DD-<slug>` whose prefix is a valid ISO
   calendar date.
2. One exact undated `<slug>` candidate as legacy compatibility, when no dated
   candidate exists.

The guardian MUST fail closed when two or more dated candidates exist, when a
dated and undated candidate both exist, when a candidate-shaped directory has an
invalid calendar-date prefix, when a near-match name would otherwise be
accepted by substring, wildcard, or directory-order matching, or when the archive
root or a candidate is a symlink. It MUST report a missing-archive blocker when no
valid candidate exists, except for a change with no active folder and no archive
entry of any kind: that is a valid `none` declaration, which passes unless the diff
is refuted or a tier declaration contradicts it. Unrelated archive directories that
are not candidate-shaped for the requested slug remain out of scope.

Candidate inspection is limited to direct child directories of
`openspec/changes/archive/`. Candidate names and blockers MUST be reported
explicitly when resolution fails; the guardian MUST NOT inspect an archive
through a recursive search or infer a candidate from a partial slug match.

After resolution, the guardian MUST grade the archive with the plan, tier,
verification and promotion-parity rules below. A valid archive MUST NOT override the
active-folder (still-active change folder) blocker.

Hard blockers (do **not** merge), in `openspec` mode:

1. `openspec/changes/<slug>/` still exists (active, not archived).
2. The archive cannot be resolved: no valid dated
   `openspec/changes/archive/YYYY-MM-DD-<slug>/` nor an exact legacy
   `openspec/changes/archive/<slug>/` candidate exists, or the resolved archive
   holds nothing of the change — none of its plan (`tasks.md`), its delta
   (`specs/**/*.md`) or the `archived.md` marker.
3. The archived `tasks.md` does not parse as the plan (`## Specs` ids ascending
   from `S1` without gaps, a `## Tasks` table whose rows each cite declared `S#`, and
   a `## Log` that starts at `L1` when present), or a `standard` change has no
   `## Log` with `L1`. Every archive is graded by the same grammar, whatever its
   folder is called.
4. A `## Tasks` row cites in its `Commit` cell a commit that is not an ancestor of
   `HEAD`; `pending` or an empty cell records "not committed yet" and passes.
5. `standard` verification is incomplete per *Staged verify gate*, including a
   recorded command that does not resolve.
6. A `Depth:` line or `--tier` contradicts the tier the artifacts derive; the
   removed `full` tier blocks with the migration message that names
   `Depth: standard`.
7. The promotion parity check in *Promotion and archive ownership* fails: a delta
   under `specs/<domain>/spec.md` is absent from, or unresolved in, its canonical
   `openspec/specs/<domain>/spec.md`. The check is scoped by the delta, not by a
   tier label.
8. An objective refutation of the diff is proven: **R-a** a canonical spec changed
   without a delta in the same diff, **R-b** a project-declared high-risk path
   changed without the evidence the mode requires, **R-c** a project-declared asset
   root changed without its checksum file. When no diff can be computed, each
   refutation that could not be applied is reported as a note on stderr and never
   as a blocker.

The guardian MUST NOT add a blocker for a missing `explore.md`, `proposal.md` or
`design.md`, and MUST NOT add a verification blocker for a `none` or `light` change.
The guardian SHALL evaluate only the slug under check; it MUST NOT inspect or require
changes to other archived changes.

In `odd` mode the guardian pairs the change from the branch and grades the ODD tree
instead: an active `odd/changes/<change>/` folder MUST be gone, an existing archive
MUST be a dated `odd/changes/archive/YYYY-MM-DD-<change>/` that holds the change (an
undated `archive/<change>/` blocks), every delta MUST be promoted into `odd/specs/`
(read from the archived folder once archived, where an ODD archive records it as a
manifest instead of keeping a copy), and the objective refutations apply.
It reads neither the plan nor a tier; see *ODD mode carries no change tier* and *ODD
mode refutes only spec artifacts*.

#### Scenario: Single dated archive passes the path gate

- **GIVEN** the active change folder is absent
- **AND** exactly one valid `openspec/changes/archive/YYYY-MM-DD-<slug>/`
  directory exists with the required artifacts and evidence
- **WHEN** the pre-merge guardian runs
- **THEN** it evaluates that dated directory
- **AND** it reports OK when the plan, verification and promotion-parity gates pass

#### Scenario: Exact undated archive uses legacy fallback

- **GIVEN** no dated candidate exists
- **AND** exactly `openspec/changes/archive/<slug>/` exists with the required
  artifacts and evidence
- **WHEN** the pre-merge guardian runs
- **THEN** it evaluates the exact undated directory as legacy compatibility

#### Scenario: Multiple dated candidates are ambiguous

- **GIVEN** two or more dated directories match the requested slug
- **WHEN** the pre-merge guardian runs
- **THEN** it blocks with an ambiguity error
- **AND** it names the candidate paths
- **AND** it does not select the newest, oldest, or filesystem-first directory

#### Scenario: Dated and undated candidates are ambiguous

- **GIVEN** both `archive/<slug>/` and one valid dated archive for the slug exist
- **WHEN** the pre-merge guardian runs
- **THEN** it blocks with an ambiguity error
- **AND** it does not silently prefer the dated or undated path

#### Scenario: Invalid date and near-match names are rejected

- **GIVEN** an archive directory resembles the dated provider form but has an
  invalid calendar date or does not match the exact `<slug>` name
- **WHEN** the pre-merge guardian runs
- **THEN** it blocks rather than accepting the directory through a broad match
- **AND** the blocker identifies the invalid or near-match archive name

#### Scenario: Active folder still blocks with a valid dated archive

- **GIVEN** `openspec/changes/<slug>/` still exists
- **AND** a valid dated archive also exists
- **WHEN** the pre-merge guardian runs
- **THEN** it reports the existing active-folder blocker
- **AND** archive resolution does not bypass the requirement to run archive-tail

#### Scenario: The resolved archive is graded by the plan and verification rules

- **GIVEN** a single archive path is resolved successfully
- **WHEN** the guardian inspects the archive
- **THEN** the plan grammar, the staged verification gate and the promotion parity check apply to it
- **AND** unrelated archived changes are not inspected

#### Scenario: A change with no folder and no archive passes

- **GIVEN** a change with no active folder, no archive entry and no plan
- **AND** a diff that no refutation contradicts
- **WHEN** the pre-merge guardian runs
- **THEN** it reports OK with the derived tier `none`
- **AND** no missing-archive blocker is raised

#### Scenario: Merge blocked when change folder still active

- GIVEN `openspec/changes/<slug>/` still exists (not archived)
- WHEN an agent attempts to merge the PR/MR
- THEN the skill stops with a plain-language blocker requiring archive-tail first

#### Scenario: Unpromoted archived delta blocks the merge

- GIVEN a change is archived with a delta requirement that is absent from the
  canonical spec
- WHEN the pre-merge guardian runs
- THEN it fails with a promotion-parity blocker
- AND it does not write, promote, or repair the canonical spec itself

#### Scenario: Guardian path is CLI-home

- GIVEN `plan-build-flow` is enabled
- WHEN an agent runs the pre-merge guardian
- THEN it uses `ai-specs gates premerge`
- AND the recipe does not target `ai-specs/bin/premerge_guardian.py`

#### Scenario: An empty archive blocks

- GIVEN the archive folder holds no `tasks.md`, no `archived.md` and no `specs/**/*.md`
- WHEN the pre-merge guardian runs
- THEN it fails with a blocker stating that the archive candidate is empty and must hold the change's plan or its delta

#### Scenario: A standard archive without a Log blocks

- GIVEN the archived plan and a delta make a `standard` change
- AND the plan has no `## Log` section
- WHEN the pre-merge guardian runs
- THEN it fails with a blocker stating that the `## Log` section is missing and that the tier requires `L1`

#### Scenario: Missing explore is never a guardian blocker

- GIVEN a `standard` archive with a passing `## Verification` and no `explore.md`, `proposal.md` or `design.md`
- WHEN the pre-merge guardian runs
- THEN it reports OK
- AND explore enforcement remains a plan-phase skill responsibility

#### Scenario: Guardian ignores unrelated archived changes

- GIVEN other folders under `openspec/changes/archive/` predate this contract and
  lack a parsable plan or verify evidence
- WHEN the pre-merge guardian runs for the slug under merge
- THEN only that slug is evaluated
- AND no blocker mentions the older archived changes

#### Scenario: Guardian consumes the propagated planning root

- GIVEN a subrepo-context change whose planning root is the proven superrepo
- AND the guardian runs with `--root <super>`
- WHEN the archive and verify checks evaluate
- THEN it inspects `<super>/openspec/changes/archive/<slug>/`
- AND it does not consult a subrepo-local change folder in place of that tree

#### Scenario: Guardian without --root is refused

- GIVEN the request carries no `--root`
- WHEN the pre-merge guardian runs
- THEN it exits `2` with `ERROR: missing required option: --root`
- AND no change is graded

### Requirement: Pre-tool-use artifact gate hook

The `plan-build-flow` recipe SHALL distribute a `pre-tool-use` runtime hook
(recipe key `hooks/plan-build-gate.sh`, served in process by the
`ai-specs plan-build-gate` verb with no script materialized,
`matcher = Edit|Write|MultiEdit|NotebookEdit`, `blocking = true`) that
machine-enforces the objective refutations of a pending write and requires no plan
in any mode. The hook SHALL follow the normalized hook contract: read stdin JSON
`{event, tool_name, tool_input, cwd}`, exit `0` to allow, exit `2` to block, and
fail open (exit `0`) on malformed input, on an event that cannot be associated with
a repository target, and on a target outside that repository.

The hook SHALL derive the repository root of the target (`git rev-parse
--show-toplevel` of the target's directory) and compare paths component-aware, so a
lookalike sibling path never matches.

The hook SHALL refuse a graded write only when a refutation is proven, and every
refusal MUST name the rule, the fact that proves it and the exits that resolve it:

- **R1** — the write targets the canonical spec tree (`odd/specs/` or
  `openspec/specs/`, in either mode) and the paired change carries no delta, active
  or archived, under its `specs/` folder. Promotion is the only writer of that tree.
- **R2** — the write targets, or the branch's diff against its base already
  contains, a path matching `high_risk_paths` declared by the project in
  `[recipes.plan-build-flow.config]` of `ai-specs/ai-specs.toml`, without the
  evidence the mode requires: in `odd` mode a commit of `<base>..HEAD` carrying a
  `Risk: item N (<reason>)` trailer, in `openspec` mode a plan the diff contributes.

No plan, declaration or authorization is required for a production write in any
mode. Product work — a graded path outside the planning trees `odd/` and
`openspec/`, minus the project's `product_exclude` globs — is first graded at the
`work-start` ledger checkpoint, whose block takes precedence over the refutations and
is owned by the tracker-ledger domain. The hook SHALL NOT grade agent configuration
(gitignored `.claude/settings*.json` and `.claude/hooks/*`) or planning artifacts
(`odd/changes/**`, `odd/tasks/**`, `openspec/changes/**`), so writing them is never
blocked. A fact the hook cannot observe, such as an unresolvable base ref, is
reported as a note on stderr and never blocks.

The gate SHALL be non-bypassable: it exposes no environment on/off switch, and
`PLAN_BUILD_GATE_MODE` SHALL have no effect. The repository-declared mode only
selects which planning tree and which form of evidence R1 and R2 read; it never
waives a refutation.

Because the hook pipeline exposes no pre-file-write event for `cursor`, this hook
enforces on `claude`, `opencode`, `pi`, and `omp` only; `cursor` retains the
advisory skill + workflow-rules layer.

#### Scenario: A production edit without a plan is allowed

- GIVEN no plan, change folder or delta exists for the branch, in either mode
- AND a `Write` targets a production file that no declared high-risk pattern matches
- WHEN the hook receives the event
- THEN it MUST exit 0
- AND no output asks for a plan

#### Scenario: A hand write to a canonical spec without a delta is refused

- GIVEN the paired change carries no delta under its `specs/` folder
- AND a `Write` targets `odd/specs/<domain>/spec.md`
- WHEN the hook receives the event
- THEN it MUST exit 2
- AND the refusal names R1, the missing delta and `ai-specs specs promote`

#### Scenario: A canonical spec write with a delta is allowed

- GIVEN the paired change carries a delta under `odd/changes/<change>/specs/`, active or archived
  (an archived ODD change carries it as the `archived.md` manifest)
- AND a `Write` targets `odd/specs/<domain>/spec.md`
- WHEN the hook receives the event
- THEN it MUST exit 0

#### Scenario: A high-risk path without evidence is refused in odd mode

- GIVEN the project declares `high_risk_paths = ["internal/gates/**"]` and the mode is `odd`
- AND no commit of `<base>..HEAD` carries a `Risk: item N (<reason>)` trailer
- AND a `Write` targets `internal/gates/gates.go`
- WHEN the hook receives the event
- THEN it MUST exit 2
- AND the refusal names R2 and the `Risk: item N` trailer, and a bare `Risk: none` does not satisfy it

#### Scenario: A high-risk path without a plan is refused in openspec mode

- GIVEN the project declares a high-risk pattern and the mode is `openspec`
- AND the branch's diff contributes no plan for the paired change
- AND a `Write` targets a path matching that pattern
- WHEN the hook receives the event
- THEN it MUST exit 2
- AND the refusal names R2 and the plan to write and commit

#### Scenario: Planning artifacts and agent configuration are never graded

- GIVEN a `Write` targets `odd/tasks/<change>.md`, `odd/changes/<change>/specs/<domain>/spec.md`, `openspec/changes/<slug>/tasks.md` or `.claude/hooks/x.sh`
- WHEN the hook receives the event
- THEN it MUST exit 0
- AND no refutation applies to the target

#### Scenario: Fail-open on malformed input

- GIVEN malformed JSON, a missing `file_path`, or an event that cannot identify a target repository
- WHEN the hook runs
- THEN it MUST exit 0

#### Scenario: No mode bypass

- GIVEN a `Write` to `odd/specs/<domain>/spec.md` whose paired change carries no delta
- AND any `PLAN_BUILD_GATE_MODE` value is set in the environment
- WHEN the hook runs
- THEN it MUST still exit 2
- AND the mode environment variable MUST have no effect because the gate has no off switch

#### Scenario: ODD mode requires no plan

- GIVEN the resolved mode is `odd`
- AND the current branch is `fix/thing` with no `odd/tasks/thing.md`
- AND a `Write` targets a production file that no refutation covers
- WHEN the hook runs
- THEN it MUST exit 0
- AND no refusal names `odd/tasks/thing.md`

#### Scenario: Declared OpenSpec mode requires no plan either

- GIVEN the manifest declares `mode = "openspec"`
- AND no `openspec/changes/<slug>/tasks.md` exists
- WHEN a production write that no refutation covers is attempted
- THEN the hook MUST exit 0

### Requirement: ODD mode refutes only spec artifacts

In ODD mode the guardian and the write gate SHALL grade only the spec artifacts
and the objective refutations, and SHALL NOT parse, validate, classify or
require the ODD plan at `odd/tasks/<change>.md`.

The refutations that SHALL apply are R-a (a canonical spec touched without a
delta), R-b (a declared high-risk path changed), R-c (an asset root changed
without `asset_sums`), the promotion parity of `odd/changes/<change>/specs`
against `odd/specs` — active and archived — and the archive rules. For R-a the
archive manifest of an ODD change counts as the change's delta, but only when it
records the canonical domain of every canonical spec the diff changes; a manifest
that does not cover a changed domain SHALL still block as a promotion bypass. R3, R4 and R5
are the OpenSpec `none`-change mechanics and SHALL NOT be evaluated in odd mode,
and no odd-mode message SHALL name a tier or a depth.

The only plan-level fact ai-specs keeps in odd mode is a path predicate: a
branch pairs a change because a change folder exists, or because
`odd/tasks/<change>.md` exists as a regular file inside the repository. That
fact SHALL only decide which change a branch pairs and whether a worktree is a
change; it SHALL never change a verdict, trigger a refutation, or appear as a
demand. Absence of the plan SHALL block nothing and SHALL ask for no
authorization.

#### Scenario: Odd guardian never reads the plan

- **GIVEN** an odd change whose plan declares `S#` rows with no `## Verification` grading
- **WHEN** `ai-specs gates premerge` runs in `mode = "odd"`
- **THEN** no plan-verification refutation is produced
- **AND** the verdict does not depend on the plan's contents

#### Scenario: Odd change without a plan is not blocked

- **GIVEN** an odd change folder carrying a delta and no `odd/tasks/<change>.md`
- **WHEN** the pre-merge guardian grades it
- **THEN** the missing plan is not a blocker and no authorization is requested
- **AND** the delta's promotion parity is still graded

#### Scenario: Odd change without a delta is not nagged

- **GIVEN** an odd change the agent judged small, with no delta and a large diff
- **WHEN** the guardian grades it
- **THEN** no size or removed-contract refutation tells the user to write a plan
- **AND** no tier word appears in the output


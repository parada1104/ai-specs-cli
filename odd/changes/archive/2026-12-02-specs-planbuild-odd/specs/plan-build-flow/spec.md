# plan-build-flow Specification

## ADDED Requirements

### Requirement: Change tier derived from artifacts

Plan Build SHALL NOT classify, estimate or ask for a planning depth. In `openspec`
mode the CLI derives the tier of a change from the artifacts of its change folder,
at the pre-tool-use gate and at the pre-merge guardian, and no declaration decides
it: no plan and no delta is `none`, a plan alone (`tasks.md`) or a delta alone
(`specs/**/*.md`) is `light`, and a plan with a delta is `standard`. A delta with no
plan is allowed and stays `light`; a delta never forces a plan.

A standalone `Depth: <light|standard|full>` line in `tasks.md` and the `--tier`
option of `ai-specs gates premerge` are coherence assertions, never a choice: a
declared value that differs from the derived tier blocks with a message that names
the derived tier, the declared one, and both exits (complete the artifacts up to the
declared tier, or drop the declaration).

The tier `full` no longer exists. A `Depth: full` line or `--tier full` blocks with
the migration message that names `Depth: standard`:

```text
<location>: the full tier was removed: migrate the change to `Depth: standard` (the plan plus at least one `specs/` delta)
```

`odd` mode has no tier at all; its contract is *ODD mode carries no change tier*.
Direct implementation verbs on a request with no change folder MUST NOT skip the plan
the change needs: the skill derives the artifacts first, and a small change that
leaves no durable task artifact writes no plan, no folder and no delta.

#### Scenario: The artifacts derive the tier

- **GIVEN** a project whose manifest resolves `mode = "openspec"`
- **WHEN** `ai-specs gates premerge <slug> --root .` grades a change whose archive holds a plan alone
- **THEN** the verdict is `premerge-guardian: OK (light)`
- **AND** a change whose archive holds a plan and a delta derives `standard`, and a change with no folder and no archive derives `none`

#### Scenario: A contradicting Depth line blocks

- **GIVEN** an `openspec` change whose archive holds a plan alone and a standalone `Depth: standard` line
- **WHEN** the pre-merge guardian runs
- **THEN** it blocks with a message stating that the artifacts derive `light`, not the declared `standard`
- **AND** the message names both exits: add a `specs/` delta to reach `standard`, or drop the declaration

#### Scenario: The removed full tier blocks with the migration message

- **GIVEN** an `openspec` change that declares `Depth: full`, or a run with `--tier full`
- **WHEN** the pre-merge guardian runs
- **THEN** it blocks with the migration message stating that the full tier was removed and naming `Depth: standard`
- **AND** the change is never downgraded silently

#### Scenario: Direct implement still derives the artifacts first

- **GIVEN** the user says "implement X" and the change needs a plan
- **WHEN** the skill evaluates the request in `openspec` mode
- **THEN** it writes the plan, and the delta when the change alters an observable rule, before touching production code
- **AND** a small change that needs no durable task artifact writes none

## MODIFIED Requirements

### Requirement: Ambient planning trigger

In `openspec` mode the bundled skill SHALL auto-invoke on substantial change
requests, derive the artifacts the change needs (a plan, and a delta when the change
adds, modifies or removes an observable rule), write them during planning, and stop
for human authorization. Planning MUST NOT require slash commands or a dedicated
worktree. In `odd` mode ODD owns planning and approval, so the skill SHALL NOT write
a second plan or ask for another go-ahead.

#### Scenario: Plan stops before implementation

- GIVEN a developer requests a substantial change in `openspec` mode
- WHEN planning completes
- THEN the plan `openspec/changes/<slug>/tasks.md` exists, with a delta when the change alters an observable rule
- AND no production code files were modified

### Requirement: PR artifact gate

In `openspec` mode the skill and generated brief fragments SHALL block PR/MR
creation until the change's plan parses (`openspec/changes/<slug>/tasks.md` with
`## Specs` and `## Tasks`, plus `## Log` with `L1` from `standard` up) or, for a
change that carries only a delta, until that delta exists, and until the plan and
the delta are committed on the review branch and contributed by the change's own
diff. `proposal.md`, `design.md` and `verify-report.md` are accepted and honoured
when present and are never required. A change that derives `none` creates no folder
and owes no artifact here. In `odd` mode the gate SHALL NOT require a plan: a PR
waits only until the change's deltas are promoted and archived and the objective
refutations pass.

#### Scenario: PR blocked when the plan does not parse

- GIVEN implementation is complete and the change's `tasks.md` has no `## Tasks` table
- WHEN an agent attempts to open a PR
- THEN the skill stops with a blocker to complete the plan first

#### Scenario: PR blocked while the plan is uncommitted

- GIVEN a change whose plan and delta exist only in the working tree
- WHEN an agent attempts to open a PR
- THEN the skill stops with a blocker to commit the planning files first

#### Scenario: PR allowed with a plan that parses

- GIVEN a `light` change whose committed folder holds only a `tasks.md` that parses
- WHEN the artifact gate is evaluated before PR creation
- THEN PR creation may proceed
- AND no blocker names `proposal.md`

#### Scenario: PR allowed for a standard change with plan and delta

- GIVEN a `standard` change whose committed `tasks.md` carries `## Specs`, `## Tasks` and a `## Log` with `L1`, and a delta under `specs/`
- WHEN the artifact gate is evaluated before PR creation
- THEN PR creation may proceed

#### Scenario: ODD mode requires no plan for the PR

- GIVEN the resolved mode is `odd` and the change's deltas are promoted and archived
- WHEN the artifact gate is evaluated before PR creation
- THEN PR creation may proceed without any `odd/tasks/<change>.md`

### Requirement: Artifact store degradation and default

The recipe SHALL separate persistence from readiness. Plan-build readiness SHALL be
proven exclusively by file-backed artifacts under the canonical change-folder tree
of the resolved mode: in `openspec` mode `openspec/changes/<slug>/`, holding the
plan `tasks.md` with its `## Specs` and `## Tasks` sections and, from `standard`
up, its `## Log` and `## Verification` rows, committed together with any delta;
`verify-report.md` counts only as the legacy evidence file the staged verify gate
reads when the plan has no `## Verification` section. The preflight-resolved store
(`openspec|engram|both`) MUST NOT be consulted for readiness and MUST NOT alter any
PR/archive gate, staged verify gate, or pre-merge guardian decision.

The store SHALL act only as an external-session persistence preference. When
Engram is unavailable, the skill SHALL fall back to file artifacts. When Engram
is present but no preflight resolved a store, the default SHALL be file
artifacts under `openspec/changes/<slug>/`. Engram MAY mirror artifacts but MUST
NOT replace them; a memory-only presence MUST NOT satisfy any readiness check.

#### Scenario: Default store with Engram but no preflight

- GIVEN Engram is available and no artifact-store preflight ran
- WHEN planning starts producing artifacts
- THEN artifacts are written as files, not memory-only

#### Scenario: Store selection never changes readiness

- GIVEN a store of `openspec`, `engram`, or `both` is resolved
- AND the same change folder state exists in each case
- WHEN the PR artifact gate or pre-merge guardian runs
- THEN the decision is identical across all three selections

#### Scenario: Openspec store keeps file-backed enforcement

- GIVEN the store resolves to `openspec`
- WHEN planning and gates run
- THEN artifacts are written under `openspec/changes/<slug>/`
- AND gate decisions follow the file-backed readiness invariant

#### Scenario: Engram memory-only cannot satisfy the plan

- GIVEN the store resolves to `engram`
- AND `openspec/changes/<slug>/` lacks the plan `tasks.md` while an Engram
  mirror holds it
- WHEN the PR artifact gate or pre-merge guardian runs
- THEN it blocks on the missing repository artifact
- AND the Engram mirror does not change the decision

#### Scenario: Engram mirror cannot satisfy verify evidence

- GIVEN the store resolves to `engram`
- AND the `standard` change's plan has no `## Verification` rows and no `verify-report.md` exists in the change folder, while Engram holds the evidence
- WHEN the staged verify gate or pre-merge guardian runs
- THEN the verify evidence is treated as missing
- AND the change is blocked until the file evidence exists

#### Scenario: Both store mirrors but never replaces canonical files

- GIVEN the store resolves to `both`
- WHEN planning produces artifacts
- THEN `openspec/changes/<slug>/` remains the canonical readiness source
- AND the Engram mirror never substitutes for a missing artifact

#### Scenario: No preflight and no Engram fall back to files

- GIVEN Engram is unavailable and no preflight resolved a store
- WHEN planning starts producing artifacts
- THEN file artifacts under `openspec/changes/<slug>/` are used
- AND no readiness check is skipped or relaxed

### Requirement: Vocabulary hygiene in generated output

Generated `[provides.brief]` fragments MUST NOT contain the strings "SDD" or
"spec-driven" and MUST NOT reference `/plan` or `/build`; the recipe README MUST NOT
contain "SDD" or "spec-driven". `openspec` and `odd` are execution-mode names, not
forbidden vocabulary.

#### Scenario: Brief and README are vocabulary-clean

- GIVEN the recipe is synced
- WHEN brief fragments and README are scanned
- THEN "SDD" and "spec-driven" are absent from both
- AND slash-command names are absent from the brief fragments

### Requirement: Coexistence with classic SDD

Enabling `plan-build-flow` MUST NOT modify, remove, or rename any existing classic
SDD command, skill, or recipe outside this recipe's own surface. This change MUST
also leave removed `[sdd]` configuration concepts removed: it MUST NOT reintroduce a
`[sdd]` section, a planning decision matrix, or an `artifact_root` selector. Where
ODD artifacts live is configured only by `[project].artifact_scope`.

#### Scenario: Classic flow and removed configuration remain unaffected

- GIVEN a project with classic SDD commands already synced
- AND the project does not declare `[sdd]` or `artifact_root`
- WHEN `plan-build-flow` is enabled and synced
- THEN all pre-existing non-plan-build-flow commands and skills remain unchanged
- AND the artifact root still follows `[project].artifact_scope`, with no new configuration

### Requirement: Standard explore enforcement criteria

For a `standard` change (a plan with a delta) in `openspec` mode, the skill SHALL
require `explore.md` when any of the following hold at plan start:

1. Two or more plausible approaches with material trade-offs.
2. Concrete files to edit cannot yet be named.
3. Project docs or skills conflict on the approach.
4. The user signals uncertainty about approach or location.
5. A prior attempt at the same intent failed or was reverted.

The skill SHALL skip `explore.md` only when all of the following hold:

1. Concrete file path(s) and expected behavior are known.
2. A single obvious approach exists in a known area.
3. None of the require-explore signals above apply.

When explore is skipped, `tasks.md` MUST include a one-line
`Explore: skipped — <reason>` record before authorization.

Explore enforcement is a plan-phase skill responsibility. No machine gate SHALL
block PR creation, archive-tail, or merge for a missing `explore.md`.

#### Scenario: Explore required for multi-approach standard change

- GIVEN a `standard` change and two plausible approaches
- WHEN planning runs
- THEN `explore.md` is written before authorization
- AND the plan does not rely on an Explore skipped line alone

#### Scenario: Explore skipped with recorded reason

- GIVEN a `standard` change, named files, and a single obvious approach
- WHEN planning runs
- THEN `explore.md` MAY be omitted
- AND `tasks.md` contains `Explore: skipped —` with a short reason

#### Scenario: Missing explore never blocks a gate

- GIVEN a `standard` change with no `explore.md`
- WHEN the PR artifact gate, archive-tail and the pre-merge guardian run
- THEN no machine gate blocks for the missing `explore.md`

### Requirement: Staged verify gate

In `openspec` mode, after apply and before archive-tail, and again before merge,
the verification evidence of a change SHALL be graded by the tier its artifacts
derive:

- **`none` and `light` — advisory**: a change without both a plan and a delta
  carries no verification duty; the gates MUST NOT block archive-tail or merge for
  missing verification evidence, and the skill MAY warn.
- **`standard` — enforcement**: every `S#` declared under the plan's `## Specs`
  MUST have exactly one row in the plan's `## Verification` section.

**Plan evidence.** A row has the form ``- **S1: PASS** — `<command>`, exit 0``; a row
labelled `Criterion 1` is read as the same ordinal. The staged verify gate MUST block when:

- a declared `S#` has no row, or has more than one row, or a row names an
  undeclared id;
- a `PASS` or `FAIL` row does not record exactly one command in backticks that
  opens the evidence, with no prose before it and no bare second backticked
  value, because a verdict without a command records no run;
- a row records a failing run (a non-zero `exit N`, or the word `fail` or
  `failed`), or its verdict is `FAIL`;
- the first word of a recorded command does not resolve: a path starting with `./`
  or `/` MUST be a regular file, and a bare word MUST be found on `PATH`.

An `N/A` row MUST carry its reason and is exempt from the command and failure rules.

**Legacy evidence.** `verify-report.md` is the legacy evidence file: it is read
only when the plan has no `## Verification` section at all, and a present but
unparseable section is a blocker, never a fallback. A legacy report MUST exist in
the change folder and record, in one `## Verify evidence` block, a verdict that is
not failing, a command, exit `0`, a valid calendar date in `YYYY-MM-DD` form, and a
commit SHA of 7 to 40 hex characters.

Enforcement applies at two points: the skill MUST NOT complete archive-tail for a
`standard` change whose evidence does not satisfy this gate, and the pre-archive
gate and the pre-merge guardian MUST block on the same rule. `none` and `light`
MUST NOT be blocked at either point for missing evidence. There is no bypass flag.
In `odd` mode the guardian never reads the plan, so no verification row is graded
there: ODD owns that evidence.

#### Scenario: Light archive without verification is allowed

- GIVEN a `light` change whose plan carries no `## Verification` section
- AND no `verify-report.md` exists
- WHEN archive-tail runs and the pre-merge guardian runs
- THEN neither step adds a verify-evidence blocker
- AND the skill may still warn that evidence is missing

#### Scenario: Standard blocked without a row for every declared spec

- GIVEN a `standard` change whose plan declares `S1` and `S2` and whose `## Verification` has a row for `S1` only
- WHEN the pre-archive gate or the pre-merge guardian runs
- THEN it fails with the blocker `verification is missing a row for S2: add "- **S2: PASS** — <evidence>"`

#### Scenario: A verdict without a command records no run

- GIVEN a `standard` change whose row reads `- **S1: PASS** — nothing executed`
- WHEN the staged verify gate is evaluated
- THEN it fails with a blocker stating that the row must name the command it ran in backticks

#### Scenario: A failing run or an unresolvable command blocks

- GIVEN a `standard` change whose row records `exit 1`, or names a command that does not resolve
- WHEN the staged verify gate is evaluated
- THEN it fails with a blocker naming the row and the failing run or the command

#### Scenario: An N/A row with a reason is exempt

- GIVEN a `standard` change whose row reads `- **S2: N/A** — the CLI cannot judge this requirement`
- WHEN the staged verify gate is evaluated
- THEN the row adds no blocker

#### Scenario: Legacy report needs command, exit, date, and SHA

- GIVEN a `standard` change whose plan has no `## Verification` section
- AND a `verify-report.md` that claims success without naming a command, exit status, date, and commit SHA
- WHEN the staged verify gate is evaluated
- THEN it fails with a blocker naming each missing field

#### Scenario: No evidence at all blocks a standard change

- GIVEN a `standard` change whose plan has no `## Verification` section and no `verify-report.md`
- WHEN the staged verify gate is evaluated
- THEN it fails with the blocker `standard verify evidence requires dedicated verify-report.md`

#### Scenario: Build sequence keeps verify before archive

- GIVEN an authorized `standard` change
- WHEN build runs
- THEN verify evidence is produced before archive-tail on the review branch
- AND the pre-merge guardian re-checks the same evidence after archive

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
change that carries a delta, active or archived, is present in its canonical spec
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
(read from the archived folder once archived), and the objective refutations apply.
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

### Requirement: Artifact scope per repository

Plan Build SHALL resolve the root that holds its ODD artifacts from
`[project].artifact_scope` in the project manifest, with the values `root` and
`subrepo` and the default `root`. An absent, unreadable or unknown value SHALL
resolve to `root`, and an unknown value SHALL be reported as invalid rather than
silently applied. The manifest SHALL remain the centralized project configuration
and SHALL be discovered from the central superproject when a session runs inside a
submodule; discovering it MUST NOT move artifact resolution back to the superrepo.

`root` SHALL keep the pre-existing behavior unchanged: the artifact root is the
repository root the command was given. `subrepo` SHALL make the artifact root the
repository where the session runs, so a session inside a submodule reads and
writes its own `odd/tasks/<change>.md`, `odd/changes/<change>/` and
`odd/specs/<domain>/spec.md`, while a session in the superrepo keeps configuration,
recipes, dependency and `sync` fan-out work flowing through that same manifest.
Artifacts of one change SHALL NOT be read or written across repositories: a change
spanning two repositories is two changes with the same name, coordinated outside
the CLI.

Under `subrepo` scope with the topology resolved to `monorepo-submodules`, the
superrepo SHALL owe no ODD artifact for a session running in it: the pre-tool-use
artifact gate SHALL NOT block a production write there for a missing plan or change
folder, and no change artifact SHALL be synthesized for it.

#### Scenario: The default scope keeps root behavior

- GIVEN a project manifest with no `artifact_scope` key
- WHEN any artifact root is resolved
- THEN the resolved scope is `root`
- AND the artifact root is the repository root the command was given

#### Scenario: An explicit subrepo scope follows the session repository

- GIVEN a superproject manifest declaring `artifact_scope = "subrepo"`
- AND a session running inside a declared submodule of that superproject
- WHEN the pre-tool-use artifact gate grades a write to the submodule's `odd/specs/<domain>/spec.md` on branch `feat/thing`
- THEN it looks for the delta under the submodule's `odd/changes/thing/specs/`, never under the superproject's
- AND the manifest that declares the mode, posture and tracker configuration is still the superproject one

#### Scenario: The superrepo owes no artifact under subrepo scope

- GIVEN a superproject manifest declaring `artifact_scope = "subrepo"`
- AND a `Write` targeting a production path of the superrepo
- WHEN the pre-tool-use artifact gate runs
- THEN it exits 0 without requiring a plan or a change folder

#### Scenario: An unknown scope value is reported, not applied

- GIVEN the manifest declares `artifact_scope = "workspace"`
- WHEN the artifact scope is resolved
- THEN the resolved scope is `root`
- AND the invalid declared value is reported as an error

#### Scenario: A standalone repository is unaffected

- GIVEN a standalone repository whose manifest declares `artifact_scope = "subrepo"`
- WHEN the artifact root is resolved
- THEN the artifact root is that repository root
- AND no superproject or subrepo is inferred

### Requirement: Plan Build execution modes

Plan Build SHALL resolve exactly one execution mode per repository from
`[recipes.plan-build-flow.config] mode` in the project manifest, with the values
`auto`, `odd` and `openspec`, and the default `auto`. `auto` SHALL infer the mode
from the presence of the Gentle AI state directory inside the repository's Git
common directory (`<git-common-dir>/gentle-ai/`): present resolves to `odd`,
absent resolves to `openspec`. An explicit `odd` or `openspec` value SHALL win
over the inference. An absent, unreadable or invalid `mode` value SHALL resolve to
`auto`, and an unresolvable Git common directory SHALL resolve to `openspec`.

The mode SHALL select which planning tree Plan Build reads and writes, and whether
the tier vocabulary applies (`openspec` only). No mode requires a plan for a
production write: the pre-tool-use gate refuses only a proven refutation.
`openspec` mode SHALL retain the OpenSpec-centered behavior, deriving its tier from
the artifacts of the change.

#### Scenario: An explicit mode wins over inference

- GIVEN a repository without a `<git-common-dir>/gentle-ai/` directory
- AND the manifest declares `mode = "odd"`
- WHEN Plan Build resolves the mode
- THEN the resolved mode is `odd`

#### Scenario: Auto infers ODD from the Gentle AI state directory

- GIVEN the manifest declares no `mode`, or declares `mode = "auto"`
- AND `<git-common-dir>/gentle-ai/` exists
- WHEN Plan Build resolves the mode
- THEN the resolved mode is `odd`

#### Scenario: Auto without Gentle AI state stays OpenSpec

- GIVEN the manifest declares no `mode`, or declares `mode = "auto"`
- AND `<git-common-dir>/gentle-ai/` does not exist
- WHEN Plan Build resolves the mode
- THEN the resolved mode is `openspec`

#### Scenario: An unusable value still follows the inference

- GIVEN the manifest is missing, unreadable, or carries an unknown `mode` value
- WHEN Plan Build resolves the mode
- THEN the declared value is treated as `auto` and the state-directory inference decides
- AND an unresolvable Git common directory resolves to `openspec`, keeping the flow on the OpenSpec planning tree

### Requirement: ODD change plan pairing

In `odd` mode a branch pairs a change by name: `<change>` is the last path segment
of the current branch name, with any leading prefix segment (`feat/`, `fix/`,
`chore/`, or any other) stripped, so `feat/thing` and `fix/thing` both resolve to
`thing`. The branch pairs that change because the change folder
`odd/changes/<change>/` exists, or because `odd/tasks/<change>.md` exists as a
regular file whose real path stays inside the repository. That fact decides only
which change a branch pairs and whether a worktree is a change at all, and it SHALL
NOT become a demand: a missing plan, or a plan that is not a regular file, pairs
nothing and blocks nothing, and no gate or guardian message asks the user to write or
fix `odd/tasks/<change>.md`. A detached HEAD pairs no change from its branch.

#### Scenario: A prefixed branch pairs its plan-only change

- GIVEN `odd` mode is active and the current branch is `feat/add-thing`
- AND `odd/tasks/add-thing.md` is a regular file
- WHEN `ai-specs gates premerge --root <root>` resolves the change without an explicit name
- THEN the change is `add-thing`

#### Scenario: A missing ODD plan blocks nothing

- GIVEN `odd` mode is active and no `odd/tasks/<change>.md` exists for the branch
- WHEN a `Write` targets a production file that no refutation covers
- THEN the gate exits 0
- AND no output names `odd/tasks/<change>.md` as a file to write

#### Scenario: A directory at the plan path pairs nothing

- GIVEN `odd` mode is active and `odd/tasks/<change>.md` exists as a directory
- WHEN the change is resolved from the branch
- THEN that path does not pair the change

#### Scenario: Writing the ODD plan is never blocked

- GIVEN `odd` mode is active and no plan exists yet for the branch
- WHEN a `Write` targets `odd/tasks/<change>.md`
- THEN the gate exits 0 because planning artifacts are never graded

#### Scenario: A detached HEAD pairs no change from the branch

- GIVEN `odd` mode is active and HEAD is detached with no branch name
- WHEN the change is resolved without `--change`
- THEN the branch pairs nothing
- AND resolution falls to the only active change folder under `odd/changes/`, or fails by naming the ways to pair

## REMOVED Requirements

### Requirement: Full phase compatibility

Removed: the logical phase machine and its executor dispatch are no longer part of the recipe.

### Requirement: Change depth classifier

Removed: no depth is classified; replaced by *Change tier derived from artifacts*.

### Requirement: Adversarial depth conflict detection

Removed: there is no signal tier to compare with a requested depth, so no depth conflict exists.

### Requirement: Conflict ask before planning chain

Removed: no depth conflict exists to ask about.

### Requirement: Depth resolution annotation

Removed: the `Requested depth`, `Signal depth`, `Decided depth` and `Decision source` annotations are not read by any consumer.

### Requirement: Higher decided tier completes its chain

Removed: no tier is decided, so no decided tier has a chain to complete.

### Requirement: Topology-aware planning artifact root

Removed: the plan-build gate no longer resolves a central superproject planning root; it uses the nearest repository root of the target.

### Requirement: Robust submodule root discovery

Removed: with no central planning root to resolve, the gate has no submodule discovery step.

### Requirement: Canonical path normalization and symlink boundaries

Removed: the central artifact-root allowance this requirement bounded no longer exists.

### Requirement: Centralized artifact convention

Removed: artifact location is governed by `[project].artifact_scope`, not by a central superproject convention of the gate.

### Requirement: Central artifact writes are narrowly allowed

Removed: the gate grades no write against a central artifact root; planning artifacts are never graded.

### Requirement: Cross-repository planning has no orchestration side effects

Removed: the gate resolves no planning root across repositories, so there is no resolution step left to constrain.

### Requirement: Depth artifact minima

Removed: no tier has artifact minima; the plan grammar, the staged verify gate and the promotion parity check replace them.

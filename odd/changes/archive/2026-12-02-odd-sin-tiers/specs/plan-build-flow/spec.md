## MODIFIED Requirements

### Requirement: Change depth classifier

The bundled skill SHALL classify each substantial request into exactly one
planning depth before production edits, **in `openspec` mode only**. This
requirement governs the OpenSpec/SDD planning chain; ODD mode has no depth and no
tier, because ODD owns its own plan and its own small/large judgment.

- **Full** — explore → proposal → spec → design → tasks
- **Standard** — conditional explore → proposal → spec → tasks
- **Light** — proposal → tasks

Minimum artifacts per depth are normative in *Depth artifact minima*; this
requirement names the chain order only and MUST NOT restate the minima.
Classification SHALL compute a **signal** tier from size/scope heuristics AND
separately detect an **explicit user depth request** when the user names a tier
or clearly equivalent planning depth (including common English and Spanish
phrasings such as "full SDD", "flujo completo", "solo tasks", "tasks only").

The **decided** depth MUST be recorded in `tasks.md` as a standalone lowercase
line of the exact form `Depth: <light|standard|full>`, with no trailing text on
that line, so existing tier-inference consumers keep matching it. Direct
implementation verbs on a request with no existing change folder MUST NOT skip
planning.

In ODD mode no depth is classified, no `Depth:` line is written into
`odd/tasks/<change>.md`, and no consumer reads one: the agent decides the size of
the change and that judgment decides whether the change carries spec deltas.

#### Scenario: Full depth for ambiguous scope

- **GIVEN** a request for a new cross-cutting capability with unclear boundaries
- **AND** the user did not state a conflicting explicit depth
- **WHEN** planning starts
- **THEN** the full planning chain runs
- **AND** tier minimum artifacts exist before build

#### Scenario: Light depth for scoped fix

- **GIVEN** a one-file bug fix with an explicit file and expected edit
- **AND** the user did not state a conflicting explicit depth
- **WHEN** planning starts
- **THEN** `proposal.md` and `tasks.md` are required, and nothing else
- **AND** no production code is modified during planning

#### Scenario: Direct implement still plans first

- **GIVEN** the user says "implement X" with no `openspec/changes/<slug>/` folder
- **WHEN** the skill evaluates the request
- **THEN** it classifies depth and runs the plan phase before build
- **AND** stops for authorization unless the tier is trivially light and inline build is allowed

#### Scenario: ODD mode classifies no depth

- **GIVEN** a project whose manifest resolves `mode = "odd"`
- **WHEN** a substantial request is planned
- **THEN** no depth is classified and no `Depth:` line is required
- **AND** the change carries a plan at `odd/tasks/<change>.md` and spec deltas only if the agent judged that it has them

### Requirement: Depth artifact minima

The bundled skill SHALL require these minimum planning artifacts before build
**in `openspec` mode**, and the OpenSpec pre-merge guardian SHALL enforce the
same sets against the archived folder before merge:

- **Light** — `proposal.md` and `tasks.md`. A short proposal (Why / What /
  Non-goals) satisfies Light; `design.md` is not required.
- **Standard** — `proposal.md`, `tasks.md`, and at least one spec delta under
  `specs/`. `explore.md` is additionally required at plan time when the Standard
  explore criteria match.
- **Full** — `tasks.md`, plus `proposal.md` or `design.md`, plus at least one
  spec delta under `specs/`. `explore.md` is expected as the first chain
  artifact and is enforced by the skill, not by the guardian.

These minima define the "tier minimum planning files" referenced by the PR
artifact gate and the pre-merge merge guardian. They do not change how a depth
is decided, and they do not alter adversarial depth conflict handling.

ODD mode has no minima: a small change owes no spec artifact at all, and a
change that carries deltas owes their promotion parity against `odd/specs`. The
odd guardian never grades the ODD plan, so no minimum can be expressed over
`odd/tasks/<change>.md`.

#### Scenario: Light requires proposal and tasks

- GIVEN a one-file bug fix classified as Light
- WHEN planning completes
- THEN both `proposal.md` and `tasks.md` exist under the change folder
- AND no production code was modified during planning

#### Scenario: Standard requires proposal, tasks, and spec

- GIVEN a scoped multi-file feature classified as Standard
- WHEN planning completes
- THEN `proposal.md`, `tasks.md`, and at least one `specs/**/*.md` exist
- AND either `explore.md` exists or `tasks.md` contains `Explore: skipped —`

#### Scenario: Full minima unchanged by this contract

- GIVEN a change classified as Full
- WHEN planning completes
- THEN `tasks.md`, `proposal.md` or `design.md`, and at least one
  `specs/**/*.md` exist
- AND the guardian does not require `explore.md` on disk

#### Scenario: Decided deeper tier uses the deeper minima

- GIVEN a depth conflict resolved in favour of a deeper tier
- WHEN planning continues
- THEN the minima of the decided tier apply
- AND artifacts already written for the shallower tier are not relabelled as
  satisfying the deeper tier

#### Scenario: ODD mode owes no depth minimum

- GIVEN a project whose manifest resolves `mode = "odd"`
- AND a change the agent judged small, with a plan and no delta
- WHEN the pre-merge guardian grades it
- THEN no depth minimum is applied and the change passes on its objective refutations
- AND a change that carries deltas is graded only on their promotion parity

## ADDED Requirements

### Requirement: ODD mode carries no change tier

In a project whose manifest resolves `mode = "odd"`, the pre-merge guardian
SHALL report its verdict without a tier, and no tier SHALL be derived from the
change's artifacts. The odd verdict is `premerge-guardian: OK` when the change
came from the branch and `premerge-guardian: OK (change <change>)` when a name
was supplied; no `none`, `light`, `standard` or `full` word appears in the odd
verdict, its notes or its blockers.

`gates premerge --tier <value>` in an odd repository SHALL refuse with a message
that names the rule and the way out:

`--tier is openspec-only: odd mode derives no tier from the artifacts; drop the flag (the change's spec artifacts are graded instead)`

The OpenSpec modes SHALL keep their tiers unchanged: the guardian still prints
`premerge-guardian: OK (light|standard)` and `--tier` still asserts coherence and
blocks a contradiction.

#### Scenario: Odd verdict prints no tier

- **GIVEN** a project whose manifest resolves `mode = "odd"`
- **WHEN** `ai-specs gates premerge <slug> --root .` runs on a change with a plan and no delta
- **THEN** stdout is exactly `premerge-guardian: OK`
- **AND** the verdict line contains no tier word

#### Scenario: Odd mode refuses --tier

- **GIVEN** a project whose manifest resolves `mode = "odd"`
- **WHEN** `ai-specs gates premerge <slug> --tier light --root .` runs
- **THEN** the command exits with the usage failure
- **AND** stderr names `--tier` as openspec-only and states that odd mode derives no tier

#### Scenario: OpenSpec verdict keeps its tier

- **GIVEN** a project whose manifest resolves `mode = "openspec"`
- **WHEN** `ai-specs gates premerge <slug> --root .` runs on a change with a plan only
- **THEN** stdout still reads `premerge-guardian: OK (light)`
- **AND** `--tier standard` still blocks the contradiction

### Requirement: ODD mode refutes only spec artifacts

In ODD mode the guardian and the write gate SHALL grade only the spec artifacts
and the objective refutations, and SHALL NOT parse, validate, classify or
require the ODD plan at `odd/tasks/<change>.md`.

The refutations that SHALL apply are R-a (a canonical spec touched without a
delta), R-b (a declared high-risk path changed), R-c (an asset root changed
without `asset_sums`), the promotion parity of `odd/changes/<change>/specs`
against `odd/specs` — active and archived — and the archive rules. R3, R4 and R5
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

### Requirement: ODD change pairing without a plan requirement

Resolving which change a branch pairs in ODD mode SHALL never require a plan:
the change is resolved from an explicit name, or from the change folder the
branch names, or from the only active change under `odd/changes/`. A resolution
failure SHALL name the change tree and the ways to pair it, and SHALL NOT
instruct the user to write `odd/tasks/<change>.md`.

#### Scenario: Branch pairs an odd change folder

- **GIVEN** a branch named after an existing `odd/changes/<change>/` folder
- **WHEN** the change is resolved
- **THEN** the folder's change is used
- **AND** no plan file is consulted

#### Scenario: No odd change to pair

- **GIVEN** an odd repo with no active change folder and a branch that names none
- **WHEN** the change is resolved
- **THEN** the failure names `odd/changes` and the `--change` way to pair it
- **AND** the failure never asks for a plan file

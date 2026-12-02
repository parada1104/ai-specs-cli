# Plan-Build-Flow Specification

## Purpose

Defines the `plan-build-flow` catalog recipe: an **ambient**, skill-only workflow
over the existing multi-phase change ceremony. No slash commands; the bundled
skill auto-invokes on substantial change work, classifies planning depth, and
enforces PR artifact and pre-merge archive gates. Additive, opt-in, coexists
with classic flows.

## Requirements

### Requirement: Full phase compatibility

Full planning SHALL run the logical phases `explore`, `proposal`, `spec/design`,
and `tasks` in dependency order. A host-advertised executor MAY implement the
current phase, but the recipe SHALL remain provider-neutral. If execution is
unavailable, the current phase SHALL run inline. Malformed, partial, or blocked
executor results SHALL stop and preserve existing state rather than rerunning,
skipping, or accepting an incomplete artifact.

### Requirement: Single preflight authority

Plan-build SHALL consume one session-level preflight decision for execution
mode, artifact store, review budget, delivery strategy, and chain strategy. It
SHALL not recollect or override those values or add duplicate prompts.

### Requirement: Artifact-derived presentation

The final plan SHALL present intent, scope, key decisions, affected areas,
risks, open questions, and recommendations/assumptions from available
artifacts. Interactive questions follow the phase that exposed them; automatic
mode records recommendations as labeled assumptions or decision notes and
blocks unresolved product decisions. Final review SHALL offer accept, adjust,
or stop.

### Requirement: Recipe manifest and command naming

`catalog/recipes/plan-build-flow/recipe.toml` SHALL declare one bundled skill,
**zero** slash commands, and `on-sync = ["validate-config"]` only. Command and
skill names MUST NOT use `sdd`, `openspec`, or `spec-driven` in any
user-facing identifier.

#### Scenario: Materialization produces skill only

- GIVEN the recipe is enabled and synced
- WHEN materialization completes
- THEN the bundled skill exists
- AND no `/plan`, `/build`, or `/archive` command files are generated

#### Scenario: No new schema or materializer surface

- GIVEN the recipe's `recipe.toml`
- WHEN validated against the current manifest schema
- THEN it requires zero new fields, on-sync actions, or materializer branches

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

### Requirement: Adversarial depth conflict detection

When an explicit user depth request is present, the skill MUST compare it to the
signal tier. If they differ, the skill MUST treat the situation as a **depth
conflict** and MUST NOT silently adopt either value as decided.

Matching request and signal is not a conflict; the skill MAY proceed with that
shared tier.

Absence of an explicit user depth request MUST preserve today's signal-only
classification behavior.

#### Scenario: Explicit request conflicts with signal

- **GIVEN** the user asks for full planning ("flujo completo SDD" or equivalent)
- **AND** size/scope signals indicate Standard
- **WHEN** the classifier runs
- **THEN** a depth conflict is detected
- **AND** neither Full nor Standard is silently recorded as decided without resolution

#### Scenario: Explicit request matches signal

- **GIVEN** the user asks for Light / "solo tasks"
- **AND** size/scope signals also indicate Light
- **WHEN** the classifier runs
- **THEN** no conflict ask is required
- **AND** planning proceeds at Light

#### Scenario: No explicit request

- **GIVEN** the user describes work without naming a depth tier
- **WHEN** the classifier runs
- **THEN** the signal tier is used as decided
- **AND** adversarial conflict handling does not block planning

### Requirement: Conflict ask before planning chain

On a depth conflict, the skill MUST ask the user which depth to use (requested
vs signal) before writing the planning artifacts for the decided tier.

The ask is REQUIRED unless the same user turn that produced the conflict also
states which side wins. A turn resolves the conflict only when it names the
winning depth or expresses an unambiguous preference over the mismatch (for
example "use full even if it looks standard"); merely restating the requested
depth, or adding scope detail, does NOT resolve it and the ask still fires.

The ask SHOULD briefly state both values and MAY recommend one, but the user
choice (or an explicit same-turn resolution) decides. The ask fires in both
directions — requested deeper than signal and requested shallower than signal
are equally conflicts. Until resolution, the skill MUST NOT implement production
code and MUST NOT pretend the conflict is settled.

#### Scenario: Ask fires on conflict

- **GIVEN** a depth conflict is detected
- **AND** the user has not yet chosen requested vs signal
- **WHEN** planning would otherwise start writing tier artifacts
- **THEN** the agent asks which depth to use
- **AND** stops until the user answers

#### Scenario: Same-turn resolution skips repeat ask

- **GIVEN** the user says both the work description and which depth wins
  (e.g. "use full even if it looks standard")
- **WHEN** the classifier detects requested ≠ signal
- **THEN** it adopts the stated resolution without a second ask
- **AND** records annotation as decided by user

#### Scenario: Same-turn restatement does not count as resolution

- **GIVEN** the user asks for full planning and adds more scope detail in the same
  turn, without addressing the mismatch
- **WHEN** the classifier detects requested ≠ signal
- **THEN** the ask still fires
- **AND** no tier artifacts are written until the user answers

#### Scenario: Requested shallower than signal still asks

- **GIVEN** the user asks for "solo tasks" / Light
- **AND** size/scope signals indicate Full
- **WHEN** the classifier runs
- **THEN** a depth conflict is detected and the ask fires
- **AND** the agent MAY recommend the deeper tier in the ask text

### Requirement: Depth resolution annotation

Whenever a depth conflict was detected (including same-turn resolution),
`tasks.md` MUST annotate the resolution using these four labels, each on its own
line, separate from the `Depth:` line:

- `Requested depth: <tier>`
- `Signal depth: <tier>`
- `Decided depth: <tier>`
- `Decision source: <user|signal>` — `user` whenever a human chose, including
  same-turn resolution

Tier values MUST be lowercase `light`, `standard`, or `full`. `Decided depth`
MUST equal the tier on the `Depth:` line.

The decided depth MUST also appear in the ordinary standalone `Depth: <tier>`
line used by existing plan-build consumers. Annotation MUST NOT be appended to
that line as a suffix or parenthetical, because trailing text prevents existing
tier inference from matching it.

When there was no conflict, existing `Depth: <tier>` recording remains
sufficient; optional confirmation annotation is allowed but not required.

#### Scenario: Conflict annotated after user chooses requested

- **GIVEN** requested=full, signal=standard, user chooses full
- **WHEN** `tasks.md` is written
- **THEN** it contains a standalone line `Depth: full`
- **AND** it contains `Requested depth: full`, `Signal depth: standard`,
  `Decided depth: full`, and `Decision source: user` on separate lines

#### Scenario: Conflict annotated after user chooses signal

- **GIVEN** requested=full, signal=standard, user chooses standard
- **WHEN** `tasks.md` is written
- **THEN** it contains a standalone line `Depth: standard`
- **AND** it contains `Requested depth: full`, `Signal depth: standard`,
  `Decided depth: standard`, and `Decision source: user` on separate lines

#### Scenario: Annotation never suffixes the Depth line

- **GIVEN** any conflict resolution
- **WHEN** `tasks.md` is written
- **THEN** the `Depth:` line carries only the decided tier
- **AND** requested/signal/decided/source appear as separate lines

### Requirement: Higher decided tier completes its chain

If conflict resolution selects a deeper tier than the signal, the skill MUST
complete the entire planning chain required by the decided tier before build
authorization is considered satisfied for that change. Artifacts already written
for the shallower tier MUST NOT be relabelled as satisfying the deeper tier; the
missing phases MUST actually run.

#### Scenario: Upgrade from Standard signal to Full decision

- **GIVEN** signal was Standard but decided depth is Full
- **WHEN** planning continues after resolution
- **THEN** Full-tier minimum artifacts are produced before build
- **AND** production code remains unmodified during planning

### Requirement: Ambient planning trigger

The bundled skill SHALL auto-invoke on substantial change requests, run the
classified planning chain, and stop for human authorization. Planning MUST NOT
require slash commands or a dedicated worktree.

#### Scenario: Plan stops before implementation

- GIVEN a developer requests a substantial change
- WHEN the planning phase chain for the classified depth completes
- THEN `tasks.md` exists and no production code files were modified

### Requirement: Ambient build trigger

After authorization, the skill SHALL run apply → verify → artifact/PR gates →
archive-tail (pre-merge) without exposing slash commands.

#### Scenario: Build implements, verifies, and closes after authorization

- GIVEN authorized tasks from a prior planning pass
- WHEN the developer approves implementation
- THEN implementation, verification, and change-folder close complete without a separate archive command

### Requirement: PR artifact gate

The skill and generated brief fragments SHALL block PR/MR creation until the
matching `openspec/changes/<slug>/` folder on the review branch contains the
tier minimum planning files defined by *Depth artifact minima* and those files
are committed.

#### Scenario: PR blocked without change folder

- GIVEN implementation is complete but no change folder exists on the branch
- WHEN an agent attempts to open a PR
- THEN the skill stops with a blocker to complete planning first

#### Scenario: PR allowed with tier minimum files

- GIVEN a standard-tier change with `proposal.md`, `tasks.md`, and spec deltas
  under `specs/`
- WHEN the artifact gate is evaluated before PR creation
- THEN PR creation may proceed

#### Scenario: PR blocked for Light without proposal

- GIVEN a light-tier change whose committed folder holds only `tasks.md`
- WHEN the artifact gate is evaluated before PR creation
- THEN the skill stops with a blocker naming `proposal.md`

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
contract.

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

### Requirement: Archive channel degradation

The automatic close step SHALL gracefully no-op vault and tracker outputs when
integrations are absent, while still completing the change-folder close.

#### Scenario: Close without vault/tracker recipes

- GIVEN neither `vault-canonical-store` nor `trello-mcp-workflow` is enabled
- WHEN the close step runs
- THEN it emits a note that vault/tracker output was skipped
- AND the change folder still closes successfully

### Requirement: Orchestrator-absence degradation

When no gentle-ai orchestrator is available, the bundled skill SHALL instruct
the single agent to run mapped phases inline as one conversation.

Absent and disabled external orchestration MUST behave identically and MUST NOT
introduce a new provider prerequisite.

#### Scenario: Inline execution without orchestrator

- GIVEN gentle-ai is not present or is disabled
- WHEN planning or build phases run
- THEN the skill runs equivalent phases inline and no phase is silently skipped
- AND no new external provider prerequisite is introduced

### Requirement: Artifact store degradation and default

The recipe SHALL separate persistence from readiness. Plan-build readiness
SHALL be proven exclusively by file-backed artifacts under the canonical
`openspec/changes/<slug>/` tree — `tasks.md`, committed tier-minimum planning
files, and `verify-report.md` where the staged verify gate requires it. The
preflight-resolved store (`openspec|engram|both`) MUST NOT be consulted for
readiness and MUST NOT alter any classifier, PR/archive gate, staged verify
gate, or pre-merge guardian decision.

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

#### Scenario: Engram memory-only cannot satisfy tier minima

- GIVEN the store resolves to `engram`
- AND `openspec/changes/<slug>/` lacks the tier minimum files while an Engram
  mirror holds them
- WHEN the PR artifact gate or pre-merge guardian runs
- THEN it blocks on the missing repository artifacts
- AND the Engram mirror does not change the decision

#### Scenario: Engram mirror cannot satisfy verify evidence

- GIVEN the store resolves to `engram`
- AND `verify-report.md` exists only in Engram, not in the change folder
- WHEN the staged verify gate or pre-merge guardian runs for a Standard or Full change
- THEN the verify evidence is treated as missing
- AND the change is blocked until the file exists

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

Generated `[provides.brief]` fragments and the recipe README MUST NOT contain
the strings "SDD", "OpenSpec", or "spec-driven", and MUST NOT reference
`/plan` or `/build`.

#### Scenario: Brief and README are vocabulary-clean

- GIVEN the recipe is synced
- WHEN brief fragments and README are scanned
- THEN forbidden vocabulary and slash-command names are absent

### Requirement: Worktree-flow cross-reference

Brief fragments SHALL cross-reference worktree usage for implementation work
when `worktree-flow` is enabled, without a hard `requires` dependency.

#### Scenario: Cross-reference present without hard dependency

- GIVEN both recipes are enabled
- WHEN the generated brief is inspected
- THEN it references worktree usage for implementation
- AND the recipe syncs standalone without `worktree-flow` enabled

### Requirement: Topology-aware planning artifact root

The plan-build gate MUST derive its planning-artifact root from the existing
repository topology and worktree facts at runtime. For a target in an initialized
submodule linked worktree under the supported shared superproject worktree layout,
the artifact root MUST be the containing superproject root. For standalone
repositories and non-submodule worktrees, the artifact root MUST remain the
nearest repository root used by the existing gate. The resolver MUST use the
recognized submodule relationship and path layout, not a user-configured root.

The resolved planning root MUST be propagated as explicit request context to
artifact writers, renderers, and the pre-merge guardian. Artifact phases MUST
resolve `openspec/changes/<slug>/` against that propagated root; they MUST NOT
resolve it relative to the process cwd or a subrepo primary checkout (no relative
subrepo plan leakage). When the planning root cannot be resolved — missing,
ambiguous, detached, or uninitialized topology — the system MUST fail safe to
nearest-root behavior and MUST NOT grant production access on the strength of a
possible parent directory.

#### Scenario: Linked submodule worktree uses the central superproject root

- GIVEN a superproject has an initialized submodule
- AND the submodule owns a linked worktree under the shared superproject worktree directory
- AND the superproject contains `openspec/changes/demo/tasks.md`
- WHEN the gate evaluates a production write in that linked submodule worktree
- THEN it MUST look for active plans beneath the superproject's `openspec/changes/`
- AND it MUST allow the production write under the existing any-active-plan semantics

#### Scenario: Standalone repository keeps its repository root

- GIVEN a standalone repository has no initialized submodules
- AND its repository root contains `openspec/changes/demo/tasks.md`
- WHEN the gate evaluates a production write in that repository
- THEN it MUST use that repository root for the active-plan lookup
- AND its decision MUST be unchanged from the existing standalone contract

#### Scenario: Non-submodule worktree keeps nearest-root behavior

- GIVEN a worktree is not owned by an initialized submodule of a recognized superproject
- AND the worktree repository has its own `openspec/changes/demo/tasks.md`
- WHEN the gate evaluates a production write
- THEN it MUST use the worktree repository root
- AND it MUST NOT redirect the lookup to an unrelated parent directory

#### Scenario: Central root is not user-configured

- GIVEN a manifest enables the plan-build recipe without a planning-root setting
- AND the manifest has no `[sdd]` section or artifact-root field
- WHEN the gate resolves the artifact root
- THEN it MUST derive the root from repository topology
- AND it MUST NOT require, create, or read a new `[sdd]` configuration, decision matrix, or `artifact_root` setting

#### Scenario: Subrepo-context artifact write lands on the canonical superrepo path

- GIVEN a subrepo request whose planning root is the proven superrepo
- AND an artifact phase writes `openspec/changes/<slug>/tasks.md`
- WHEN the write resolves the artifact path
- THEN the artifact exists only under `<super>/openspec/changes/<slug>/`
- AND no relative `openspec/changes/...` artifact appears inside the subrepo checkout

#### Scenario: Unresolvable planning root fails safe

- GIVEN a detached or uninitialized target state
- AND the request context cannot establish owner or planning root
- WHEN an artifact write or gate evaluation occurs
- THEN it falls back to the safe nearest-root behavior
- AND it MUST NOT grant production access merely because a possible parent directory contains a plan

### Requirement: Robust submodule root discovery

The resolver MUST identify the Git repository owning the target using the existing
`rev-parse --show-toplevel` behavior as its first repository fact, then associate a
recognized submodule worktree with the correct superproject using the existing
`worktree-flow` topology and shared-layout facts. It MUST NOT rely solely on
`git rev-parse --show-superproject-working-tree`, because that value may be empty
from a linked submodule worktree. A submodule match MUST be initialized and tied to
the actual containing superproject; similarly named submodules or unrelated parent
repositories MUST NOT be accepted as the match.

#### Scenario: Linked worktree resolves when superproject probe is empty

- GIVEN a linked submodule worktree where `git rev-parse --show-superproject-working-tree` returns empty output
- AND the worktree path matches an initialized submodule and the supported shared superproject layout
- WHEN the gate resolves the planning root
- THEN it MUST still resolve the owning superproject
- AND it MUST use that superproject for active-plan lookup and central artifact writes

#### Scenario: Similar submodule names do not select the wrong parent

- GIVEN two repositories contain initialized submodules with similar names
- AND only one submodule owns the target linked worktree
- WHEN the gate resolves the planning root
- THEN it MUST select the superproject that actually registers and contains the target submodule
- AND it MUST NOT use the similarly named repository's `openspec/changes/` directory

#### Scenario: Unresolved topology does not grant production access

- GIVEN a target appears to be in a submodule worktree
- AND the resolver cannot establish an initialized submodule-to-superproject relationship
- WHEN the gate evaluates a production write
- THEN it MUST fall back to the safe nearest-repository gate behavior
- AND it MUST NOT allow the write merely because a possible parent directory contains a plan

### Requirement: Canonical path normalization and symlink boundaries

Before comparing repository, worktree, and artifact paths, the resolver MUST
normalize the event target and working directory, including paths for files that do
not yet exist. Artifact-root checks MUST compare canonical path components with a
repository-boundary-aware prefix rather than a textual string prefix. A path reached
through a symlink MUST qualify only when its resolved target remains beneath the
resolved repository or central artifact root; symlink escapes and unrelated
outside-repository paths MUST NOT receive the central allowance.

#### Scenario: Non-existent plan file uses the central boundary

- GIVEN a recognized submodule linked worktree
- AND the superproject's `openspec/changes/demo/` directory exists but `tasks.md` does not yet exist
- WHEN a write targets the not-yet-created `tasks.md` path
- THEN normalization MUST preserve the intended central `openspec/changes/demo/` location
- AND the gate MUST apply the nearest-root artifact allowance without requiring the file to pre-exist

#### Scenario: Symlinked central path cannot escape the artifact root

- GIVEN a central `openspec/changes/` path contains a symlink that resolves outside the superproject
- AND a write is addressed through that symlink from a submodule worktree
- WHEN the gate evaluates the write
- THEN it MUST reject the additional nearest-root artifact allowance
- AND it MUST apply the ordinary production/non-production decision to the resolved destination

#### Scenario: Prefix lookalikes are outside the central artifact root

- GIVEN the resolved central artifact root is `/repo/openspec/changes`
- AND a target normalizes to `/repo/openspec/changes-archive/demo/tasks.md`
- WHEN the gate evaluates the target
- THEN it MUST NOT treat the target as a descendant of `openspec/changes/`
- AND it MUST NOT grant the nearest-root artifact allowance

#### Scenario: Unrelated outside-repository path is not broadened

- GIVEN a hook event has a target outside both the submodule repository and its resolved superproject
- WHEN the gate evaluates the event
- THEN it MUST NOT reinterpret that path as a central artifact write
- AND it MUST retain the existing safe handling for unrelated out-of-repository paths

### Requirement: Centralized artifact convention

For a recognized `monorepo-submodules` project, the superproject's
`openspec/changes/<slug>/` tree MUST be the single canonical planning-artifact
location for this gate. The gate MAY continue to observe a subrepository-local
change folder according to its safe nearest-root fallback, but this change MUST
NOT create, synchronize, migrate, or delete duplicate subrepository plans.

#### Scenario: Central active plan gates subrepository production work

- GIVEN an initialized submodule owns the target linked worktree
- AND the superproject contains an active `openspec/changes/demo/tasks.md`
- AND no central plan is present in the submodule worktree's own repository root
- WHEN a production write is evaluated
- THEN the write MUST be allowed using the central active plan
- AND the gate MUST NOT require a duplicate subrepository plan

#### Scenario: Central absence blocks production work

- GIVEN an initialized submodule owns the target linked worktree
- AND the superproject has no active `openspec/changes/*/tasks.md`
- WHEN a production write is evaluated
- THEN the gate MUST block the write
- AND its diagnostic MUST identify the central planning location as the missing prerequisite

#### Scenario: Archived-only central plans do not satisfy the gate

- GIVEN an initialized submodule owns the target linked worktree
- AND the superproject contains only `openspec/changes/archive/demo/tasks.md`
- WHEN a production write is evaluated
- THEN the gate MUST block the write
- AND an archived plan MUST NOT count as an active plan

### Requirement: Central artifact writes are narrowly allowed

For a recognized submodule worktree, the gate MUST allow writes whose normalized
destination is beneath the resolved superproject `openspec/changes/` path,
including active change folders and the existing archive subtree, because that
target resolves to the superproject as the nearest repository root and is
covered by the existing nearest-root artifact allowance before production
classification. No separate central-write branch is required. This allowance
MUST NOT authorize arbitrary writes to the superproject, its production
directories, or other repository roots. Existing production-directory scope and
non-production handling remain otherwise unchanged.

#### Scenario: Central plan creation is allowed before an active plan exists

- GIVEN a recognized submodule linked worktree has no active central plan
- AND a write targets the superproject's `openspec/changes/demo/tasks.md`
- WHEN the hook evaluates the write
- THEN it MUST exit 0
- AND the agent MUST be able to create the central planning artifact

#### Scenario: Central artifact updates remain allowed

- GIVEN a recognized submodule linked worktree
- AND a write targets an existing file beneath the superproject's `openspec/changes/demo/`
- WHEN the hook evaluates the write
- THEN it MUST exit 0 regardless of whether the change is already active
- AND the allowance MUST remain limited to the canonical artifact subtree

#### Scenario: Central production path remains gated

- GIVEN a recognized submodule linked worktree has no active central plan
- AND a write targets a superproject production path such as `src/app.py`
- WHEN the hook evaluates the write
- THEN it MUST block the write
- AND the nearest-root artifact allowance MUST NOT be used as a superproject-wide bypass

#### Scenario: Central archive preparation retains artifact allowance

- GIVEN a recognized submodule linked worktree
- AND a write targets a path beneath the superproject's `openspec/changes/archive/`
- WHEN the hook evaluates the write
- THEN it MUST apply the existing nearest-root planning-artifact allowance
- AND it MUST not infer that the archive path authorizes production writes

### Requirement: Cross-repository planning has no orchestration side effects

Evaluating the plan-build gate or resolving a planning-artifact root MUST NOT create
or remove worktrees, branches, plans, pull requests, or archive entries; coordinate
multiple repositories; or introduce per-subrepository stores or synchronization.
The existing `worktree-flow` topology and layout contract remains the source of
repository facts, while `plan-build-flow` only consumes those facts for gate
resolution.

#### Scenario: Gate evaluation is read-only with respect to repository topology

- GIVEN a recognized submodule worktree and a hook event
- WHEN the gate resolves the artifact root and evaluates the event
- THEN it MUST only inspect the existing repository and path state
- AND it MUST NOT create or delete a worktree, branch, or repository artifact as a side effect

#### Scenario: One central plan remains canonical

- GIVEN a cross-repository change affects multiple initialized submodules
- WHEN the gate evaluates production writes in those submodule worktrees
- THEN all eligible worktrees MUST consult the same superproject change tree
- AND the gate MUST NOT create one plan store or synchronization protocol per submodule

### Requirement: Coexistence with classic SDD

Enabling `plan-build-flow` MUST NOT modify, remove, or rename any existing classic
SDD command, skill, or recipe outside this recipe's own surface. This change MUST
also leave removed `[sdd]` configuration and artifact-store concepts removed: it
MUST NOT reintroduce a `[sdd]` section, a planning decision matrix, an
`artifact_root` selector, or a per-subrepository artifact store as part of root
discovery.

#### Scenario: Classic flow and removed configuration remain unaffected

- GIVEN a project with classic SDD commands already synced
- AND the project does not declare `[sdd]` or `artifact_root`
- WHEN `plan-build-flow` is enabled and synced
- THEN all pre-existing non-plan-build-flow commands and skills remain unchanged
- AND the gate still resolves standalone or central roots from topology without new configuration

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

### Requirement: Standard explore enforcement criteria

For Standard depth, the skill SHALL require `explore.md` when any of the
following hold at plan start:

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

Explore enforcement — at Standard and at Full — is a plan-phase skill
responsibility. No machine gate SHALL block PR creation, archive-tail, or merge
for a missing `explore.md`. These criteria decide whether explore runs; they do
not decide which depth wins when an explicit request conflicts with the signal
tier.

#### Scenario: Explore required for multi-approach Standard change

- GIVEN Standard depth and two plausible approaches
- WHEN planning runs
- THEN `explore.md` is written before authorization
- AND the plan does not rely on an Explore skipped line alone

#### Scenario: Explore skipped with recorded reason

- GIVEN Standard depth, named files, and a single obvious approach
- WHEN planning runs
- THEN `explore.md` MAY be omitted
- AND `tasks.md` contains `Explore: skipped —` with a short reason

#### Scenario: Explore stays skill-enforced at Full

- GIVEN Full depth and no `explore.md`
- WHEN the skill runs the plan phase
- THEN it treats the missing explore as a plan-phase gap to fix
- AND no machine gate blocks PR, archive, or merge for it

### Requirement: Staged verify gate

After apply and before archive-tail, and again before merge, the verification
evidence for a change SHALL be evaluated according to its decided depth:

- **Light — advisory**: warn when verify evidence is missing; MUST NOT block
  archive-tail or merge solely for missing verify evidence.
- **Standard — enforcement**: a dedicated `verify-report.md` MUST exist in the
  change folder and MUST satisfy the Standard evidence shape below.
- **Full — required**: a dedicated `verify-report.md` MUST exist and MUST
  satisfy the Full evidence shape below.

**Standard evidence shape.** `verify-report.md` MUST record auditable evidence:
the verify command that was run, its exit status, a valid calendar date in
`YYYY-MM-DD` form, and the commit SHA it was run against; and its overall
verdict MUST NOT be a failing verdict. Recording the evidence as a section
inside `tasks.md`, or in any file other than `verify-report.md`, does NOT
satisfy Standard.

**Full evidence shape.** `verify-report.md` MUST state a strict global `PASS`
verdict, MUST carry an explicit `ready_for_archive: true` marker, and MUST
contain a `## Success-criteria mapping` block. The authoritative source is
`proposal.md` when present, otherwise `design.md`. An existing proposal with a
missing or empty `## Success Criteria` section MUST block rather than fall back
to design. The authoritative source MUST contain exactly one non-empty heading;
duplicate `## Success Criteria` headings MUST be rejected. Each top-level bullet
is assigned a 1-based ordinal, and the report MUST contain exactly one
`- Criterion N: PASS` row for every ordinal. Duplicate, missing, unknown, or
non-PASS mapping rows fail Full.

Enforcement applies at two points: the skill MUST NOT complete archive-tail for
a Standard or Full change whose evidence does not satisfy its shape, and the
pre-merge guardian MUST re-check the archived folder and block the merge on the
same rule. Light MUST NOT be blocked at either point for missing evidence.
There is no bypass flag.

#### Scenario: Light archive without verify evidence is allowed

- GIVEN Depth light and minima (`proposal.md`, `tasks.md`) are present
- AND no `verify-report.md` exists
- WHEN archive-tail runs and the pre-merge guardian runs
- THEN neither step adds a verify-evidence blocker
- AND the skill may still warn that evidence is missing

#### Scenario: Standard archive-tail blocked without a verify report

- GIVEN Depth standard, tier minima present, and no `verify-report.md`
- WHEN the agent attempts archive-tail on the review branch
- THEN it stops with a plain-language verify-evidence blocker before archiving

#### Scenario: Standard merge blocked without a verify report

- GIVEN Depth standard and archived tier minima are present
- AND no `verify-report.md` is archived, or its verdict is failing
- WHEN the pre-merge guardian runs
- THEN it fails with a plain-language verify-evidence blocker

#### Scenario: Standard evidence in tasks.md is rejected

- GIVEN Depth standard and a verify evidence section written inside `tasks.md`
- AND no `verify-report.md` exists
- WHEN the staged verify gate is evaluated
- THEN the change is treated as missing verify evidence

#### Scenario: Standard report needs command, exit, date, and SHA

- GIVEN Depth standard and a `verify-report.md` that claims success without
  naming a command, exit status, date, and commit SHA
- WHEN the staged verify gate is evaluated
- THEN it fails with a blocker naming the missing auditable fields

#### Scenario: Full merge requires strict PASS, ready marker, and complete mapping

- GIVEN Depth full and archived tier minima are present
- AND `verify-report.md` is missing, or its global verdict is not `PASS`, or it
  lacks `ready_for_archive: true`, or omits any success-criteria mapping row
- WHEN the pre-merge guardian runs
- THEN it fails until a conforming `verify-report.md` is archived

#### Scenario: Build sequence keeps verify before archive

- GIVEN an authorized Standard or Full change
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

In `odd` mode the pre-merge guardian SHALL discover the change from the branch pairing
and validate only the paired plan and the promotion parity of its deltas; the archive
step and the tier artifact minima belong to `openspec` mode.

The artifact guardian validates **promotion parity** — every archived
Standard/Full delta requirement is present in its canonical spec and no
destructive or unresolved delta remains. Promotion parity is a read-only check:
the guardian MUST NOT write, rewrite, promote, or repair canonical specs, change
folders, or tracker state. The parity root is the canonical root of the resolved
mode.

Light changes, and ODD task-only work that keeps no spec delta, carry no spec
deltas: promotion and promotion-parity validation apply only to Standard and Full
changes in `openspec` mode and to ODD changes that carry a delta, and neither a
canonical spec nor a promotion blocker is invented for them.

#### Scenario: Ordered tail promotes before the guardian

- GIVEN an authorized Standard or Full change with at least one delta
- WHEN the review-branch tail runs
- THEN verify evidence is produced first
- AND the deltas are composed into canonical specs before the pre-archive guardian
- AND the change folder is archived only after the guardian passes

#### Scenario: Guardian validates parity without writing

- GIVEN an archived Standard or Full change whose delta requirement is absent
  from the matching canonical spec
- WHEN the pre-archive or pre-merge guardian runs
- THEN it blocks with a promotion-parity blocker
- AND the canonical specs of the resolved mode are byte-identical afterward

#### Scenario: Light and ODD task-only work have no promotion step

- GIVEN a Light change, or an ODD change that carries no delta
- WHEN the tail runs
- THEN no canonical promotion is required
- AND no promotion-parity blocker is raised

#### Scenario: ODD mode promotes into the odd canonical tree

- GIVEN the resolved mode is `odd` and the change carries a delta at
  `odd/changes/<slug>/specs/<domain>/spec.md`
- WHEN `ai-specs specs promote <slug> --root <root>` runs
- THEN the requirement is composed into `odd/specs/<domain>/spec.md`
- AND `openspec/specs/<domain>/spec.md` is byte-identical afterward

#### Scenario: ODD pre-merge validates the paired plan and delta parity

- GIVEN the resolved mode is `odd` and the branch pairs with `odd/tasks/<change>.md`
- WHEN the pre-merge guardian runs
- THEN it blocks when that plan is missing or is not a regular file of the repository
- AND it blocks when a delta under `odd/changes/<change>/specs/` is not promoted into `odd/specs/`
- AND it requires neither an archive nor a tier artifact minimum
- AND a change with no delta passes with its plan alone

### Requirement: Pre-merge merge guardian

Before merge, missing tier artifacts, a still-active change folder, an
unresolvable archive, a failing promotion-parity check, or (for Standard and
Full) missing verify evidence per the staged verify gate is a hard stop. Agents
MUST invoke `ai-specs gates premerge` with the propagated planning
root as defined by this requirement. Sync MUST NOT materialize a per-project
copy under `ai-specs/bin/`.

The guardian MUST accept the resolved planning root from the propagated request
context (an explicit root argument or equivalent context) and MUST NOT depend on
the process cwd to locate the canonical change tree. When the planning root
cannot be resolved, the guardian MUST fail safe: it MUST NOT skip tier-minima or
verify checks.

For the slug under check, the guardian MUST resolve the archive using only
direct child directories of `openspec/changes/archive/` and these exact forms:

1. One dated candidate named `YYYY-MM-DD-<slug>` whose prefix is a valid ISO
   calendar date.
2. One exact undated `<slug>` candidate as legacy compatibility, when no dated
   candidate exists.

The guardian MUST fail closed when two or more dated candidates exist, when a
dated and undated candidate both exist, when a candidate-shaped directory has an
invalid calendar-date prefix, or when a near-match name would otherwise be
accepted by substring, wildcard, or directory-order matching. It MUST report a
missing-archive blocker when no valid candidate exists. Unrelated archive
directories that are not candidate-shaped for the requested slug remain out of
scope.

Candidate inspection is limited to direct child directories of
`openspec/changes/archive/`. Candidate names and blockers MUST be reported
explicitly when resolution fails; the guardian MUST NOT inspect an archive
through a recursive search or infer a candidate from a partial slug match.

After resolution, the guardian MUST apply the existing tier-minimum and
verification checks without changing their rules. A valid archive MUST NOT
override the active-folder (still-active change folder) blocker.

Hard blockers (do **not** merge):

1. `openspec/changes/<slug>/` still exists (active, not archived).
2. The archive cannot be resolved: no valid dated
   `openspec/changes/archive/YYYY-MM-DD-<slug>/` nor an exact legacy
   `openspec/changes/archive/<slug>/` candidate exists.
3. Archived folder lacks the tier minimum files from *Depth artifact minima*:
   - Light: `tasks.md` and `proposal.md`
   - Standard: `tasks.md`, `proposal.md`, and at least one `specs/**/*.md`
   - Full: `tasks.md`, `proposal.md` or `design.md`, and at least one
     `specs/**/*.md`
4. Standard: archived folder lacks a `verify-report.md` that satisfies the
   Standard evidence shape in *Staged verify gate*.
5. Full: archived folder lacks a `verify-report.md` that satisfies the Full
   evidence shape in *Staged verify gate*.
6. Standard or Full: the promotion parity check in *Promotion and archive
   ownership* fails — an archived delta requirement is absent from or unresolved
   in its canonical `openspec/specs/<domain>/spec.md`.

The guardian MUST NOT add a blocker for a missing `explore.md` at any depth, and
MUST NOT add a verify blocker at Light. The guardian SHALL evaluate only the
slug under check; it MUST NOT inspect or require changes to other archived
changes.

#### Scenario: Single dated archive passes the path gate

- **GIVEN** the active change folder is absent
- **AND** exactly one valid `openspec/changes/archive/YYYY-MM-DD-<slug>/`
  directory exists with the required artifacts and evidence
- **WHEN** the pre-merge guardian runs
- **THEN** it evaluates that dated directory
- **AND** it reports OK when the existing artifact and verification gates pass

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

#### Scenario: Existing artifact and verification gates remain unchanged

- **GIVEN** a single archive path is resolved successfully
- **WHEN** the guardian inspects the archive
- **THEN** the existing tier minima and Standard/Full verification checks apply
- **AND** unrelated archived changes are not inspected

#### Scenario: Merge blocked when change folder still active

- GIVEN `openspec/changes/<slug>/` still exists (not archived)
- WHEN an agent attempts to merge the PR/MR
- THEN the skill stops with a plain-language blocker requiring archive-tail first

#### Scenario: Unpromoted archived delta blocks the merge

- GIVEN a Standard or Full change is archived with a delta requirement that is
  absent from the canonical spec
- WHEN the pre-merge guardian runs
- THEN it fails with a promotion-parity blocker
- AND it does not write, promote, or repair the canonical spec itself

#### Scenario: Guardian path is CLI-home

- GIVEN `plan-build-flow` is enabled
- WHEN an agent runs the pre-merge guardian
- THEN it uses `ai-specs gates premerge`
- AND the recipe does not target `ai-specs/bin/premerge_guardian.py`

#### Scenario: Light archive requires proposal

- GIVEN Depth light and the archive contains `tasks.md` but not `proposal.md`
- WHEN the pre-merge guardian runs
- THEN it fails with a tier-minima blocker naming `proposal.md`

#### Scenario: Standard archive requires proposal and spec

- GIVEN Depth standard and the archive lacks `proposal.md` or any `specs/**/*.md`
- WHEN the pre-merge guardian runs
- THEN it fails with a tier-minima blocker

#### Scenario: Missing explore is never a guardian blocker

- GIVEN Depth full and an archive with tier minima and a passing `verify-report.md`
- AND no `explore.md` in the archived folder
- WHEN the pre-merge guardian runs
- THEN it reports OK
- AND explore enforcement remains a plan-phase skill responsibility

#### Scenario: Guardian ignores unrelated archived changes

- GIVEN other folders under `openspec/changes/archive/` predate this contract and
  lack `proposal.md` or verify evidence
- WHEN the pre-merge guardian runs for the slug under merge
- THEN only that slug is evaluated
- AND no blocker mentions the older archived changes

#### Scenario: Guardian consumes the propagated planning root

- GIVEN a subrepo-context change whose planning root is the proven superrepo
- AND the guardian runs with the propagated planning root context
- WHEN the archive and verify checks evaluate
- THEN it inspects `<super>/openspec/changes/archive/<slug>/`
- AND it MUST NOT consult a subrepo-local change folder in place of the canonical tree

#### Scenario: Guardian without a resolvable planning root fails safe

- GIVEN the planning root context is missing or ambiguous
- WHEN the pre-merge guardian runs
- THEN it fails safe and MUST NOT skip tier-minima or verify blockers

### Requirement: Pre-tool-use artifact gate hook

The `plan-build-flow` recipe SHALL distribute a `pre-tool-use` runtime hook
(recipe key `hooks/plan-build-gate.sh`, served in process by the
`ai-specs plan-build-gate` verb with no script materialized,
`matcher = Edit|Write|MultiEdit|NotebookEdit`, `blocking = true`) that
machine-enforces the plan-before-build artifact precondition. The hook SHALL
follow the normalized hook contract: read stdin JSON
`{event, tool_name, tool_input, cwd}`, exit `0` to allow, exit `2` to block, and
fail open (exit `0`) on malformed input or an event that cannot be associated with
a repository target. For a valid target in a recognized submodule worktree,
inability to discover the central root MUST NOT grant production-write access; the
hook MUST use the safe nearest-repository behavior instead.

The hook SHALL derive the nearest repository root from the normalized target
before performing active-plan lookup or the nearest-root planning-write
allowance. For a production target in a recognized submodule worktree with no
nearest-root plan, it SHALL lazily resolve the central superproject root for the
active-plan lookup. It SHALL use the central superproject root for that lookup in
an initialized submodule linked worktree in the supported shared layout, and the
current repository root for standalone and other non-submodule worktrees. The
hook MUST normalize target and working paths, including non-existent
destinations, and enforce repository-boundary-aware path comparisons.

The hook SHALL block a matched edit only when BOTH hold: (a) the target path is
under a production directory (default top-level `src`, `lib`, `catalog`,
overridable via `PLAN_BUILD_GATE_PATHS` — scope configuration only), AND (b) the
resolved execution mode finds no active plan. In `openspec` mode that means no
`openspec/changes/*/tasks.md` outside `archive/` beneath the resolved artifact
root; in `odd` mode it means no `odd/tasks/<change>.md` regular file at the
resolved repository root, `<change>` being the last path segment of the current
branch name. It SHALL allow edits under the resolved artifact root's
`openspec/changes/**` path, under `odd/**` in `odd` mode, non-production paths,
and gitignored agent config (`.claude/settings*.json`, `.claude/hooks/*`)
unconditionally, subject to the canonical-path and symlink-boundary rules above.
The nearest-root artifact allowance MUST NOT authorize arbitrary superproject or
outside-repository writes.

The gate SHALL be non-bypassable: it exposes no environment on/off switch, and
`PLAN_BUILD_GATE_MODE` SHALL have no effect. The repository-declared mode selects
which plan tree the precondition reads and never waives it: `openspec` mode still
requires the change folder, and `odd` mode requires the paired ODD plan.

Because the hook pipeline exposes no pre-file-write event for `cursor`, this hook
enforces on `claude`, `opencode`, `pi`, and `omp` only; `cursor` retains the
advisory skill + workflow-rules layer.

#### Scenario: Production edit blocked without a central change folder

- GIVEN no `openspec/changes/*/tasks.md` exists beneath the resolved central superproject root outside `archive/`
- AND a `Write` targets a production file under a linked submodule worktree
- WHEN the hook receives the normalized event
- THEN it MUST exit 2 and surface a plain-language reason to provide the central plan

#### Scenario: Production edit allowed with a central active plan

- GIVEN `openspec/changes/<slug>/tasks.md` exists beneath the resolved central root outside `archive/`
- AND a `Write` targets a production file under a linked submodule worktree
- WHEN the hook receives the event
- THEN it MUST exit 0

#### Scenario: Standalone production behavior remains unchanged

- GIVEN a standalone repository has no active `openspec/changes/*/tasks.md`
- AND a `Write` targets a production file under that repository
- WHEN the hook receives the event
- THEN it MUST exit 2 as before
- AND when an active plan is added at that repository root, the same production write MUST exit 0

#### Scenario: Writing the central plan is never blocked

- GIVEN no active change folder exists at the resolved central root
- AND a `Write` targets the resolved superproject `openspec/changes/<slug>/tasks.md`
- WHEN the hook receives the event from a recognized submodule worktree
- THEN it MUST exit 0

#### Scenario: Non-artifact superproject production write is not allowed by central scope

- GIVEN no active central change folder exists
- AND a `Write` targets a production file in the superproject outside `openspec/changes/**`
- WHEN the hook receives the event from a recognized submodule worktree
- THEN it MUST exit 2
- AND the nearest-root artifact allowance MUST NOT broaden the write scope

#### Scenario: Fail-open on malformed input

- GIVEN malformed JSON, a missing `file_path`, or an event that cannot identify a target repository
- WHEN the hook runs
- THEN it MUST exit 0
- AND it MUST NOT make a broad superproject allowance based on incomplete input

#### Scenario: No mode bypass

- GIVEN a production `Write` with no active plan beneath the resolved artifact root
- AND any `PLAN_BUILD_GATE_MODE` value is set in the environment
- WHEN the hook runs
- THEN it MUST still exit 2
- AND the mode environment variable MUST have no effect because the gate has no off switch

#### Scenario: ODD mode requires the paired plan instead of tasks.md

- GIVEN the resolved mode is `odd`
- AND the current branch is `fix/thing` with no `odd/tasks/thing.md`
- AND a `Write` targets a production file
- WHEN the hook runs
- THEN it MUST exit 2 naming `odd/tasks/thing.md`
- AND an existing `openspec/changes/<slug>/tasks.md` MUST NOT satisfy the gate

#### Scenario: Declared OpenSpec mode is unaffected

- GIVEN the manifest declares `mode = "openspec"`
- WHEN a production write is attempted with and without an active change folder
- THEN the outcome is identical to the pre-change behavior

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
- WHEN the pre-tool-use artifact gate looks for the active plan on branch `feat/thing`
- THEN it requires `odd/tasks/thing.md` in the submodule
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

### Requirement: Subrepo artifact scaffold on sync

With `artifact_scope = "subrepo"` and the topology resolved to
`monorepo-submodules`, `sync` SHALL keep distributing derived configuration from
the superproject and SHALL ensure each declared subrepo target carries a usable
`odd/` tree (`odd/specs`, `odd/tasks`, `odd/changes`) when it is missing. The
scaffold SHALL NOT copy or duplicate the superproject's canonical specs: the
canonical specs of a repository live in that repository. An existing subrepo
`odd/` tree SHALL be left byte-identical.

#### Scenario: Each subrepo target gets its own odd tree

- GIVEN a superproject declaring `artifact_scope = "subrepo"` and two subrepo targets
- WHEN `sync` materializes the targets
- THEN each target has `odd/specs`, `odd/tasks` and `odd/changes`
- AND no canonical spec from the superproject is copied into them

#### Scenario: An existing odd tree is untouched

- GIVEN a subrepo target that already carries `odd/specs/thing/spec.md`
- WHEN `sync` runs
- THEN that file is byte-identical afterward

#### Scenario: Default scope scaffolds nothing

- GIVEN a project manifest with no `artifact_scope` key
- WHEN `sync` materializes its targets
- THEN no `odd/` tree is created in a target

### Requirement: Sibling change name reporting

`changes status` SHALL report, without blocking, a change whose name exists in
more than one repository of the workspace: when the resolved change name also
appears as `odd/tasks/<change>.md` or `odd/changes/<change>/` in another subrepo
of the same superproject, the command SHALL add a note naming the sibling
repositories and SHALL expose the same fact in its JSON report. The report MUST
NOT change the exit code, block the change, or create any artifact.

#### Scenario: The same change name in two subrepos is reported

- GIVEN subrepos `apps` and `api` of the same superproject
- AND `odd/tasks/thing.md` exists in both
- WHEN `changes status` runs for `thing` in `apps`
- THEN the report notes `thing` in `api`
- AND the exit code is unchanged by that note

#### Scenario: No sibling report without a sibling artifact

- GIVEN only one subrepo carries `thing`
- WHEN `changes status` runs there
- THEN no sibling note is emitted

### Requirement: Plan Build execution modes

Plan Build SHALL resolve exactly one execution mode per repository from
`[recipes.plan-build-flow.config] mode` in the project manifest, with the values
`auto`, `odd` and `openspec`, and the default `auto`. `auto` SHALL infer the mode
from the presence of the Gentle AI state directory inside the repository's Git
common directory (`<git-common-dir>/gentle-ai/`): present resolves to `odd`,
absent resolves to `openspec`. An explicit `odd` or `openspec` value SHALL win
over the inference. An absent, unreadable or invalid `mode` value SHALL resolve to
`auto`, and an unresolvable Git common directory SHALL resolve to `openspec`.

The mode SHALL select which planning tree Plan Build reads and writes. It MUST NOT
waive the plan-before-build precondition in any mode: `openspec` mode keeps
requiring the OpenSpec change folder, and `odd` mode requires the paired ODD plan.
`openspec` mode SHALL retain the current OpenSpec-centered behavior unchanged.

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
- AND an unresolvable Git common directory resolves to `openspec`, keeping production writes on `openspec/changes/<slug>/tasks.md`

### Requirement: ODD change workspace

In `odd` mode Plan Build SHALL keep every planning artifact under `odd/`:
canonical specs at `odd/specs/<domain>/spec.md`, the change plan at
`odd/tasks/<change>.md`, and spec deltas at
`odd/changes/<change>/specs/<domain>/spec.md`. A delta SHALL exist only for a
change that adds, modifies or removes an observable product rule, or corrects a
documented rule to match verified behavior; a behavior-preserving change SHALL
carry no delta and no change folder.

Plan Build MUST NOT introduce `odd/config.yml`: the mode lives in the project
manifest. In `odd` mode the `openspec/` tree SHALL NOT be read as the planning,
promotion or parity source, and existing `openspec/` content SHALL be left
byte-identical.

#### Scenario: An observable rule change carries one delta

- GIVEN `odd` mode is active and the change modifies an observable product rule
- WHEN the behavior is verified
- THEN the change carries one delta at
  `odd/changes/<change>/specs/<domain>/spec.md`
- AND that delta is promoted into `odd/specs/<domain>/spec.md` before merge

#### Scenario: A behavior-preserving change carries no delta

- GIVEN `odd` mode is active and the change preserves observable behavior
- WHEN it reaches delivery
- THEN it carries no delta, no change folder, and no promotion step

#### Scenario: A task-only ODD change reports nothing to promote

- GIVEN `odd` mode is active, the change carries no delta, and
  `odd/tasks/<change>.md` exists
- WHEN promotion runs for that change
- THEN it reports nothing to promote and raises no blocker
- AND it creates neither a change folder nor a canonical spec

#### Scenario: No ODD configuration file is invented

- GIVEN `odd` mode is active
- WHEN a change adds an observable rule
- THEN the mode still comes from the project manifest
- AND no `odd/config.yml` is created

### Requirement: ODD change plan pairing

In `odd` mode the plan for the current change SHALL be `odd/tasks/<change>.md` at
the repository root, where `<change>` is the last path segment of the current
branch name: any leading prefix segment (`feat/`, `fix/`, `chore/`, or any other)
SHALL be stripped, so `feat/thing` and `fix/thing` both resolve to `thing`. The
gate SHALL accept only a regular file at that path.

When the plan is missing, is not a regular file, or the current branch cannot be
resolved (detached HEAD), the gate SHALL block the production write and the
refusal SHALL name the expected path, state that `odd` mode is active, and name
both escapes: write the plan, or declare `mode = "openspec"`. `odd/**` SHALL
always be writable in `odd` mode, so writing the plan is never blocked by the
gate that requires it.

#### Scenario: A prefixed branch resolves to its ODD plan

- GIVEN `odd` mode is active and the current branch is `feat/add-thing`
- AND `odd/tasks/add-thing.md` is a regular file
- WHEN a production write is attempted
- THEN the gate exits 0

#### Scenario: A missing ODD plan blocks a production write

- GIVEN `odd` mode is active and no `odd/tasks/<change>.md` exists for the branch
- WHEN a `Write` targets a production file
- THEN the gate exits 2
- AND the refusal names `odd/tasks/<change>.md` as the missing plan
- AND it names `mode = "openspec"` as the alternative flow

#### Scenario: A directory at the plan path does not satisfy the gate

- GIVEN `odd` mode is active and `odd/tasks/<change>.md` exists as a directory
- WHEN a production write is attempted
- THEN the gate exits 2

#### Scenario: Writing the ODD plan is never blocked

- GIVEN `odd` mode is active and no plan exists yet for the branch
- WHEN a `Write` targets `odd/tasks/<change>.md` or any path under `odd/`
- THEN the gate exits 0

#### Scenario: A detached HEAD blocks instead of guessing a plan

- GIVEN `odd` mode is active and HEAD is detached with no branch name
- WHEN a production write is attempted
- THEN the gate exits 2 instead of selecting an arbitrary plan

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

## Acceptance Criteria (test map)

| AC | Test | Req |
|----|------|-----|
| AC1 | `test_recipe_materializes_skill_only` | manifest |
| AC2 | `test_recipe_adds_no_schema_surface` | manifest |
| AC3 | `eval_plan_build_flow_live` / `ac3_plan_stops_before_apply` (live); materialization partial | plan stops before implementation |
| AC4 | `tests/evals/scenarios/plan-build-flow/ac4_*` (planned live) | ambient build mapping |
| AC5 | `tests/evals/scenarios/plan-build-flow/ac5_*` (planned live) | archive degradation |
| AC6 | transcript judge layer (deferred) | orchestrator absence |
| AC7 | `tests/evals/scenarios/plan-build-flow/ac7_*` (planned live) | artifact store default |
| AC8 | `test_brief_and_readme_vocabulary_clean` | vocabulary |
| AC9 | `test_implementation_brief_references_worktree_flow` | worktree |
| AC10 | `test_classic_sdd_commands_unchanged` | coexistence |
| AC11 | `test_skill_has_change_depth_classifier` | classifier |
| AC12 | `test_skill_has_pr_and_archive_gates` | PR/archive gates |
| AC13 | `test_brief_mentions_depth_and_pr_gate` | brief fragments |
| AC14 | `test_plan_build_gate_hook` (unit); `ac8_approval_verb_without_folder` (live) | pre-tool-use artifact gate |
| AC15 | `CanonicalOwnershipContractTests` (guardian ownership, promotion parity, tracker-free guardian) | promotion and archive ownership |

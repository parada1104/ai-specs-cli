# Delta for tracker-ledger

## MODIFIED Requirements

### Requirement: Human adjudication of conflicts and new primary after branch reuse

The ledger MUST reconcile four evidence sides — local ledger state, remote provider evidence,
code/change artifact state, and Git/PR evidence — while this slice produces only the local side (T10):
the markdown `## Tracker` text is not an evidence producer, because the change-to-item link is the ledger
row an explicit `ai-specs changes tracker --link` write records and no document may contest it. The
`remote`, `code`, and `git` sides remain accepted by the model as unavailable (an empty side) and have no
producer yet. Any disagreement between produced sides MUST produce a recorded conflict with no default
winner: the host MUST present the
conflicting evidence to a human at the terminal, and the human decision MUST be persisted in the ledger
as an append-only decision (kind `adjudicate`, with a choice among the sides or exemption) alongside a
conflict snapshot on the item. The ledger MUST never pick a winning side on its own.

When a branch is reused after its item was closed, the ledger MUST NOT reopen or re-create the item by
heuristic at any grade; a new primary item MUST be opened only through an explicit `open` write and MUST
remain distinct from the closed item. Two open items for one identity MUST be treated as a conflict
requiring human adjudication, never as a silent pick.

#### Scenario: Disagreement presents evidence and persists the human choice

- GIVEN a bound ledger with two open items for one identity
- WHEN a checkpoint grades the work
- THEN the verdict records the conflict, the host presents the produced evidence sides (`local` is
  unavailable while two rows are open, and `remote`, `code`, and `git` stay unavailable), and only after
  the human answers is the decision appended to the ledger; the next grade for
  the same input reflects the persisted decision

#### Scenario: Branch reuse after closed work opens a new item only by explicit write

- GIVEN an identity whose primary item is closed and new work begins on the same branch under a new
  change identity
- WHEN an explicit `open` write is issued for the new identity
- THEN a new open primary item is opened for the new identity and the closed item remains closed in the
  store

#### Scenario: Two open items are a conflict, not a pick

- GIVEN the store contains two open items for the same identity
- WHEN the ledger grades a checkpoint
- THEN the verdict is a conflict requiring human adjudication and no item is selected as primary without
  a persisted human decision

#### Scenario: Closed work is not reopened by grade

- GIVEN an identity whose primary item is closed and new work beginning on the same branch
- WHEN checkpoints grade without any write
- THEN no grade reopens or creates an item; a new primary appears only after an explicit `open` write

### Requirement: Executable five-checkpoint lifecycle verdicts

The ledger MUST produce executable verdicts — computed by the same Go
predicate for every host — at exactly five checkpoints: `work-start`,
`apply-start`, `pr-review`, `pre-merge`, and `archive-close`. Work-start MUST
fire before the SDD/OpenSpec proposal phase when that is in play, and before
the first non-read-only production write otherwise; no checkpoint MAY require
a change folder to exist. Path-based hosts MUST never block `openspec/**`
writes. The verdict command MUST exit `0` for `allow`, `ask`, `dormant`, and
reported `unevaluable` outcomes, and exit `2` only when the host must stop (a
`block` decision or a failed decision persist). The verdict output MUST be
machine-readable JSON carrying at minimum the capability, activation state,
checkpoint, mode, decision (`allow` | `block` | `ask` | `dormant` |
`unevaluable`), reason, identity, primary item, conflict, and doctor finding.
The same fixture input MUST yield the same verdict at every host that reaches
the predicate.

#### Scenario: All five checkpoints reach one predicate

- GIVEN a pinned fixture input (identity, evidence, mode, checkpoint)
- WHEN each checkpoint host invokes the ledger (`work-start` via the
  plan-build gate, `apply-start`/`pr-review` via the tracker gate in hook mode,
  `pre-merge` via that same tracker gate in direct host mode
  `--root <root> --checkpoint pre-merge`, and `archive-close` via the verified
  worktree cleanup at the merge boundary)
- THEN every host observes the same decision, conflict, and exit code for that
  input
- AND a checkpoint is requested only from its own host: the tracker gate's direct
  mode grades `pre-merge` alone and refuses the retired `archive-close` alias
  with a usage error naming `ai-specs worktree-cleanup`, which records that
  checkpoint after the merge

#### Scenario: Work-start without a change folder

- GIVEN no change folder exists and the first non-read-only production write
  is attempted
- WHEN the work-start checkpoint grades the write
- THEN the ledger returns a verdict and the host behavior follows the mode;
  the absence of a change folder alone does not skip or fail the checkpoint

#### Scenario: openspec writes are never blocked

- GIVEN the ledger is active in `always` mode with no primary item
- WHEN a host observes a write under `openspec/**`
- THEN the write is not blocked by the ledger

### Requirement: VCS-boundary archive-close writer

The lifecycle MUST close automatically at the VCS merge boundary without coupling to SDD, ODD, OpenSpec, or
any agent. A managed `post-merge` trigger MUST invoke the verified worktree cleanup, which closes the
matching item **before** any destructive removal. Cleanup matches the open primary by the repository's Git
common dir and the candidate branch, ignoring any stored change slug, and records the `archive-close`
checkpoint. A missing or already-closed matching item is an idempotent no-op, and a collision of two open
rows for the pair fails closed rather than guessing (D17). No separate host grades the same checkpoint:
the tracker gate's direct mode refuses `--checkpoint archive-close` (and `--stage pre-archive`) with a
usage error that names the verified worktree cleanup, so closure is recorded once, at the merge boundary.

The close MUST be reached only from the merge boundary, and it MUST NOT invent or reopen a row: a branch
whose merge is not proven is preserved. The `post-merge` hook MUST be fail-open for the sealed merge
outcome (it reports failures to stderr and exits `0`), while the destructive cleanup it triggers MUST fail
closed: when the ledger close cannot be persisted, the candidate worktree/branch is preserved rather than
removed, so no work is destroyed without its lifecycle record.

#### Scenario: Post-merge closes the matching item before removal

- GIVEN a merged, clean worktree whose branch has one open ledger item carrying a change slug
- WHEN the managed `post-merge` trigger runs the verified cleanup
- THEN the matching item is closed with an `archive-close` decision before the worktree is removed, and the
  close matched on the branch despite the stored slug

#### Scenario: Post-merge close is idempotent and never reopens

- GIVEN the matching item for a merged branch is already closed
- WHEN the `post-merge` trigger runs cleanup again
- THEN no row is created, rewritten, or reopened, and cleanup reports a successful no-op

#### Scenario: Failed close preserves the candidate (fail closed)

- GIVEN cleanup has proven a worktree merged but the ledger store write fails
- WHEN cleanup runs
- THEN the candidate worktree and branch are preserved and reported as failed, no destructive action is
  taken, and the merge outcome observed by Git is unchanged

#### Scenario: Hook absence is reported instead of re-hosted

- GIVEN a project with no managed `post-merge` hook installed
- WHEN the merge boundary passes
- THEN nothing grades the `archive-close` checkpoint on its own, `ai-specs worktree-cleanup` remains the
  command that records it, and nothing infers a close from an OpenSpec archive

### Requirement: Witness-derived provider configuration lookup

The ledger mode / gate mode configuration lookup MUST resolve the bound recipe id from the durable
binding witness (`Binding.RecipeID`) at every host layer — the plan-build work-start gate, the tracker gate (including its direct `--root <root> --checkpoint pre-merge` host mode), and doctor. Reading the witness is acquisition, not grading. When the
witness is missing or unreadable, the lookup MUST fall back to the legacy literal so behavior is
identical to today. No host MAY resolve its config section from a hardcoded provider or recipe literal:
the one literal MUST live in the bridge's fallback, and each host MUST read
`recipes.<witness recipe id>.config`. The witness → recipe id → provider-config seam is the only
provider extension point; no provider-specific behavior enters ledger core.

#### Scenario: Witness recipe id drives mode lookup

- GIVEN a witness bound to a non-legacy fixture recipe id with its own ledger mode config
- WHEN a host resolves the effective ledger mode
- THEN the mode is read from that recipe's config, not from the legacy literal

#### Scenario: Missing witness falls back identically

- GIVEN the witness is missing or unreadable
- WHEN a host resolves the effective ledger mode
- THEN the legacy fallback is used and the effective behavior is unchanged from today

### Requirement: Plan Build-independent tracker checkpoint hosts

The five checkpoints MUST keep their tracker-domain hosts: `work-start` → plan-build-flow gate;
`apply-start` and `pr-review` → tracker card gate; `pre-merge` → that same tracker card gate in direct
host mode (`--root <root> --checkpoint pre-merge`); `archive-close` → the verified worktree cleanup at
the merge boundary. The tracker gate's direct host mode grades `pre-merge` only: `--checkpoint
archive-close` and `--stage pre-archive` are usage errors that name `ai-specs worktree-cleanup`, so one
checkpoint is never graded at two hosts. The `pre-merge` and
`archive-close` checkpoints MUST be executable with no `openspec/` tree, and tracker item closure MUST
stay independent of OpenSpec archive: archive state MUST NOT select, infer, or substitute for a tracker
checkpoint, and the Plan Build artifact guardian MUST NOT host, grade, or write tracker state. Plan Build
owns its own verify → promotion → read-only guardian → archive tail; the tracker gate direct
checkpoint host owns only tracker lifecycle grading. Where `work-start`'s host is not enabled (a tracker-bound project without
plan-build-flow), that limitation MUST be visible through the doctor check or documentation while the
other four checkpoints keep grading.

#### Scenario: Unhosted work-start is visible

- GIVEN a tracker-bound project without plan-build-flow enabled
- WHEN doctor runs
- THEN the unhosted `work-start` checkpoint is reported or documented as a limitation, and the other
  four checkpoints still grade

#### Scenario: Tracker closure without an OpenSpec archive

- GIVEN a tracker-bound change with no `openspec/` tree
- WHEN the verified worktree cleanup records `archive-close` at the merge boundary
- THEN the checkpoint reaches the same Go predicate and returns a verdict
- AND no OpenSpec archive is required, read, or inferred
- AND asking the tracker gate's direct host mode for `archive-close` is refused with the replacement named

#### Scenario: The artifact guardian never hosts a tracker checkpoint

- GIVEN the Plan Build artifact guardian evaluates a change
- WHEN it reports its verdict
- THEN no tracker checkpoint is graded by it
- AND tracker state is never written by it

## REMOVED Requirements

### Requirement: Local, code, and Git evidence with remote deferred

## ADDED Requirements

### Requirement: Local evidence with every other side unavailable

The ledger MUST retain the four-side evidence model while this slice produces only the local side (T10).
`local` = the ledger store snapshot. A grade MUST NOT read a change's markdown: `code`, `git`, and
`remote` stay in the payload as unavailable (an empty side means that), because the change-to-item link is
the ledger row an explicit `ai-specs changes tracker --link` write records. The read-only
`ai-specs tracker evidence` verb keeps its acquisition behaviour for a caller that asks for it, and no
host feeds what it returns into a grade. The `remote` side MUST have no producer in this slice — no
tracker MCP read — and the deliberate gap MUST be stated in the docs. Evidence handling MUST keep
working from a cold CLI install with no project cache.

#### Scenario: A recorded link is not contestable by a document

- GIVEN an open item recorded by `ai-specs changes tracker --link` and a plan whose `## Tracker` section
  names a different card
- WHEN the apply-start and pre-merge hosts grade
- THEN the recorded item satisfies the checkpoint, the `code` side stays unavailable, and no conflict is
  invented from the document

#### Scenario: Two open rows are the disagreement a host can show

- GIVEN one identity with two open items
- WHEN a checkpoint grades in `ask` mode
- THEN the verdict is a conflict with every side unavailable, the six decisions are offered, and the
  recommendation is `continue` because no side names a value

#### Scenario: Evidence acquisition is offline

- GIVEN a hermetic environment with no network, MCP, or `gh`
- WHEN `ai-specs tracker evidence` runs for a change
- THEN the acquisition completes without any external call

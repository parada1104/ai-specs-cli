## MODIFIED Requirements

### Requirement: Worktree Ledger Port

Cleanup classification MUST be produced by a pure domain port of the autonomous
Go ledger core (`ledger.EvaluateWorktree`), not by an ad-hoc merge check inside
the cleanup actuator. The port MUST evaluate a normalized, provider-neutral
observation and MUST be deterministic: identical observations yield identical
outcomes, with no clock, filesystem, subprocess, network, or provider
dependency. Git-fact and provider-evidence acquisition MUST stay in the cleanup
actuator, which feeds the normalized observation to the port; the port MUST NOT
acquire anything itself. The port MUST NOT reuse the Tracker port's binding
witness, store, or checkpoints, and it MUST return only its own outcome
vocabulary (`detached`, `dirty`, `no commits of its own`, `merged`, `unmerged`).

Evaluation precedence MUST be detached, then dirty, then merge proof. A detached
or dirty candidate MUST be preserved before any merge check is attempted.
Detached MUST outrank dirty. A merge MUST require a positive proof: a local proof
from the existing ancestry-first, patch-id, or tree-equivalence decision points,
or a provider merge commit that acquisition proved reachable from one of the
already-resolved base candidates. Missing, malformed, unmerged, or out-of-base
evidence MUST preserve the candidate as `unmerged`.

A merge proof alone MUST NOT make a candidate removable: a branch that was just created
from its base is contained in it without having done any work. Acquisition MUST also
prove that the branch's current tip was written by an operation that creates commits on
that branch (commit, merge commit, cherry-pick, revert, am, or a rebase that kept commits), read from
the branch's own reflog, and, for a linked worktree, that its HEAD reached that tip through
work done inside it (a checkout or a reset does not count), so reusing a merged branch name
is not work. Without that record, including when it is missing or expired,
the port MUST answer `no commits of its own` and the candidate MUST be preserved.

The optional provider evidence seam MUST be read-only acquisition: `gh pr list
--head <branch> --state all --json headRefOid,mergeCommit` MAY run only after the
local proofs are inconclusive, with the owning repository pinned as the command
directory. Every pull request reported for the branch MUST be scanned, and a merge
commit MUST be accepted only from a pull request whose reported `headRefOid` equals
the candidate's current tip; a missing or different head discards that record. Every
accepted merge commit MUST be checked against every resolved base candidate, and the
seam MUST NOT fetch, resolve an extra base candidate, or mutate the provider. It MUST
fail closed: a missing, failing, or malformed `gh` yields no evidence and the
candidate is preserved. Cleanup MUST remain the single Go actuator and MUST keep
owning every destructive safety check (protected branches, worktree-held branches,
remote-deletion ordering, and ledger-close-before-removal); the port performs no
mutation. All existing output strings (`would remove <name>`, `skipped <name>
(detached|dirty|unmerged)`, `removed <name>`, `failed <name> …`) MUST remain
unchanged; `skipped <name> (no commits of its own)` joins them.

#### Scenario: Normalized evaluator is deterministic and pure

- GIVEN a normalized Worktree observation
- WHEN the port evaluates it twice
- THEN both evaluations return the identical outcome
- AND the port performs no git, filesystem, network, or provider access

#### Scenario: Detached and dirty precede merge proof

- GIVEN a candidate that is detached and dirty while a merge proof is also present
- WHEN the port evaluates it
- THEN the outcome is `detached`
- AND a dirty but attached candidate carrying a merge proof yields `dirty`
- AND the candidate is preserved in both cases

#### Scenario: Local proof or read-only PR merge-commit evidence merges

- GIVEN a clean attached candidate whose branch work is proven locally
- WHEN the port evaluates it
- THEN the outcome is `merged`
- AND a candidate that fails every local proof but whose provider merge commit
  is proven reachable from a resolved base candidate also yields `merged`

#### Scenario: Every resolved base candidate is checked

- GIVEN several resolved base candidates and a provider merge commit reachable
  from one of them
- WHEN acquisition checks the evidence
- THEN the commit is accepted
- AND a commit reachable from none of them is not

#### Scenario: Merge commit is bound to the candidate tip

- GIVEN a pull request for the branch whose `headRefOid` differs from the candidate's current tip
- WHEN acquisition reads the provider evidence
- THEN its merge commit is discarded and the candidate is preserved as `unmerged`

#### Scenario: Missing or out-of-base evidence preserves

- GIVEN a clean attached candidate with no local proof and missing, malformed,
  or out-of-base provider evidence
- WHEN the port evaluates it
- THEN the outcome is `unmerged` and the worktree and branch are preserved

#### Scenario: A new worktree without commits is preserved

- GIVEN a clean linked worktree whose branch was created from the base and has no commit of its own
- WHEN the base advances and cleanup runs
- THEN it MUST report `skipped <name> (no commits of its own)`
- AND the worktree, its ignored files and its branch MUST survive

### Requirement: Stale-branch sweep and final base sync

Cleanup SHALL delete only branches whose linked worktree is, or was until a cleanup
removed it, under `worktrees_dir`. A worktree with another linked worktree inside, of the
same repository or of a submodule, MUST be preserved and reported `skipped <name> (contains the
worktree <path>)`, and one whose submodule owns linked worktrees MUST count as `dirty`. Before it removes a worktree it MUST record the branch
and its tip as a pending cleanup in the clone's own git configuration, and it MUST
preserve everything when that record cannot be written. The record names the branch, so a
renamed or copied branch does not inherit it.

After the linked worktree candidates of a pass are handled, cleanup SHALL reconcile the
local branches that have no worktree in the same pass, other than the base and the
protected ones. A merged branch with a pending-cleanup record equal to its current tip MUST
be finished like a linked candidate and reported `removed <branch>`. Any other merged
branch MUST be preserved locally and on the remote, and named in one line, `kept merged
branches without a worktree under <worktrees_dir>: <branches>`; its ledger item is still closed. An unmerged
branch MUST be reported `skipped <branch> (<reason>)`. Local deletion SHALL refuse a branch
whose tip is no longer the one that was proven, and SHALL try `git branch -d` and fall back
to `git branch -D` for a merged branch.

Only when every pass has completed without a failure, and the run is not a dry run,
cleanup SHALL perform the final base sync as its last operation: with the base branch
checked out in the primary worktree and its remote ref present, it MUST run `git pull
--ff-only <remote> <base>` and report `synced base <remote>/<base>`. It MUST report
`skipped base sync <base> (no remote)` or `skipped base sync <base> (remote ref
absent)` when there is nothing to pull, and it MUST fail when the base branch is not
checked out in the primary worktree.

#### Scenario: An interrupted cleanup is finished

- GIVEN a pass that removed a merged worktree but could not delete its remote branch
- WHEN cleanup runs again and the remote branch passes the deletion proof
- THEN it MUST report `removed <branch>` after deleting it remotely and locally

#### Scenario: A nested worktree is not taken along

- GIVEN a merged worktree with another worktree inside, in an ignored directory
- WHEN cleanup runs
- THEN both worktrees and the uncommitted files of the inner one MUST survive

#### Scenario: A branch that never had a worktree is preserved

- GIVEN a published `release/1.0` and an unpublished local branch, both contained in the base and without a worktree under `worktrees_dir`
- WHEN cleanup runs
- THEN both local branches and `release/1.0` on the remote MUST survive

#### Scenario: Base is synced last

- GIVEN every pass completed without a failure and the base branch is checked out in the primary worktree
- WHEN cleanup is not a dry run
- THEN it MUST run `git pull --ff-only` for the base and report `synced base <remote>/<base>`

#### Scenario: A failed pass skips the base sync

- GIVEN a candidate failed to be cleaned in a pass
- WHEN cleanup finishes
- THEN it MUST NOT run the final base sync and MUST exit `2`

## ADDED Requirements

### Requirement: Remote branch deletion proof

Cleanup SHALL delete a remote branch only when the remote pushes only to the one repository it
reads, whatever the protocol, and one of these holds, checked against the live remote
immediately before the deletion, with exact ref names:

1. the live remote tip of the branch is an ancestor of the live tip of the base on that same
   remote. Who created the branch or pushed to it MUST NOT matter then;
2. the live remote tip is the commit that was proven merged, every value this clone has seen
   that remote branch take, from its first one, was pushed from here, as recorded in the reflog
   of its remote-tracking ref, and that commit is integrated in the live tip of the base on that
   same remote, proven by the same merge proofs.

The proofs that compare content, needed after a squash or a rebase, MUST NOT justify deleting
someone else's push: they cannot see a commit that only takes work back. A tip that is not
present locally proves nothing, and cleanup MUST NOT fetch it.

The deletion MUST be conditional on the remote still being at that tip, so a concurrent push
is never lost. When a proof is missing, cleanup MUST keep the remote branch and the local
branch, MUST say why in one line, and MUST NOT count it as a failure; a later pass retries.

#### Scenario: The remote has someone else's commits

- GIVEN a branch merged locally whose remote tip has commits this clone does not have
- WHEN cleanup runs
- THEN the remote branch, with those commits, MUST survive

#### Scenario: The merge is not published yet

- GIVEN a branch merged into the local base while the remote base does not contain it
- WHEN cleanup runs
- THEN the remote branch MUST survive
- AND a cleanup after the base is pushed MUST delete it

#### Scenario: The merge is on another remote

- GIVEN a branch published to `upstream` whose merge only `origin` has
- WHEN cleanup runs
- THEN `upstream`'s branch MUST survive

#### Scenario: A colleague pushed to the branch and it was merged

- GIVEN a branch worked on under `worktrees_dir` that a colleague created or also pushed to
- WHEN the remote base has the branch's remote tip in its history and cleanup runs
- THEN the worktree, the local branch and the remote branch MUST be deleted

#### Scenario: A colleague undoes part of the work after a squash

- GIVEN a branch integrated by squash, to which a colleague then pushes a commit that removes an added file, restores an edited one, or makes a change and undoes it
- WHEN cleanup runs
- THEN the remote branch, with that commit, MUST survive

### Requirement: auto_remove_merged switch

Sync SHALL record `auto_remove_merged` in the runtime snapshot. When it is `false`, cleanup MUST
change nothing (worktrees, local and remote branches, ledger, base sync), whether it was started by
a git hook or by hand, and MUST say so in one line with exit code 0. A snapshot that does not
carry the key cannot tell whether the user turned removal off, so cleanup MUST change
nothing and ask for `ai-specs sync`; the manifest-driven `worktree-gate --cleanup` route reads
the value from the manifest instead. A `false` in the main checkout's manifest MUST turn removal
off at once, without waiting for that sync; the manifest never turns it on.

#### Scenario: Removal turned off

- GIVEN `auto_remove_merged = false` and a merged, published branch in a linked worktree
- WHEN the integration branch is checked out, a pull lands, or `ai-specs worktree-cleanup` runs
- THEN the worktree, the local branch and the remote branch MUST survive

#### Scenario: Snapshot from an older version

- GIVEN a snapshot written before the key was recorded
- WHEN cleanup runs
- THEN nothing is removed and the output asks for `ai-specs sync`

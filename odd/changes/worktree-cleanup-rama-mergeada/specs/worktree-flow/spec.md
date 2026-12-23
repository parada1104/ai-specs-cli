# Delta for worktree-flow

## MODIFIED Requirements

### Requirement: Remote branch deletion proof

Cleanup SHALL delete a merged branch from the remote whoever created it or pushed to it, and
only when both of these hold, checked against the live remote immediately before the deletion:

1. the live remote tip of the branch, read with an exact ref name, is integrated in the live tip
   of the base on that same remote, proven by the same merge proofs. That tip is graded, not the
   local one. A tip of either that is not present locally proves nothing, and cleanup MUST NOT
   fetch it;
2. the remote pushes only to the one repository it reads, whatever the protocol.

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
- WHEN the remote base contains the branch's remote tip and cleanup runs
- THEN the worktree, the local branch and the remote branch MUST be deleted

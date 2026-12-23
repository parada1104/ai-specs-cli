# Delta for worktree-flow

## MODIFIED Requirements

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

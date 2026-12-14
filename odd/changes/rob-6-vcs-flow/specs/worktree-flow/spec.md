## ADDED Requirements

### Requirement: Delivery record merge proof

Post-merge cleanup MUST accept a branch as merged when its ledger delivery record has a
`merged_sha` that is in a resolved base candidate and an `approved_head_sha` equal to the
branch tip being removed. This proof reads only the ledger and local git: it calls no
provider CLI and no network. A missing record, a missing `merged_sha`, a `merged_sha`
outside base, or a tip that moved after approval proves nothing, and the existing proofs
still decide. The hosted pull-request lookup stays as it is.

#### Scenario: Squash merge proven by the delivery record
- GIVEN a squash-merged branch with no local patch proof and no hosted lookup
- AND a delivery record whose `approved_head_sha` is the branch tip and whose `merged_sha` is in base
- WHEN `ai-specs worktree-cleanup` runs
- THEN the branch and its worktree are removed

#### Scenario: Tip moved after approval
- GIVEN the same branch with a commit added after the recorded `approved_head_sha`
- WHEN `ai-specs worktree-cleanup` runs
- THEN the branch and its worktree are preserved

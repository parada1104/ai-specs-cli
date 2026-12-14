## MODIFIED Requirements

### Requirement: Staged verify gate

In `openspec` mode, after apply and before archive-tail, and again before merge,
the verification evidence of a change SHALL be graded by the tier its artifacts
derive. The evidence is the verify receipt of the committed HEAD, recorded by
`ai-specs verify` (see the `verify-receipt` domain):

- **`none` and `light` — advisory**: a change without both a plan and a delta
  carries no verification duty; the gates MUST NOT block archive-tail or merge for
  missing verification evidence, and the skill MAY warn.
- **`standard` — enforcement**: the pre-archive gate and the pre-merge guardian
  MUST block unless a passing verify receipt exists for HEAD.

**Receipt evidence.** The gate reads only the receipt. It MUST block when no
receipt exists for HEAD, when the receipt's ordered `(scope, cmd)` list differs from
the declared test commands, when any recorded `exit_code` is not `0`, and when no
test command is declared. The plan's `## Verification` section is not graded: its
rows record nothing the gate reads. `verify-report.md` is not read.

**Pre-archive and pre-merge.** The pre-archive gate grades the receipt before the
archive commit, so the receipt MUST already exist for the HEAD that archive-tail
runs on. The pre-merge guardian grades it again after the archive commit, for the
HEAD of the review branch. `changes finish` grades the receipt in its pre-archive
step and skips it in its post-archive grade, because no receipt can bind a HEAD that
does not exist yet.

There is no bypass flag. In `odd` mode the guardian grades the receipt only when
`[project].test_command` is declared; without a declaration `odd` mode is unchanged,
and the plan is never read.

#### Scenario: Light archive without a receipt is allowed

- GIVEN a `light` change whose plan carries no `## Verification` section
- AND no verify receipt exists for HEAD
- WHEN archive-tail runs and the pre-merge guardian runs
- THEN neither step adds a verify-evidence blocker
- AND the skill may still warn that evidence is missing

#### Scenario: Standard blocked without a receipt for HEAD

- GIVEN a `standard` change whose HEAD has no verify receipt
- WHEN the pre-archive gate or the pre-merge guardian runs
- THEN it fails with the blocker `missing receipt for <sha>: run \`ai-specs verify --root <root>\``

#### Scenario: Standard blocked by a failing receipt

- GIVEN a `standard` change whose receipt for HEAD records a non-zero `exit_code` for a declared command
- WHEN the pre-merge guardian runs
- THEN it fails with a blocker naming the failing command and its exit code

#### Scenario: Self-reported rows do not satisfy the gate

- GIVEN a `standard` change whose plan's `## Verification` section reads `- **S1: PASS** — nothing executed`
- AND no verify receipt exists for HEAD
- WHEN the pre-merge guardian runs
- THEN it fails with the missing-receipt blocker, and the row is not graded

#### Scenario: Odd without a declared test command is unchanged

- GIVEN an `odd` change in a repository whose manifest declares no test command
- WHEN the pre-merge guardian runs
- THEN no verify receipt is graded

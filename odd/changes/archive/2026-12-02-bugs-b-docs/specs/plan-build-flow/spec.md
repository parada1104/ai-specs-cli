## MODIFIED Requirements

### Requirement: PR artifact gate

In `openspec` mode the skill and generated brief fragments SHALL block PR/MR
creation until the change's plan parses (`openspec/changes/<slug>/tasks.md` with
`## Specs` and `## Tasks`, plus `## Log` with `L1` from `standard` up) or, for a
change that carries only a delta, until that delta exists, and until the plan and
the delta are committed on the review branch and contributed by the change's own
diff. `proposal.md` and `design.md` are accepted and honoured when present and are
never required. In `openspec` mode a `standard` change whose plan has no
`## Verification` section is blocked by the pre-archive gate and the pre-merge guardian until a dedicated
`verify-report.md` exists;
`odd` mode never needs it. A change that derives `none` creates no folder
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

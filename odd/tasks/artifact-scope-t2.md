# artifact-scope-t2 (ODD)

Unit T2 of `odd/tasks/artifact-scope-subrepo.md`: the pre-tool-use gate honours the
artifact scope. With the policy active the superproject owes no change artifact, so a
transversal config or docs session there is never asked for a plan or a subrepo change,
while the superproject's own planning tree stays graded so the exemption cannot grow the
artifact the policy places elsewhere.

## Specs

- **S5**, **S7** — verbatim in the master plan (`## Specs`); quote them from there.

## Tasks

- T2.1 — `internal/cli/planbuildgate.go`: after the not-graded check, a superproject
  session under `artifact_scope = "subrepo"` is not graded, `--explain` names the policy,
  and a path inside the mode's planning tree keeps today's grading. Specs: S7. route:
  inline. commit: pending.
- T2.2 — Real-flow coverage `internal/cli/artifact_scope_flow_test.go`: a superproject with
  one nested subrepo checkout, five subtests (subrepo canonical tree refused with its own
  delta path, subrepo production write silent, superproject exempt with the policy named,
  superproject canonical tree still refused, default scope graded as before). Specs: S5,
  S7. route: inline. commit: pending.

## Log

- **L1** — Master plan T2 entry (scope, specs S5/S7, risk: widening the gate in the
  superproject).
- **L2** — RED before GREEN: with `planbuildgate.go` stashed, `the_superproject_owes_no_artifact`
  fails with `explain = (0, "plan-build-gate: tier none; refutations none\n")`; with the
  change it reports the policy. The other four subtests pass in both states, which is the
  point: the default scope and the superproject planning tree are unchanged.
- **L3** — The gate no longer blocks for a missing plan (change-ledger-v2 S1), so this unit
  changes only the superproject exemption and the mode discovery a subrepo session inherits
  from T1. `odd/tasks/**` stays not-graded and `odd/specs/**` stays graded in every scope.

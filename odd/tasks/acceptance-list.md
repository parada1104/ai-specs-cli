# ODD Tasks: acceptance-list

- **Branch:** `rparada1104/lista-aceptacion-qa`

## Specs
- S1: A guide of what to try, by risk zone and as a new user. The reviewer picks by size and risk; only high-severity failures block.
- S2: Every PR runs the suite and the high-severity failures of the live test (INS-1, GW-1, GW-2, WT-1 to WT-7). The slow runs start only when their zone changes, or by hand.
- S3: No product behavior changes. No spec delta.

## Tasks
- [x] T1 (S1) `docs/acceptance.md`, with a test that keeps it in step with the scripts and the code
- [x] T2 (S2) `tests/acceptance`: the installer, sync, the recipes and worktree-flow in clean containers; the gateway with the real MetaMCP
- [x] T3 (S2) The workflows: `pull-request`, `acceptance-systems` and `acceptance-gateway`
- [x] T4 (S2) What did not run on a Linux runner: `mktemp` in three scenarios, a parity test that needed a machine without `gh`, and `change_status_flow` case c

## Log
- L1: On `a2a652ad`, from before the fixes, WT-1 to WT-7 fail on Debian 12 and IN-1 on Ubuntu 22.04; now they pass on the six systems, amd64 and arm64.
- L2: IN-5 fails and is reported, not fixed: with a stored credential the installer refuses to run again.
- L3: The first version was a mandatory list with the full matrix on every PR. Robert changed it to a guide: QA goes by size and risk.
- L4: Case c of `change_status_flow` expected R3 to block in odd mode. Since `2756385e` the spec says R3 to R5 are not evaluated there, so the case now runs in openspec mode.

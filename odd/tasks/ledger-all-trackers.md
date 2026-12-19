# Ledger Repair Across All Trackers and VCS Hosts (`item:248`)

## Intent

Fix the structural defects in `ai-specs-cli`'s unified v2 ledger (`<git-common-dir>/ai-specs/ledger/state.json`) identified in the `a63af2bd` audit so lifecycle opening, tracking snapshots, merge detection, stale-row reconciliation, cleanup, compaction, and docs/skills stay consistent across `trello`/`linear`/`jinna` and `GitHub`/`GitLab`/`Bitbucket`.

## Design

- **Single merge-proof predicate:** All close paths (`worktree-cleanup` and `changes tracker --close`) reuse `runner`'s local/delivery/VCS merge evidence pipeline (`ProveBranchMerged`, `ProveCommitInBase`) and retire both the open lifecycle row and `worktree.targets` via `CloseBranchItem` / `CloseBranchItemWithProof`.
- **Deterministic stale-row closure without deadlock:**
  - `changes tracker --close --branch <b> --merged-sha <sha>` validates that `<sha>` exists as a commit and is an ancestor of the resolved base target, guards against branch reuse if the local branch exists and its tip diverged from a recorded `delivery.approved_head_sha`, records the proof in `WorktreeDecision`, and closes the item and its targets without requiring `refs/heads/<b>`.
  - `changes tracker --close --branch <b>` without `--merged-sha` on a deleted local branch closes automatically if `delivery.merged_sha` is an ancestor of the resolved base; otherwise it refuses with exit 2 and prints both `--close --merged-sha <sha>` and `--abandon --reason '<motivo>'`.
  - `changes tracker --abandon --branch <b> --reason '<motivo>'` closes an orphaned/discarded open row explicitly and auditably (retiring `targets`, recording `choice: "abandon"` and `note: <motivo>`) without fabricating a merge.
  - `worktree-cleanup` (`cleanupOnePass`) also scans open rows in `state.json` whose local branch is gone: it closes rows proven via `delivery.merged_sha` (or `delivery.approved_head_sha` + VCS merge commit) in base and reports unproven rows as `stale` with the reconciliation command.
- **No auto-open (Robert decision `e6970`):** Remove `EnsureAutomaticOpen` from `pr_create`, `--observe-pr`, and `pre-push` so the ledger matches `odd/specs/tracker-ledger/spec.md` ("Grading/hosts must not auto-open"). All tracker gate hosts remain strictly advisory (exit 0).
- **Workstream and integration-branch exclusion:** `prepushObserveTracker`, `--observe-pr`, and `pr_create` skip workstreams and the declared integration branch without writing rows or nagging.
- **Snapshot flags on `--link`:** Add optional `--state <state>` and `--provider-json <json>` (validated as a JSON object) to `changes tracker --link`, keeping existing invocations unchanged.
- **Deferred to Waves 2–3 (S3–S5):** Separating `recipe_id` from `provider`, provider-scoped `reconcile`/`board_isolation`, VCS probe parity for `glab`/`bb` and `delivery` sync, compaction/observability, and doc↔CLI drift tests.

## Checklist

- [x] **S1 — Universal close & end of stale deadlock (P0)**
  - [x] Expose `runner.ProveBranchMerged` and `runner.ProveCommitInBase` reusing cleanup's existing merge-proof helpers.
  - [x] Add `ledger.CloseBranchItemWithProof` and `ledger.AbandonBranchItem` (retiring `worktree.targets` and recording `Choice`/`Note`).
  - [x] Update `changes tracker --close` to use `runner.ProveBranchMerged` and `CloseBranchItem`/`CloseBranchItemWithProof`, support `--merged-sha <sha>`, handle deleted local branches via `delivery.merged_sha`, and print both reconciliation commands when unproven.
  - [x] Add `changes tracker --abandon --branch <b> --reason '<motivo>'`.
  - [x] Update `changes tracker --coverage` stale actions to match executable non-deadlock commands.
  - [x] Update `runner.cleanupOnePass` to reconcile open rows without a local branch (close if proven via `delivery`, else report `stale` without closing).
  - [x] Preserve branch-reuse protection when a local branch tip diverges from `delivery.approved_head_sha`.
- [ ] **S2 — Opening hygiene, workstreams, and `--link` snapshot (P0)**
  - [ ] Remove `EnsureAutomaticOpen` (`store.go`, `trackercardgate.go`, `changestracker.go`, `changesfinish.go`) per decision `e6970`.
  - [ ] Guard `prepushObserveTracker`, `--observe-pr`, and `pr_create` with workstream and integration-branch exclusion.
  - [ ] Add optional `--state <state>` and `--provider-json <json>` flags to `changes tracker --link` with strict JSON-object validation.
  - [ ] Update existing tests that asserted auto-open behavior and document each change.
- [ ] **S3 — Decouple `tracker-flow` from Trello (P1)** *(Wave 2)*
- [ ] **S4 — VCS parity (`gh`, `glab`, `bb`) and `delivery` sync (P1)** *(Wave 2)*
- [ ] **S5 — Compaction, observability, and doc↔CLI drift checks (P2)** *(Wave 3)*

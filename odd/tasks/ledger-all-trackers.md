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
- **Wave 2 completed (S3–S4):**
  - Separated `recipe_id` (`tracker-flow`) from real `provider` (`trello | linear | jinna`) via optional `provider` in `witness.json` (v1 backward-compatible) and optional `tracker_provider` in `tracker.Item` (preserving `provider` map and `provider_id` for v2 backward-compatibility).
  - Unified `native_type` to `card | issue | work-package` (fixing `"work package"` with space) across `tracker_item_noun.go`, `trackercardgate.go`, and `changesstatus.go` (dynamic noun label instead of fixed `"card"`).
  - Scoped `[config.board_isolation]` with `when_config = { provider = "trello" }`, added linear/jinna lifecycle state/status fields and `[config.reconcile_providers.{trello,linear,jinna}]` stamped into `[recipes.tracker-flow.config.reconcile]` by `PlanReconcileStampsForManifest`.
  - Renamed `sectionTrello` → `sectionTracker` (adding `## Jinna Tracking`), guarded Trello `shortLink` error with `hooksProviderIsTrello`, accepted neutral keys (`item_id`, `issue_id`, `work_package_id`, legacy `card_id`) in `internal/tracker` without `tracker.none`, and moved `internal/doctor` onto `shared.ReadTrackerBinding` (`ledger.ReadBinding`).
  - Added read-only `vcsMergeProbe` (`gh`, `glab`, `bb`) with host auto-detection, branch-reuse guard, and fail-open behavior in `runner/vcs_probe.go` wired into `cleanup.go`; fixed `adapters/bitbucket.md` (`bb auth show`) and `adapters/gitlab.md` (omitted `--remove-source-branch`).
  - Added optional `tracker_item_id` (explicit `--tracker-item` or auto-resolved from open tracker row) to `delivery`, added `ai-specs delivery sync` (`gh`/`glab`/`bb` read-only probe), and exposed `delivery` in `ai-specs changes status`.
- **Deferred to Wave 3 (S5):** Compaction, observability (`OverCeiling()`, stale/empty-state reporting in `doctor`/`changes status`), doc↔CLI drift tests, E2E Docker 3×3×4 matrix, ODD archive, `build-cli.sh`/`bin/SHA256SUMS`, `./tests/run.sh`, and PR.

## Checklist

- [x] **S1 — Universal close & end of stale deadlock (P0)**
  - [x] Expose `runner.ProveBranchMerged` and `runner.ProveCommitInBase` reusing cleanup's existing merge-proof helpers.
  - [x] Add `ledger.CloseBranchItemWithProof` and `ledger.AbandonBranchItem` (retiring `worktree.targets` and recording `Choice`/`Note`).
  - [x] Update `changes tracker --close` to use `runner.ProveBranchMerged` and `CloseBranchItem`/`CloseBranchItemWithProof`, support `--merged-sha <sha>`, handle deleted local branches via `delivery.merged_sha`, and print both reconciliation commands when unproven.
  - [x] Add `changes tracker --abandon --branch <b> --reason '<motivo>'`.
  - [x] Update `changes tracker --coverage` stale actions to match executable non-deadlock commands.
  - [x] Update `runner.cleanupOnePass` to reconcile open rows without a local branch (close if proven via `delivery`, else report `stale` without closing).
  - [x] Preserve branch-reuse protection when a local branch tip diverges from `delivery.approved_head_sha`.
- [x] **S2 — Opening hygiene, workstreams, and `--link` snapshot (P0)**
  - [x] Remove `EnsureAutomaticOpen` (`store.go`, `trackercardgate.go`, `changestracker.go`, `changesfinish.go`) per decision `e6970`.
  - [x] Guard `prepushObserveTracker`, `--observe-pr`, and `pr_create` with workstream and integration-branch exclusion.
  - [x] Add optional `--state <state>` and `--provider-json <json>` flags to `changes tracker --link` with strict JSON-object validation.
  - [x] Update existing tests that asserted auto-open behavior and document each change.
- [x] **S3 — Decouple `tracker-flow` from Trello (P1)** *(Wave 2)*
  - [x] Add optional `provider` to `witness.json` (`gate/shared/witness.go`, `gate/ledger/witness.go`, `internal/sync/bindings.go`), keeping v1 witnesses backward-compatible and `gate/shared` provider-neutral.
  - [x] Add optional `tracker_provider` to `tracker.Item` (`gate/ledger/store.go`, `gate/runner/ledger_cmd.go`, `internal/cli/changestracker.go`) preserving `provider` map and `provider_id` for v2 compatibility, plus backward-compat tests.
  - [x] Unify `native_type` (`card | issue | work-package`) in `tracker_item_noun.go`, reuse in `trackercardgate.go`, and render provider noun in `changesstatus.go`.
  - [x] Scope `[config.board_isolation]` with `when_config = { provider = "trello" }` and add per-provider `[config.reconcile_providers.{trello,linear,jinna}]` stamping in `internal/sync/stamps.go` + `materialize.go`.
  - [x] Rename `sectionTrello` → `sectionTracker` with `## Jinna Tracking` and guard Trello `shortLink` validation in `hooksrunner.go`.
  - [x] Accept neutral keys (`item_id`, `issue_id`, `work_package_id`, legacy `card_id`) and drop `tracker.none` exemption handling in `internal/tracker`.
  - [x] Remove duplicated witness reader in `internal/doctor/checks_tracker.go` and delegate to `shared.ReadTrackerBinding` (`ledger.ReadBinding`).
- [x] **S4 — VCS parity (`gh`, `glab`, `bb`) and `delivery` sync (P1)** *(Wave 2)*
  - [x] Extract `vcsMergeProbe` (`gh`, `glab`, `bb`) in `gate/runner/vcs_probe.go` with native Go JSON parsing, host detection, branch-reuse guard, and fail-open behavior; wire into `cleanup.go` with unit tests across all 4 merge strategies.
  - [x] Fix `adapters/bitbucket.md` (`bb auth show`) and `adapters/gitlab.md` (remove `--remove-source-branch`) and update matching blackbox tests.
  - [x] Add optional `tracker_item_id` (`--tracker-item` / auto-resolve) to `delivery`, implement `ai-specs delivery sync` (`gh`/`glab`/`bb`), and expose `delivery` in `ai-specs changes status`.
- [x] **S5 — Compaction, observability, and doc↔CLI drift checks (P2)** *(Wave 3)*
  - [x] Implement `ledger.Compact` (`gate/ledger/compact.go`) and `ai-specs changes tracker --compact [--dry-run] [--json]` archiving closed rows/targets to `<git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json` under `state.json.lock` with atomic idempotent writes.
  - [x] Surface `OverCeiling()`, stale open rows, empty `state`, missing `tracker_provider`, and empty `delivery` diagnostics in `--coverage`, `doctor` (`checks_tracker.go`), and `changes status` (`changesstatus.go`).
  - [x] Fix doc/skill/adapter/config drift (`SKILL.md`, `tracker-workflow.md`, `README.md`, `recipe.toml`, `github.md`, `gitlab.md`, `bitbucket.md`, `ai-specs/ai-specs.toml`, `worktree-gate --help`).
  - [x] Add `internal/blackbox/ledger_doc_contract_test.go` and hermetic 3×3×4 `internal/blackbox/ledger_matrix_e2e_test.go` passing under Docker `--network none`.
  - [x] Update canonical specs, archive ODD change (`odd/changes/archive/2026-12-19-ledger-all-trackers/`), and add `CHANGELOG.md` entry under `[Unreleased]`.

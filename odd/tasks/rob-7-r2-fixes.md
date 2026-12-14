# ODD Tasks: rob-7-r2-fixes — Checo R2 finding on PR #794

Remaining P2 from Checo R2 on PR #794 (ROB-7 session-context).
Branch `feat/rob-7-r2-fixes` from `d69cb06c`. Local commits only.

## Specs
- S1 (P2): "In `internal/sync/sync.go:360`, `dropRetiredRecipes(tomlPath, r.stdout, r.stderr)` currently runs outside the `if inputErr == nil` block (lines 324–355). If another enabled recipe alongside `session-context` has no `recipe.toml`, `loadPruneInputs` returns `inputErr != nil`, skipping the prune plan, yet `dropRetiredRecipes` still modifies `ai-specs.toml` before materialization fails later. Move `dropRetiredRecipes(tomlPath, r.stdout, r.stderr)` to the end of the `if inputErr == nil` block (after all prune planning succeeds)."
- S2: "Add a test in `internal/sync/retiredrecipes_test.go` (or `sync_test.go`) where `session-context` is enabled alongside another recipe missing `recipe.toml`, verifying `sync` fails and `ai-specs.toml` remains byte-for-byte identical."
- S3: "Verify with `go vet ./internal/sync`, `go test -timeout 15m ./internal/sync ./internal/cli`, `scripts/build-cli.sh` / `scripts/verify-cli-sums.sh` if `bin/SHA256SUMS` changes, and `ai-specs gates premerge --root . --base d69cb06c`."

## Tasks
- [x] T1 (S1, S2) move the retired-recipe drop inside the valid-inputs prune block; regression test — inline — commit: the commit that records this line (RED: with `[recipes.ghost]` lacking `recipe.toml`, sync still cut `[recipes.session-context]` from the manifest; GREEN: `go test ./internal/sync -run Retired` ok; `bin/SHA256SUMS` regenerated with go1.24.13 via `scripts/build-cli.sh`, `verify-cli-sums.sh` ok)
- [ ] T2 (S3) close: vet, tests, build-cli + SHA256SUMS, premerge — inline — commit: pending

## Log
- L1: "Fix Checo R2 finding on PR #794 (1 remaining P2): 1. Create a lightweight ODD change `rob-7-r2-fixes` on this branch (`feat/rob-7-r2-fixes` off `d69cb06c`) so `plan-build-gate` and `premerge-guardian` work cleanly. 2. In `internal/sync/sync.go:360`, `dropRetiredRecipes(tomlPath, r.stdout, r.stderr)` currently runs outside the `if inputErr == nil` block (lines 324–355). If another enabled recipe alongside `session-context` has no `recipe.toml`, `loadPruneInputs` returns `inputErr != nil`, skipping the prune plan, yet `dropRetiredRecipes` still modifies `ai-specs.toml` before materialization fails later. Move `dropRetiredRecipes(tomlPath, r.stdout, r.stderr)` to the end of the `if inputErr == nil` block (after all prune planning succeeds). 3. Add a test in `internal/sync/retiredrecipes_test.go` (or `sync_test.go`) where `session-context` is enabled alongside another recipe missing `recipe.toml`, verifying `sync` fails and `ai-specs.toml` remains byte-for-byte identical. 4. Verify with `go vet ./internal/sync`, `go test -timeout 15m ./internal/sync ./internal/cli`, `scripts/build-cli.sh` / `scripts/verify-cli-sums.sh` if `bin/SHA256SUMS` changes, and `ai-specs gates premerge --root . --base d69cb06c`. 5. Commit cleanly on `feat/rob-7-r2-fixes` (do NOT push) and report the commits and verification results."
- L2: No canonical spec under `odd/specs/` describes the retired-recipe drop (see rob-7-r1-fixes L3), so this change carries no spec delta; the fix is pinned by `TestSyncKeepsARetiredRecipeWhenThePruneInputsAreInvalid`.

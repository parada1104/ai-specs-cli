# Dynamic MCP Catalog Matrix & `GatewayMetaMCPImage` Upgrade

- **Branch:** `feat/mcp-catalog-matrix-and-metamcp-upgrade` (base: `origin/development`, `57ec7474`)
- **Trello:** https://trello.com/c/QJKzxYu7 (`QJKzxYu7`)
- **Mode:** `odd`

## Specs

- **S1 — Upgrade `GatewayMetaMCPImage`:** Updated the single pinned MetaMCP image constant in `internal/sync/gatewayruntime.go` from `ghcr.io/parada1104/metamcp:ai-dev-5520bd3` to `ghcr.io/parada1104/metamcp:ai-dev-13ce5dd` (carrying `parada1104/metamcp` PRs #4–#7: server-side RFC 9728 discovery, `5xx` candidate fallback, `WWW-Authenticate` `resource_metadata` parsing, runtime 401 refresh, and pool recovery), along with `internal/sync/gatewayruntime_test.go`, `catalog/recipes/mcp-gateway/README.md`, `catalog/recipes/mcp-gateway/skills/mcp-gateway/SKILL.md` (7,825 bytes < 24 KB), and `docs/recipes-catalog.md`.
- **S2 — Dynamic catalog discovery & fail-fast matrix coverage:** Both `internal/sync/mcp_catalog_matrix_test.go` and `internal/blackbox/mcp_catalog_matrix_e2e_test.go` scan `catalog/recipes/*/recipe.toml` at test time to discover every `[[provides.mcp]]` entry (currently all 7: `playwright-ui-flow/playwright`, `tracker-flow/trello`, `tracker-flow/linear`, `tracker-flow/jinna`, `tracker-flow/jira`, `vault-canonical-store/vault-canonical`, `vcs-flow/bitbucket`) and fail immediately if a new catalog MCP lacks matrix coverage or a stale key remains.
- **S3 — Direct mode verification (all 8 runtimes):** Verifies rendering across `claude`, `cursor`, `opencode`, `codex`, `gemini`, `pi`, `omp`, and `antigravity` (`.agents/plugins/ai-specs/mcp_config.json` strict literal-only contract: HTTP DCR URLs and literal stdio `playwright` rendered; env-ref `vault-canonical` and static-OAuth `jinna` skipped cleanly with warnings), `ai-specs doctor` with 0 ERROR, and offline `ai-specs sync --worktree-bootstrap` reproducing the exact direct MCP shape with zero git dirt.
- **S4 — Managed MetaMCP gateway verification (isolated fake server):** Verifies HTTP DCR MCPs (`trello`, `linear`, `jira`, `bitbucket`) register/reconcile as `STREAMABLE_HTTP` with exact URLs including upgrading an owned legacy `STDIO` entry (no `command` in HTTP payload) and idempotent re-sync; static-OAuth (`jinna`) bypasses MetaMCP and renders directly alongside `gateway` where supported (omitted cleanly on Antigravity); `vault-canonical` emits CLI ro + vault rw mounts, holds without compose mounts, and registers cleanly with resolved `CANONICAL_VAULT_PATH` (plus `local` runtime); `playwright` is suppressed in `container` runtime and registers as `STDIO` in `local` and `remote` runtimes; offline `sync --worktree-bootstrap` against a dead URL with no Docker emits only `gateway` (+ `jinna` bypass) with zero raw leaks and zero git dirt.

## Test #0 — PR #817 Cold-Start Bootstrap & Trello MCP Check

- `.git/hooks/post-checkout` existed and auto-materialized `.agents/plugins/ai-specs/` (`hooks.json`, `mcp_config.json` with `trello` at `https://mcp.trello.com/v1`, `plugin.json`, `skills` symlink) offline with zero git dirt (`git status -sb` clean) before any `ai-specs sync`.
- Trello MCP tools were **not** exposed in this Antigravity worker session on cold start (visible MCP servers: `playwright_5bc5db97`, `publicador-marketplace`, `rea_0067b864`).
- Linked `QJKzxYu7` in the delivery ledger via `ai-specs changes tracker --root . --link QJKzxYu7 --url https://trello.com/c/QJKzxYu7` (`recorded: link`). No auth workaround attempted.

## Observations

- No MCP rendering or MetaMCP registration compatibility bug was uncovered for any of the 7 catalog MCPs under valid manifests.
- Minor ordering note (not changed here to avoid unrelated materializer refactoring): when a recipe like `tracker-flow` is missing a required config field (`board_id`, `team_key`, `project_key`), `applyGatewayManaged` runs before recipe config validation rejects the sync.

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`, non-root):
  - `scripts/build-cli.sh dist` → 4 targets built with canonical `go1.24.13`
  - `bin/SHA256SUMS` updated (preserving header) and verified via `scripts/verify-cli-sums.sh dist/SHA256SUMS bin/SHA256SUMS`: `verify-cli-sums.sh: ok — 4 digest entries match the committed trust root` (`dist/` removed)
  - `go vet ./...` (root + `catalog/recipes/worktree-flow/gate`): PASS
  - `go test -count=1 ./cmd/... ./internal/...`: PASS (all packages green, including `internal/sync` 11.063s, `internal/gateway` 1.341s, `internal/blackbox` 132.805s)
  - `./tests/validate.sh`: `shell-syntax` ok, `gofmt` ok, `vault-fs-mcp` ok, `go-root-module` ok (incl. `sarifnew`); only `TestCleanupProvesHostSquashMergeFromLocalState` failed in Docker due to git 2.39.5.
- macOS host (`git version 2.54.0 (Apple Git-157)`):
  - `(cd catalog/recipes/worktree-flow/gate && go test -v -count=1 -run TestCleanupProvesHostSquashMergeFromLocalState ./runner)`: PASS (1.915s).
- Catalog `SKILL.md` size check: `catalog/recipes/mcp-gateway/skills/mcp-gateway/SKILL.md` is 7,825 bytes (largest catalog skill is `tracker-flow` at 20,334 bytes < 24 KB).

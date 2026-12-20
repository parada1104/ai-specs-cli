# v1.0.0 · Block 1 — Commands as Symlinks + Retired Recipe Artifact Cleanup

- **Branch:** `feat/v1-b1-commands-symlink` (base: `origin/epic/v1.0.0`)
- **Trello:** https://trello.com/c/Iy1HAQ7v (`Iy1HAQ7v`)
- **Epic:** https://trello.com/c/hRdTEAxI (`hRdTEAxI`)
- **Mode:** `odd`

## Specs

- **S1 — Commands as directory symlinks:** `.claude/commands`, `.cursor/commands`, and `.omp/commands` become directory symlinks to `~/.ai-specs/cache/projects/<hash>/merged-commands` (matching skills), recorded in `ai-specs/.ai-specs.lock` (`[links]`). `.opencode/commands` stays a clean synced directory copy tracked in `[managed.*]`.
- **S2 — Safe legacy migration:** When `ai-specs sync` finds a real directory at `.claude/commands`, `.cursor/commands`, `.omp/commands`, or `.opencode/commands`, known/retired/bundled/catalog/byte-identical-local commands (including `tdd.md`, `mr-create.md`, `trello-workflow.md`) are removed cleanly. If any unrecognized user-authored file or non-regular entry remains, sync refuses before deleting anything and names the exact file(s) to move into `ai-specs/commands/`.
- **S3 — Doctor and agent pruning:** `doctor` validates command symlinks (`symlink valid → .../merged-commands`) and `.opencode/commands` copies. Disabling an agent removes its command symlink or managed `.opencode/commands` copies (and empty directory) without touching unrelated files.
- **S4 — Retired recipe artifacts cleanup:** Stop materializing `ai-specs/recipes/<id>/README.md` (`[[provides.docs]]`). Auto-clean retired launchers/hooks (`worktree-gate.sh`, `tracker-card-gate.sh`, `worktree-cleanup.sh`, `vault-fs-mcp.sh`), retired-recipe and catalog-identical `README.md` files, and empty retired recipe directories (`session-context`, `git-pr-flow`, `gitlab-mr-flow`, `bitbucket-pr-flow`, `trello-mcp-workflow`) plus emptied `ai-specs/recipes/` parents while never touching `ai-specs/recipes/tracker-flow/overrides/templates/*` or unrecognized user content.

## Verification

- Docker `golang:1.24.13-bookworm`:
  - `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`): PASS
  - `scripts/build-cli.sh` + `scripts/verify-cli-sums.sh`: PASS (4/4 targets match `bin/SHA256SUMS`)
  - `./tests/run.sh` (non-root `uid=1000`): all 3 phases passed (`vault-fs-mcp`, `go-gate-module`, `go-root-module` including `internal/blackbox` and all 70 parity golden pairs)
  - `./tests/evals/run.sh`: Ran 58 tests in 9.780s — OK (skipped=28)
- Isolated `mktemp -d` E2E test with freshly compiled `ai-specs-linux-arm64`:
  - Legacy migration (`tdd.md`, `mr-create.md`, `trello-workflow.md`), `worktree-gate.sh` (backed up to cache), `session-context/README.md`, and empty `session-context/` removed; `overrides/templates/card-feature.md` preserved intact; `.claude/commands`, `.cursor/commands`, `.omp/commands` symlinked to `merged-commands`; `.opencode/commands` clean copy (4 commands in sync); `doctor` reports 0 ERROR and 0 WARN for commands/docs/worktree-gate.
  - Unrecognized `.claude/commands/custom-user.md` refused cleanly without deleting the file or replacing the directory with a symlink.

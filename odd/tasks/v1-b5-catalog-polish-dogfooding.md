# v1.0.0 · Block 5 — Catalog Polish, `plan-build-flow/SKILL.md` Split & Dogfooding

- **Branch:** `feat/v1-b5-catalog-polish-dogfooding` (base: `origin/epic/v1.0.0`)
- **Trello:** https://trello.com/c/bxGoiCND (`bxGoiCND`)
- **Epic:** https://trello.com/c/hRdTEAxI (`hRdTEAxI`)
- **Mode:** `odd`

## Specs

- **S1 — Split `plan-build-flow/SKILL.md` (< 20,000 B) + catalog skill-size guard:** Split `catalog/recipes/plan-build-flow/skills/plan-build-flow/SKILL.md` from 41,953 bytes to 14,561 bytes with three modular reference files under `references/` (`tier-and-plan-spec.md`, `gates-and-archive.md`, `refutations-and-boundaries.md`), preserving 100% of commands, gate rules, ODD/OpenSpec semantics, and contracts. Update `pbfPortSkill` and verify `references/` materialize and symlink cleanly across all agent skill directories (including `.agents/plugins/ai-specs/skills/`). Add `TestCatalogSkillsUnderAntigravityLimit` enforcing `< 24,000` bytes on every catalog `SKILL.md` (and `< 20,000` bytes on `plan-build-flow/SKILL.md`). Confirm `agy plugin validate --strict --json` exits 0 with 0 errors and 0 skill-size warnings.
- **S2 — Polish remaining 6 catalog recipes & B1–B4 follow-ups:** Audit all catalog recipes for stale wording and retired command references; update `vault-canonical-store/README.md` and `vault-canonical-store/skills/vault-context/SKILL.md` from retired `vault-fs-mcp.sh` materialization wording to CLI-served `ai-specs mcp vault-fs`. Apply B1–B4 follow-ups:
  1. `internal/schema/recipe.go`: verified `strings.TrimSpace` already present in `IsAllowedUserFileExtension`.
  2. `internal/doctor/checks_user_files.go`: cleanly track and report `missing` and `untracked` counts alongside `current` and `modified` (with unit test + `parityTrackerUserFiles` normalizer update without mutating frozen goldens).
  3. `internal/sync/userfiles.go`: verified `!active && recSource != uf.Source` already simplified.
  4. `internal/sync/mcprender.go`: align `antigravityMCPSkipReason` to check both `env` and `environment` alongside `OmitsMCPServerForAgent` (with unit test).
  5. `internal/sync/syncagent.go`: back up divergent unrecorded live command copies in `syncCommandsCopy` (e.g. `.opencode/commands/<name>`) before overwrite (with unit test).
  6. `internal/cli/changestracker.go` & `internal/cli/changes.go`: add `--base <branch>` to `changes tracker --close` and honor recorded `delivery.BaseBranch` before worktree target/integration defaults so squash-merges into epic branches verify cleanly while keeping unmerged and missing-base refusals strict (with unit tests).
- **S3 — Safe isolated dogfooding across 3 workspaces:** Build fresh `darwin/arm64` CLI binary and dogfood against the `ai-specs-cli` worktree (reverted afterward per `dogfood-verification-isolation`) plus non-secret `mktemp -d` snapshots modeling two real multi-repo consumer workspaces (never touching source repos or reading secrets). Record exact before/after `doctor` counts and `agy plugin validate --strict --json` output.

## Verification

- Docker `golang:1.24.13-bookworm` (`uid=1000`, `dist/` absent during tests):
  - `go vet ./...` (root & `catalog/recipes/worktree-flow/gate`): PASS
  - `go test -count=1 ./internal/schema ./internal/config ./internal/sync ./internal/doctor ./internal/cli`: PASS
  - `internal/blackbox` (`TestPlanBuildFlowPort`, `TestRcpProsePort`, `TestTrackerFlow`, `TestJinna`, `TestRecipesCatalog`, `TestCapabilityBaseline`, `TestVcsFlow`, `TestParityCorpusAgainstFrozenGoldens` 70/70, `TestEntrypointParityLifecycle`): PASS
  - `scripts/build-cli.sh`: 4/4 targets built (`go1.24.13`)
  - `scripts/verify-cli-sums.sh`: ok — 4 digest entries match committed `bin/SHA256SUMS` (`dist/` removed, never committed)
- `./tests/evals/run.sh`: Ran 58 tests in 6.622s — OK (skipped=28)
- `agy plugin validate --strict --json .agents/plugins/ai-specs`: exit 0, 27 skills, 5 hooks, 1 MCP server, 0 errors, 0 warnings (1 optional logo note)
- Dogfooding `doctor` counts (`OK / INFO / WARN / ERROR`):
  - `ai-specs-cli` worktree: `9 / 1 / 7 / 29` → `41 / 1 / 4 / 0` (all `references/` verified across `.claude`, `.cursor`, `.opencode`, `.pi`, `.omp`, `.agents/plugins/ai-specs`)
  - Consumer snapshot A (legacy multi-repo w/ `jinna-mcp-recipe`, `overrides/templates/`, retired dirs/commands; `mcp-gateway` disabled only in non-secret snapshot): `12 / 3 / 14 / 25` → `39 / 2 / 2 / 0`
  - Consumer snapshot B (multi-repo w/ `playwright-ui-flow`, `vcs-flow`, `plan-build-flow`): `10 / 2 / 2 / 25` → `35 / 2 / 1 / 0`

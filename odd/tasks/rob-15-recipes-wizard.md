# ODD Tasks: rob-15-recipes-wizard

Linear ROB-15 (Bloque 3). `ai-specs recipe add` on a terminal walks a provider tree
(provider -> CLI -> MCP -> envs) driven by the recipe's own `when_config`/`required_when`
declarations; `ai-specs sync` keeps migrating legacy recipe ids. Branch `feat/rob-15-recipes-wizard`.

## Specs

- S1: "Flujo en árbol: add recipe -> elegir provider -> preguntar si desea instalar la CLI del provider (ej. gh) -> si el provider tiene MCP, consultar/configurar -> configurar envs necesarias."
- S2: "Interfaces de recipes actualizadas para soportar este flujo de forma uniforme." Decision (L2): the branch keys are derived from the recipe itself (every config key named by a `[[deps.cli]].when_config`, a `[[provides.mcp]].when_config` or a field's `required_when`); no new manifest key. Any recipe with branch keys takes the tree; recipes without them keep the previous flow byte for byte.
- S3: "ai-specs sync migra recipes legadas (git-pr-flow, gitlab-mr-flow, bitbucket-pr-flow -> vcs-flow; trello-mcp-workflow -> tracker-flow) heredando la configuración existente en el TOML." Evidence (L2): already wired by ROB-6/ROB-14 (`internal/sync/sync.go` -> `config.MigrateVCSAndTrackerRecipes`); this change pins the combined case with a test.
- S4: "No romper ejecución no-interactiva / flags explícitos en CI."

## Tasks

- [x] T1 (S2): `schema.Recipe.BranchKeys()` + `FieldAppliesFor(key, values)`; unit tests. Route: inline. Commit: d044c37b
- [x] T2 (S1, S4): tree flow in the TTY tail of `recipe add` (branch keys first -> dep gate on the answered provider -> provider-applicable fields -> MCP confirm for active presets -> env offer); non-TTY path untouched; unit + PTY tests; docs/CHANGELOG. Route: inline. Commit: 31ba22bf
- [x] T3 (S3): combined legacy migration test (vcs + tracker in one sync, config inherited). Route: gentle-ai-worker (context backstop). Commit: f38a1d46
- [ ] T4 (S1-S4): odd delta promoted/archived, `bin/SHA256SUMS`, go vet, go test, verify, premerge, commit. Route: inline. Commits: 928c6ce4, c2031f02, 2c4939e9

## Log

- L1: "Implementa ROB-15 (Bloque 3): Wizard interactivo en árbol para recipes (provider, CLI, MCP, envs) + migración TOML en sync. Usa el harness de ai-specs (enfoque BDD/TDD según aplique en el repo). Criterios de aceptación: 1) Flujo en árbol: add recipe -> elegir provider -> preguntar si desea instalar la CLI del provider (ej. gh) -> si el provider tiene MCP, consultar/configurar -> configurar envs necesarias. 2) Interfaces de recipes actualizadas para soportar este flujo de forma uniforme. 3) ai-specs sync migra recipes legadas (git-pr-flow, gitlab-mr-flow, bitbucket-pr-flow -> vcs-flow; trello-mcp-workflow -> tracker-flow) heredando la configuración existente en el TOML. 4) No romper ejecución no-interactiva / flags explícitos en CI. Verifica con go vet ./internal/..., go test -timeout 25m ./internal/..., go run ./cmd/ai-specs verify --root . y premerge. Haz commit local en feat/rob-15-recipes-wizard (sin push ni PR todavía) y avísame al terminar."
- L2: Exploration: S3 migration is already implemented (`internal/config/writes.go` `MigrateVCSAndTrackerRecipes`, `migrate_tracker.go`, called at `internal/sync/sync.go:282`). The existing TTY tail already gates CLI deps after the wizard for config-dependent deps (ROB-6), but asks fields in sorted order (provider last), asks fields required only for other providers, and offers env from every MCP preset regardless of provider.
- L3: Scope decision: the tree runs in `recipe add` only (S1 names "add recipe"); `configure-recipes` and `init` keep their sorted-field wizard (their PTY contracts are unchanged). An env-less MCP (Linear OAuth, vcs none) is reported, not asked.

# specs-env-targets

## Specs

- **S1.** `mcp-env-rendering` SHALL state that the renderer is the Go `internal/sync/mcprender.go`, that the `[A-Z_][A-Z0-9_]*` name rule applies to env *values* while command-arg references accept `[A-Za-z_][A-Za-z0-9_]*`, and SHALL record that remote `headers` rewrite `${env:X}` and bare `$X` too.
- **S2.** `omp-agent-target` SHALL replace `lib/_internal/platform.sh` and `lib/sync-agent.sh` with the Go `agentPlatformMatrix` (`internal/sync/syncagent.go`), and SHALL state that the root skills link points at the cache `{cache}/resolved-skills` while the project link is `ai-specs/skills`.
- **S3.** `pi-agent-target` SHALL add `runtime_hooks_target = .pi/extensions` to the registration, SHALL point the root skills link at the cache, and SHALL require only the `.pi/` gitignore entry.
- **S4.** `ui-browser-testing` SHALL state that `[[provides.docs]]` is declared and served from the catalog (the README is not written into the project), and that the command lands in the cache.
- **S5.** `external-dirs-layout` SHALL state that `RemoveBundledSkillLeftovers` deletes only copies equal to the bundled source or the lock hash and keeps a customized copy with a warning, and SHALL scope the `not_exists` → `overrides/` rule to targets under `ai-specs/recipes/`.
- **S6.** The non-canonical H1 of `mcp-env-rendering` (`# mcp-env-rendering`) SHALL become `# mcp-env-rendering Specification`.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1-S6 | Reconcile the five env/target domain specs with the code (deltas under `specs/`; the S6 H1 is edited directly in the canonical file) | worker | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/sync/ -run TestMCPRender`; `python3 -m unittest tests.test_sync_pipeline` |
| S2 | `go test ./internal/sync/ -run TestAgentPlatform`; `python3 -m unittest tests.test_sync_pipeline` |
| S3 | `go test ./internal/sync/ -run TestAgentPlatform`; `python3 -m unittest tests.test_sync_pipeline` |
| S4 | `python3 -m unittest tests.test_playwright_ui_flow_recipes` |
| S5 | `python3 -m unittest tests.test_external_dirs` |
| S6 | `head -1 odd/specs/mcp-env-rendering/spec.md` prints `# mcp-env-rendering Specification` |

## Log

- **L1** — Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md (conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert). Cierra con el marcador LISTO conciliar-specs-codigo.
- **L2** — Wrote the deltas for `mcp-env-rendering`, `omp-agent-target`, `pi-agent-target`, `ui-browser-testing`, and `external-dirs-layout`.

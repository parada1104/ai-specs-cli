# rob-11-brief-contract (ODD)

ROB-11: turn the manifest `[brief]` table into a typed section contract with explicit
unknown-key diagnostics. Branch `feat/rob-11-brief-contract`; local commits only, no push, no PR.

## Specs

- **S1** — «Secciones de `brief` definidas como contrato tipado (`#12`).»
- **S2** — «Claves desconocidas en `[brief]` o custom sections mal declaradas generan
  error/advertencia clara en lugar de ignorarse en silencio (`#87`).»
- **S3** — «Documentado el contrato en la referencia de configuración.»
- **S4** — «No romper proyectos existentes sin mensaje claro de migración.»
- **S5** — Verification: «Seguir el flujo ODD completo (change `rob-11-brief-contract`).»
  «Correr `go test -timeout 30m ./internal/...`, `./scripts/build-cli.sh` + actualizar
  `bin/SHA256SUMS` si cambia el CLI y verificar con `./scripts/verify-cli-sums.sh`, y
  `ai-specs gates premerge --root . --base origin/development`.» «Commitear todo limpio en
  `feat/rob-11-brief-contract` (NO hacer push ni abrir PR aún) y reportar commits, tests y
  riesgos al terminar.»

## Tasks

- [x] T1 — S1, S2, S3, S4 — inline — `BriefContract` + `ValidateBriefKeys` in `internal/sync`, sync stderr warning, doctor `brief-keys` WARN, tests, docs, spec delta — commit: 95a22dab
- [x] T2 — S5 — inline — rebuild CLI + `bin/SHA256SUMS`, promote/archive the change, full gates — commits: 72a0ef9c (sums), archive = the commit that records this line

## Log

- **L1** — User request (verbatim): «Implement Linear ROB-11 on branch `feat/rob-11-brief-contract`
  (off `origin/development`): ## Objetivo Convertir `[brief]` en un contrato tipado de secciones
  con validación explícita de claves desconocidas. ## Criterios de aceptación 1. Secciones de
  `brief` definidas como contrato tipado (`#12`). 2. Claves desconocidas en `[brief]` o custom
  sections mal declaradas generan error/advertencia clara en lugar de ignorarse en silencio
  (`#87`). 3. Documentado el contrato en la referencia de configuración. 4. No romper proyectos
  existentes sin mensaje claro de migración. ## Verificación requerida - Seguir el flujo ODD
  completo (change `rob-11-brief-contract`). - Correr `go test -timeout 30m ./internal/...`,
  `./scripts/build-cli.sh` + actualizar `bin/SHA256SUMS` si cambia el CLI y verificar con
  `./scripts/verify-cli-sums.sh`, y `ai-specs gates premerge --root . --base
  origin/development`. - Commitear todo limpio en `feat/rob-11-brief-contract` (NO hacer push ni
  abrir PR aún) y reportar commits, tests y riesgos al terminar.»
- **L2** — GitHub #12 (a development→main merge PR) and #87 (install.sh chmod) in this repo are
  unrelated; `#12`/`#87` are kept only as the ticket's own references. The Linear issue has no
  description beyond its title.
- **L3** — Evidence: the manifest `[brief]` has no typed contract today. The renderer reads
  `intro`, `purpose`, five list sections plus their `<section>_mode`, `[brief.mcp_descriptions]`
  and `render` ad hoc from a `*toml.Table`; any other key, a sub-table, or a list section
  declared with the wrong type (`tableList` returns nil) is silently ignored. The manifest has no
  custom-section syntax (only recipes' `[provides.brief]`, which already rejects unknown sections).
- **L4** — Decision (S2, S4): diagnostics are warnings, never a failure, so existing projects keep
  syncing; each message names the key, why it is ignored, and the valid keys (the migration
  hint). Surfaces: `ai-specs sync` stderr (`  ! <toml>: …`) next to the existing `render`
  warning, and a doctor `brief-keys` WARN (exit code unchanged). A would-be custom section
  (`[brief.<name>]` table or unknown list key) is reported as unsupported rather than adding a
  custom-section feature nobody specified. `render` type and `_mode` values keep their existing
  dedicated diagnostics and are not repeated.
- **L5** — Evidence: RED = `briefcontract_test.go` / `checks_brief_keys_test.go` failed to
  compile (undefined `ValidateBriefKeys`, `BriefContract`, `checkBriefKeys`); GREEN after T1.
  `go test -timeout 30m ./internal/...` → exit 0 (15m07s). Real CLI: `doctor` on this repo emits
  no `brief-keys` line; on a scratch manifest with `language` + `workflow_rule` it emits the two
  WARN lines; `sync` on a scratch project exits 0, prints the warning and still renders
  `workflow_rules`. Native assess on 95a22dab: tier medium, `reviewDue: false` (under budget).
- **L6** — `./scripts/build-cli.sh` (go1.24.13, canonical) changed the CLI digests;
  `bin/SHA256SUMS` regenerated, `./scripts/verify-cli-sums.sh` → ok, 4 entries match.
  `ai-specs changes finish rob-11-brief-contract --root .` promoted both deltas, archived to
  `odd/changes/archive/2026-12-14-rob-11-brief-contract/`, `premerge-guardian: OK`.

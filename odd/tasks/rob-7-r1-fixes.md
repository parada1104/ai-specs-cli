# ODD Tasks: rob-7-r1-fixes — Checo R1 findings on PR #794

Linear ROB-17 (https://linear.app/iram-studios/issue/ROB-17/rob-7-r1-fixes-hallazgos-checo-r1-en-pr-794), child of ROB-7.
Branch `feat/rob-7-r1-fixes` from `feat/rob-7-session-context` `b0a16b68`; change target `feat/rob-7-session-context`. Local commits only.

## Specs
- S1 (P1): "internal/sync/retiredrecipes.go:35 + internal/config.RemoveRecipeSegments (P1): la segmentación por columna cero borra tablas vecinas indentadas. Preserva cualquier tabla/encabezado vecino aunque esté indentado (y prueba preservación)."
- S2 (P2): "internal/sync/retiredrecipes.go:35 + RemoveRecipeSegments (P2): la regex no reconoce ID entre comillas (\"session-context\" / 'session-context') ni con sangría, y aborta sync. Soportar IDs con comillas/sangría (y no fallar si no hay coincidencia o parsear con seguridad) + prueba de preservación e idempotencia."
- S3 (P2): "internal/sync/sync.go:318 (P2): dropRetiredRecipes escribe ai-specs.toml antes del preflight de poda (planRetiredAgentLeftovers / planRecipeArtifactPrune / etc.); muévelo para no escribir en disco si falla el preflight, asegurando que el prune plan siga tratando la recipe retirada como removida (sin depender de escribir antes del preflight), y agrega prueba."
- S4: "Corre go test ./internal/config ./internal/sync ./internal/cli, scripts/build-cli.sh + bin/SHA256SUMS si cambia Go, y ai-specs gates premerge --root . --base origin/feat/rob-7-session-context, haz commits locales y avísame al terminar."

## Tasks
- [ ] T1 (S1, S2) RemoveRecipeSegments: indented headers start segments; quoted/indented ids match; parsed result must equal the original minus the recipe (no write otherwise); unit tests — inline — commit: pending
- [ ] T2 (S2, S3) sync: retired recipes excluded from the prune inputs; drop moved after the prune preflight; tests — inline — commit: pending
- [ ] T3 (S4) close: go test, build-cli + SHA256SUMS, premerge — inline — commit: pending

## Log
- L1: "Crea un nuevo change/card (rob-7-r1-fixes) en esta rama nueva (feat/rob-7-r1-fixes, basada en feat/rob-7-session-context) para resolver los 3 hallazgos de Checo R1 en PR #794: 1) internal/sync/retiredrecipes.go:35 + internal/config.RemoveRecipeSegments (P1): la segmentación por columna cero borra tablas vecinas indentadas. Preserva cualquier tabla/encabezado vecino aunque esté indentado (y prueba preservación). 2) internal/sync/retiredrecipes.go:35 + RemoveRecipeSegments (P2): la regex no reconoce ID entre comillas (\"session-context\" / 'session-context') ni con sangría, y aborta sync. Soportar IDs con comillas/sangría (y no fallar si no hay coincidencia o parsear con seguridad) + prueba de preservación e idempotencia. 3) internal/sync/sync.go:318 (P2): dropRetiredRecipes escribe ai-specs.toml antes del preflight de poda (planRetiredAgentLeftovers / planRecipeArtifactPrune / etc.); muévelo para no escribir en disco si falla el preflight, asegurando que el prune plan siga tratando la recipe retirada como removida (sin depender de escribir antes del preflight), y agrega prueba. Corre go test ./internal/config ./internal/sync ./internal/cli, scripts/build-cli.sh + bin/SHA256SUMS si cambia Go, y ai-specs gates premerge --root . --base origin/feat/rob-7-session-context, haz commits locales y avísame al terminar."
- L2: Card: Linear ROB-17 created as child of ROB-7 (In Progress) and linked with `ai-specs changes tracker --link ROB-17`; target set with `ai-specs changes target --set feat/rob-7-session-context`.
- L3: No canonical spec under `odd/specs/` describes the retired-recipe sync drop (ROB-7 promoted none for it), so this change carries no spec delta; the fixes are pinned by tests.

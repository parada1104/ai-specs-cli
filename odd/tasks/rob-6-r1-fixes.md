# ODD Tasks: rob-6-r1-fixes — Checo R1 findings on PR #793

Linear ROB-16 (https://linear.app/iram-studios/issue/ROB-16/rob-6-r1-fixes-hallazgos-checo-r1-en-pr-793), child of ROB-6.
Branch `feat/rob-6-r1-fixes` from `feat/rob-6-vcs-flow` `bcc04375`; change target `feat/rob-6-vcs-flow`. Local commits only.

## Specs
- S1 (Alta): "catalog/recipes/worktree-flow/gate/ledger/delivery.go:101 (Alta): al reutilizar una rama tras un squash, si cambia pr_url o approved_head_sha (sin pasar merged_sha en la misma actualización), limpia/invalida el merged_sha anterior para que cleanup no borre la rama antes del nuevo merge; agrega test verificando que cleanup conserva la rama con punta B hasta registrar su propio merge."
- S2 (Media): "internal/config/writes.go:492 (Media): valida que oldTable sea realmente una tabla (oldTable != nil) antes de llamar oldTable.Table(\"config\") (si git-pr-flow = false o es un array u otro tipo no-tabla, devuelve error claro sin modificar el archivo); agrega tests para booleano y array."
- S3 (Media): "internal/config/writes.go:513 (Media): reconoce encabezados TOML válidos como [[ bindings ]] (con espacios, usando regex) y valida el resultado parseado (incluyendo bindings) antes de escribir para no persistir migraciones parciales; agrega test con [[ bindings ]]."
- S4: "Corre go test, scripts/verify-cli-sums.sh y ai-specs gates premerge --root . --base origin/feat/rob-6-vcs-flow, haz commits locales y avísame al terminar."

## Tasks
- [ ] T1 (S1) delivery: a changed pr_url/approved_head_sha without merged_sha clears the stored merged_sha; ledger + cleanup tests — inline — commit: pending
- [ ] T2 (S2, S3) MigrateVCSRecipe: non-table retired value refused; `[[ bindings ]]` recognized; parsed bindings validated before write; unit tests — inline — commit: pending
- [ ] T3 (S4) close: delta promoted/archived, go test, verify-cli-sums, premerge — inline — commit: pending

## Log
- L1: "Crea un nuevo change/card (rob-6-r1-fixes) en esta rama nueva (feat/rob-6-r1-fixes, basada en feat/rob-6-vcs-flow) para resolver los 3 hallazgos de Checo R1 en PR #793 con el gate plan-build-gate activo de forma natural: 1) catalog/recipes/worktree-flow/gate/ledger/delivery.go:101 (Alta): al reutilizar una rama tras un squash, si cambia pr_url o approved_head_sha (sin pasar merged_sha en la misma actualización), limpia/invalida el merged_sha anterior para que cleanup no borre la rama antes del nuevo merge; agrega test verificando que cleanup conserva la rama con punta B hasta registrar su propio merge. 2) internal/config/writes.go:492 (Media): valida que oldTable sea realmente una tabla (oldTable != nil) antes de llamar oldTable.Table(\"config\") (si git-pr-flow = false o es un array u otro tipo no-tabla, devuelve error claro sin modificar el archivo); agrega tests para booleano y array. 3) internal/config/writes.go:513 (Media): reconoce encabezados TOML válidos como [[ bindings ]] (con espacios, usando regex) y valida el resultado parseado (incluyendo bindings) antes de escribir para no persistir migraciones parciales; agrega test con [[ bindings ]]. Corre go test, scripts/verify-cli-sums.sh y ai-specs gates premerge --root . --base origin/feat/rob-6-vcs-flow, haz commits locales y avísame al terminar."
- L2: Card: Linear ROB-16 created as child of ROB-6 and linked with `ai-specs changes tracker --link ROB-16`; target set with `ai-specs changes target --set feat/rob-6-vcs-flow`. The configured tracker provider is trello-mcp-workflow, but no Trello access exists in this session and ROB-6 lives in Linear.
- L3: "Changes" means the stored value differs from the given one, including empty → set (an old merged_sha next to a newly set approved tip would otherwise prove the new tip). The skill records `--approved-sha` before `--merged-sha` (SKILL.md:146,181), so the flow keeps working.

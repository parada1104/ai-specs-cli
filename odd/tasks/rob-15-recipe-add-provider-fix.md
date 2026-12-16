# ROB-15 fix: recipe add tracker-flow with provider linear/jinna

Bug fix on top of dc0f5da (ROB-15 tree wizard). Branch `fix/rob-15-recipe-add-provider`, PR to `development`.

## Specs

- S1: "`ai-specs recipe add tracker-flow` eligiendo linear o jinna: el `ai-specs sync` siguiente sale con 1: "hook 'validate-config' failed: field 'board_id' value '' does not match required pattern '^[0-9a-fA-F]{24}$'", aunque linear tenga team_key = "ROB". Causa: `recipe add` escribe board_id = "" con los valores iniciales de Trello y queda al cambiar de proveedor." After the fix, `recipe add` + `sync` succeeds with linear and with jinna.
- S2: "Pasa igual sin terminal con `recipe add` y luego `recipe configure --set provider=linear --set team_key=ROB`. Al borrar la línea board_id, sync funciona." After the fix, that non-interactive path syncs with exit 0.
- S3: "Con vcs-flow y gitlab el asistente funciona." (must keep working)
- S4: "Menor 1: con linear pregunta default_list, done_list, epic_list, published_list, review_list (Trello) y project (jinna); el CHANGELOG dice que solo pregunta los campos del proveedor elegido." The wizard asks only the chosen provider's fields.
- S5: "Menor 2: team_key aparece optional y acepta vacío, siendo obligatorio." For linear, team_key is shown as required and rejects empty.
- S6: "test primero (rojo luego verde); los tests deben recorrer `recipe add` y después `sync` con linear y con jinna (y no solo revisión estática); suite completa; commits claros."

## Tasks

- T1 [S1,S2,S3,S6] fix board_id placeholder / provider-scoped validation; blackbox tests recipe add -> sync for linear and jinna — inline — commit: 92d63817
- T2 [S4,S5,S6] wizard asks only provider fields; team_key required for linear — inline — commit: 9497d8da
- T3 [S6] full suite, CHANGELOG, PR to development (gh account parada1104, then restore rparada1104) — inline — PR: #800
- T4 [L3.1] R1: branch keys wait on when_config deps and prompt with resolved Required — inline — commit: 295759e9
- T5 [L3.2] R1: FieldRequiredFor false when FieldAppliesFor is false — inline — commit: f0a96767

## Log

- L1: "Arregla el bug de ROB-15 (wizard de recipes) en ai-specs-cli. Crea tu propio worktree desde origin/development (rama fix/rob-15-recipe-add-provider) y no escribas en development. [...] Reglas: test primero (rojo luego verde); los tests deben recorrer `recipe add` y después `sync` con linear y con jinna (y no solo revisión estática); suite completa; commits claros. Abre PR a development de parada1104/ai-specs-cli (cuenta gh parada1104, vuelve a dejar rparada1104 activa después) y tú eres dueño del PR hasta que esté listo. NO mergees. Avísame al terminar con SHA, número de PR y pruebas corridas." (full brief: /tmp/aispecs-rob15-fix.md)
- L2: RED observed: non-TTY add→configure→sync failed with the exact board_id pattern error (linear, jinna); TTY linear tree asked default_list and accepted empty team_key. GREEN after 92d63817 + 9497d8da. Full suite `./tests/run.sh`: all 3 phases passed. bin/SHA256SUMS regenerated with go1.24.13 and verified.
- L3: R1 review (pullrequestreview-6362653863), two P2 findings: (1) "una clave de rama con when_config se pregunta antes que el provider y se guarda aunque no aplique [...] la pasada de ramas no usa el Required recalculado, y board sale optional con trello. Pedido: mirar también WhenConfig, usar el campo con Required resuelto, y probar linear y trello." (2) "con required = true y when_config que no se cumple, PlanMergeConfig devuelve "missing required config field 'board'" mientras validate-config lo omite. Pedido: FieldRequiredFor devuelve false cuando FieldAppliesFor es false, con test." (brief: /tmp/aispecs-rob15-r1.md). RED observed for both before each fix.

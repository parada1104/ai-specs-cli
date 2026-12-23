# Recipe Init Contract — playwright-ui-flow

> Follow this script to configure the recipe. Ask each block, validate the
> answer, and propose a reviewable diff to `ai-specs/ai-specs.toml`.

## Preguntas

### ui_test_command

- **Required**: no
- **Type**: string
- **Pregunta**: "¿Cuál es el comando de la suite UI de Playwright? (ej. `npx playwright test` o `pnpm test:e2e`)"
- **Hint**: Revisa `package.json` scripts y `playwright.config.*`. Deja vacío si aún no hay suite.

### ui_smoke_command

- **Required**: no
- **Type**: string
- **Pregunta**: "¿Cuál es el comando de smoke UI rápido? (ej. `npx playwright test --grep @smoke`)"
- **Hint**: Convención sugerida: etiquetar smokes con `@smoke` y filtrar con `--grep @smoke`.

### playwright_config

- **Required**: no
- **Type**: string
- **Pregunta**: "¿Ruta a `playwright.config.*` si no es la estándar? (vacío = default del proyecto)"
- **Hint**: Se añade como `--config <path>` a los comandos de AGENTS.md; con `npm run` va detrás de `--`.

### mcp

- **Required**: no
- **Type**: bool
- **Default**: `false`
- **Pregunta**: "¿Quieres el servidor Playwright MCP (`npx -y @playwright/mcp@0.0.88 --browser chromium --headless`) para exploración interactiva? (sí/no)"
- **Hint**: Sin MCP, el recipe cubre solo suites y smokes. Si el gateway gestionado corre en contenedor, sync descarta el preset con una advertencia; para conservarlo, `[recipes.mcp-gateway.config].runtime = "local"`.

### browsers_installed

- **Required**: no
- **Type**: bool
- **Pregunta**: "¿Descargamos el Chromium de Playwright en esta máquina? (`ai-specs deps install`, pide confirmación)"
- **Hint**: Chromium es un requisito; Google Chrome del sistema no se usa. El CLI y el MCP pueden usar builds distintos. En Linux las librerías del sistema requieren sudo (`npx playwright install-deps chromium`): proponlo, no lo ejecutes. Sync informa lo que falta y nunca instala.

### mcp_override

- **Required**: no
- **Type**: string
- **Pregunta**: "¿Quieres override de browser/headless en `[mcp.playwright]`? (vacío = preset headless del recipe)"
- **Hint**: Solo aplica con `mcp = true`. Override parcial: basta `args`; `command` se hereda del preset. Ejemplo de args: `["-y", "@playwright/mcp@0.0.88", "--browser", "chromium", "--viewport-size", "1280,720"]`

## Discovery

1. Busca `playwright.config.ts|js|mjs` en la raíz o `e2e/` / `tests/`.
2. Busca scripts en `package.json` que mencionen `playwright`.
3. Propón valores; no escribas secretos.
4. Si propones `mcp = true`, confirma que el gateway no corre en contenedor (`[recipes.mcp-gateway.config].runtime`).

## TOML Target

```toml
[recipes.playwright-ui-flow]
enabled = true

[recipes.playwright-ui-flow.config]
ui_test_command = "<answer:ui_test_command>"   # omitir si vacío
ui_smoke_command = "<answer:ui_smoke_command>" # omitir si vacío
playwright_config = "<answer:playwright_config>" # omitir si vacío
# mcp = true                                   # opcional: Playwright MCP para exploración

# Opcional — solo si hay override (requiere mcp = true):
# [mcp.playwright]
# args = ["-y", "@playwright/mcp@0.0.88", "--browser", "chromium"]
```

## Post-write

- Recordar: `ai-specs sync` para materializar skills/commands/docs.
- No invocar `sync` automáticamente; requiere review humano.
- Si existe `[recipes.playwright-mcp]`, sync lo migra a `[recipes.playwright-ui-flow]` con `mcp = true`; revisa el resultado.
- Tras sync, atiende lo que informe como faltante (Node, Chromium, librerías) y las advertencias de `playwright_config`; no son fatales.

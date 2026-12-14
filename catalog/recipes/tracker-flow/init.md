# Recipe Init Contract

> Sigue este script para configurar la recipe. Pregunta cada bloque, valida la
> respuesta, y al final propón el diff a `ai-specs/ai-specs.toml` para review humano.

## Preguntas

### provider
- **Required**: no
- **Type**: string
- **Default**: `trello`
- **Enum**: `trello` | `linear` | `jinna`
- **Pregunta**: "¿Qué tracker usa este proyecto: trello, linear o jinna (OpenProject)?"
- **Nota**: cambiar de provider empieza de cero en el nuevo tracker. No se copian ni
  mueven tableros, cards ni issues entre providers.

Las preguntas siguientes dependen del provider elegido.

### board_id (provider = trello)
- **Required**: yes when provider is `trello`
- **Type**: string
- **Pregunta**: "¿Cuál es el ID del board de Trello para este proyecto?"
- **Validación**: 24 caracteres hex (formato Trello).
- **Hint**: El board ID real son 24 caracteres hex (ej: `69ec097f13e2d38ecd89a557`). **No** es el shortLink de 8 caracteres que aparece en la URL del board (`https://trello.com/b/<shortLink>/...`).
  - **Opción 1 (MCP Tool)**: Ejecuta `trello_get_active_board_info` — el campo `id` devuelve el board ID real.
  - **Opción 2 (UI de Trello)**: Board menu → More → Close board... — la URL de la página de cierre contiene el ID real.
  - **Opción 3 (API directa)**: `curl -s "https://api.trello.com/1/boards/<shortLink>?key=<key>&token=<token>"` — el campo `id` del JSON es el board ID real.

### team_key (provider = linear)
- **Required**: yes when provider is `linear`
- **Type**: string
- **Validación**: mayúsculas, `^[A-Z][A-Z0-9_]*$`.
- **Pregunta**: "¿Cuál es la clave del equipo de Linear (el prefijo de sus issues, ej. ROB para ROB-14)?"
- **Nota**: Linear se autentica con OAuth en el primer uso. No hace falta ninguna API key en `ai-specs.env`.

### project (provider = jinna)
- **Required**: no
- **Type**: string
- **Default**: `""`
- **Pregunta**: "¿Qué proyecto de OpenProject delimita los work packages? (vacío para todos)"
- **Nota**: jinna usa el MCP `jinna` de `jinna-mcp-recipe`, que debe estar habilitado aparte.

### default_list (provider = trello)
- **Required**: no
- **Type**: string
- **Default**: `In Progress`
- **Pregunta**: "¿Qué lista usar como destino por defecto? (deja vacío para `In Progress`)"

### epic_list (provider = trello)
- **Required**: no
- **Type**: string
- **Default**: `Epic`
- **Pregunta**: "¿Qué lista usar para epics? (deja vacío para `Epic`)"

## MCP Discovery

- `provider = trello`: el preset `trello` de la recipe lo declara `ai-specs sync`; no
  propongas un bloque `[mcp.trello]`. Las credenciales van en `ai-specs.env`, referenciadas
  como `$TRELLO_API_KEY` y `$TRELLO_TOKEN`. No escribas secretos en el manifest.
- `provider = linear`: el preset `linear` lo declara la recipe (`npx -y mcp-remote@0.18.3
  https://mcp.linear.app/mcp`). No hay variables de entorno que configurar.
- `provider = jinna`: la recipe no declara MCP. Verifica que `jinna-mcp-recipe` esté
  habilitada y configurada.

## TOML Target

Escribe bajo `[recipes.tracker-flow.config]`:

```toml
[recipes.tracker-flow.config]
provider = "<answer:provider>"
board_id = "<answer:board_id>"          # solo provider = trello
team_key = "<answer:team_key>"          # solo provider = linear
project = "<answer:project>"            # solo provider = jinna, si no está vacío
default_list = "<answer:default_list>"  # solo trello; omitir si es default
epic_list = "<answer:epic_list>"        # solo trello; omitir si es default
```

## Post-write

- Recordar al usuario: ejecutar `ai-specs sync` para materializar.
- No invocar `sync` automáticamente; requiere review humano.

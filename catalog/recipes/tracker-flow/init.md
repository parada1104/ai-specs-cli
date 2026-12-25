# Recipe Init Contract

> Sigue este script para configurar la recipe. Pregunta cada bloque, valida la
> respuesta, y al final propón el diff a `ai-specs/ai-specs.toml` para review humano.

## Preguntas

### provider
- **Required**: no
- **Type**: string
- **Default**: `trello`
- **Enum**: `trello` | `linear` | `jinna` | `jira`
- **Pregunta**: "¿Qué tracker usa este proyecto: trello, linear, jinna (OpenProject) o jira?"
- **Nota**: cambiar de provider empieza de cero en el nuevo tracker. No se copian ni
  mueven tableros, cards ni issues entre providers.

Las preguntas siguientes dependen del provider elegido.

### board_id (provider = trello)
- **Required**: yes when provider is `trello`
- **Type**: string
- **Pregunta**: "¿Cuál es el identificador del board de Trello para este proyecto?"
- **Validación**: shortLink de 8 caracteres, URL de board (`https://trello.com/b/<shortLink>/...`) o board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). No acepta un objectId legacy de 24 hex pelado.
- **Hint**: El MCP oficial de Trello (`https://mcp.trello.com/v1`) acepta:
  - **shortLink de 8 caracteres**: ej. `7WKHD7dO` (el segmento en `https://trello.com/b/<shortLink>/...`).
  - **URL del board**: ej. `https://trello.com/b/7WKHD7dO/mi-board`.
  - **board ARI**: ej. `ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`.
  Trello se autentica con OAuth 2.1 DCR en el primer uso. No hace falta `TRELLO_API_KEY` ni `TRELLO_TOKEN` en `ai-specs.env`.

### team_key (provider = linear)
- **Required**: yes when provider is `linear`
- **Type**: string
- **Validación**: mayúsculas, `^[A-Z][A-Z0-9_]*$`.
- **Pregunta**: "¿Cuál es la clave del equipo de Linear (el prefijo de sus issues, ej. ROB para ROB-14)?"
- **Nota**: Linear se autentica con OAuth 2.1 DCR en el primer uso (`https://mcp.linear.app/mcp`). No hace falta ninguna API key en `ai-specs.env` ni `npx`.

### project (provider = jinna)
- **Required**: no
- **Type**: string
- **Default**: `""`
- **Pregunta**: "¿Qué proyecto de OpenProject delimita los work packages? (vacío para todos)"
- **Nota**: `provider = jinna` incluye el preset MCP `jinna` directamente en `tracker-flow` (`${OPENPROJECT_BASE_URL}/mcp`, OAuth). Configura `OPENPROJECT_BASE_URL` y `OPENPROJECT_OAUTH_CLIENT_ID` (y `OPENPROJECT_OAUTH_CLIENT_SECRET` solo si la aplicación OAuth es confidencial) en `ai-specs.env` o con `ai-specs credentials set <NAME>`, y luego haz login una vez con `ai-specs mcp login jinna`. Funciona en todos los agentes.

### project_key (provider = jira)
- **Required**: yes when provider is `jira`
- **Type**: string
- **Validación**: mayúsculas, `^[A-Z][A-Z0-9_]*$`.
- **Pregunta**: "¿Cuál es la clave del proyecto de Jira (el prefijo de sus issues, ej. PROJ para PROJ-123)?"
- **Nota**: Jira usa Atlassian Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`) con OAuth 2.1 DCR. No requiere tokens estáticos en `ai-specs.env` ni `npx`.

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

- `provider = trello`: el preset `trello` de la recipe lo declara `ai-specs sync`
  (HTTP Streamable `https://mcp.trello.com/v1`, OAuth 2.1 DCR); no propongas un bloque
  `[mcp.trello]`. No hay variables de entorno ni `npx` que configurar.
- `provider = linear`: el preset `linear` lo declara la recipe (HTTP Streamable
  `https://mcp.linear.app/mcp`, OAuth 2.1 DCR). No hay variables de entorno ni `npx` que
  configurar.
- `provider = jinna`: el preset `jinna` lo declara la recipe (`${OPENPROJECT_BASE_URL}/mcp`,
  HTTP con OAuth pre-registrado).
- `provider = jira`: el preset `jira` lo declara la recipe (HTTP Streamable
  `https://mcp.atlassian.com/v2/mcp`, OAuth 2.1 DCR). No hay variables de entorno ni `npx` que
  configurar. Coexiste sin colisiones con el preset `bitbucket` de `vcs-flow`.

## TOML Target

Escribe bajo `[recipes.tracker-flow.config]`:

```toml
[recipes.tracker-flow.config]
provider = "<answer:provider>"
board_id = "<answer:board_id>"          # solo provider = trello
team_key = "<answer:team_key>"          # solo provider = linear
project = "<answer:project>"            # solo provider = jinna, si no está vacío
project_key = "<answer:project_key>"    # solo provider = jira
default_list = "<answer:default_list>"  # solo trello; omitir si es default
epic_list = "<answer:epic_list>"        # solo trello; omitir si es default
```

## Post-write

- Recordar al usuario: ejecutar `ai-specs sync` para materializar.
- No invocar `sync` automáticamente; requiere review humano.
- Si `provider = jinna`, decir al usuario que después del sync ejecute `ai-specs mcp login jinna` una vez y que quite cualquier `jinna` registrado a mano (Claude Code: `claude mcp remove --scope local jinna`).

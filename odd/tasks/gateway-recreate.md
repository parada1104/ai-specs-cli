# gateway-recreate

Minimal product fixes so `ai-specs gateway up` can apply new container mounts to a live,
CLI-managed MetaMCP whose URL is a `*.localhost` name on the scheme's default port (the
melon-alquimia case). Branch `feat/gateway-recreate` (on top of #775); ships in the next release.

## Specs

- S1 (Robert, item 137, option chosen) "Incluir fixes mínimos en esta release y aplicar en vivo: Antes de la release: `*.localhost` cuenta como local, URL sin puerto usa el puerto del esquema (80), y `gateway up --recreate` para recomponer un gateway vivo."
- S3 (Robert, scope change) "NO interesa recuperar metamcp.localhost como UI; el gateway queda en localhost:80 tal cual esta montado hoy. Cambios: 1) Saca de esta release el fix de \"*.localhost cuenta como local\" (si el worker ya lo escribio, revierte ese hunk; no ampliamos superficie). 2) Se mantienen los otros dos fixes minimos: URL sin puerto usa el puerto del esquema (80 para http), y gateway up --recreate para recomponer un gateway vivo. 3) En el paso en vivo: en vez de pelear con metamcp.localhost, la config de melon cambia url a http://localhost:80 explicito (mismo contenedor, mismo puerto publicado de hoy) + image del fork, se borra el jinna linux sin install.json, y --recreate; verificar que APP_URL/puerto publicado queden http://localhost y :80 como hoy, vault/horas/inmuebles ok. El endpoint de los bots (metamcp.localhost global) no se toca."
- S2 (item 137) "Aplica en el vivo: con el binario nuevo, corre el flujo de producto en el proyecto melon-alquimia (direnv exec melon ai-specs gateway up) para que el compose del gateway compartido gane los mounts de ai-specs-linux y del vault [...] Si gateway up reescribe credenciales en el ai-specs.env de melon, reportalo sin mostrar valores."

## Tasks

- T1 S1,S3 — Port/compose use the scheme default port (http 80, https 443) when the URL has none, and APP_URL/NEXT_PUBLIC_APP_URL omit a default port; `gateway up --recreate` regenerates the compose and runs `docker compose up -d` even when the gateway answers, after the same validations (refusal leaves the compose untouched). worker. commit on branch.
- T2 S2 — live apply in melon after release + upgrade. parent.

## Log

- L1 Item 137: "Decision de Robert (item 137): SI al ciclo completo a release del arreglo gateway-vault-mount. [...] 4) Aplica en el vivo: con el binario nuevo, corre el flujo de producto en el proyecto melon-alquimia (direnv exec melon ai-specs gateway up) para que el compose del gateway compartido gane los mounts de ai-specs-linux y del vault; verifica en logs que vault-canonical conecta y sirve tools en el namespace melon, y que global/horas e inmuebles quedan intactos. Si gateway up reescribe credenciales en el ai-specs.env de melon, reportalo sin mostrar valores. Cierra con marcador LISTO vault-release-deploy."
- L2 Evidence (read-only): melon `[recipes.mcp-gateway.config] url = "http://metamcp.localhost"`, no `image`, no `runtime`; live compose publishes `127.0.0.1:80:12008`, `APP_URL: http://localhost`, image `metamcp:ai-dev-5198258`, mounts `cache/bin:cache/bin:ro` and the unreceipted jinna linux file over the darwin path; `postgres-password` and `auth-secret` persisted files exist. Today: gateway answers (HTTP 401) → `gateway up` returns AlreadyRunning; stopped → refused as non-local URL; `Port()` maps a portless URL to 12010 (would move the published port and APP_URL).
- L3 Design (binding for T1):
  - `IsLocalURL`: unchanged (S3 dropped the `*.localhost` fix).
  - `Port(raw)`: explicit port if present; else `80` for http, `443` for https; keep `12010` only when the URL does not parse or has another scheme. The compose `ports:` line uses it. APP_URL / NEXT_PUBLIC_APP_URL render `http://localhost` when the port is 80 and `http://localhost:<port>` otherwise (byte-identical to today for every explicit non-80 port, e.g. the default `http://127.0.0.1:12010`).
  - `gateway up --recreate`: skips the "already running" early return; runs every existing validation/installation step (runtime refusals, container artifacts, managed CLI + vault, custom image availability) and refuses without writing the compose on any failure; then writes the compose and runs `docker compose -f … -p ai-specs-metamcp up -d` (compose recreates only changed services; the named pgdata volume and persisted secrets are kept); waits healthy; runs the existing admin bootstrap, which only adds missing values to ai-specs.env. Without `--recreate` behavior is unchanged. Help text and docs updated.

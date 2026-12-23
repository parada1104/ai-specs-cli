# ODD Tasks: vault-obsidian-cli — Obsidian CLI first, vault MCP optional

- **Branch:** `rparada1104/vault-obsidian-cli` (base `epic/host-deps-sin-direnv`)
- **Trello:** https://trello.com/c/h7kgrvSV (`h7kgrvSV`)
- **Mode:** `odd`

## Specs
- S1: "La vía principal es el comando oficial `obsidian`. El MCP `vault-canonical` queda apagado por defecto y se activa por configuración, como hace `playwright-ui-flow` con el suyo."
- S2: "Un proyecto que ya usa el MCP lo conserva al ejecutar `sync`."
- S3: "Configurar pide solo el vault y la carpeta del proyecto. Sin variables de entorno ni direnv en la vía del CLI. Decide dónde guardar lo que cambia por persona sin meter rutas personales en archivos versionados."
- S4: "`npx` y `CANONICAL_VAULT_PATH` se exigen solo con el MCP activo."
- S5: "Detecta y explica por separado: falta la app, versión sin CLI, CLI sin activar (Ajustes → General → Command line interface) y vault no encontrado."
- S6: "`vault-context` y los textos del brief pasan a describir el flujo con CLI: leer, buscar, crear decisiones y traspasos."
- S7: "Evalúa si un envoltorio pequeño en el binario de ai-specs que fije vault y carpeta aporta lo suficiente; si no, no lo agregues."
- S8: "La carpeta del proyecto pasa a ser una regla de la skill: dilo con claridad en la documentación, sin presentarlo como un bloqueo." and "Explica qué pasa donde no hay app de escritorio (servidor, contenedor, CI)."
- S9: "Las cinco skills de kepano quedan fijadas a un commit, se descargan una sola vez, y la falta de red no rompe `sync` si ya están en caché. `defuddle` sigue opcional."

## Tasks
- [x] T1 (S1, S3, S4) `recipe.toml`: `[config.mcp]` bool default false; `when_config` on the MCP preset, on `npx` (`mcp = "true"`) and on `obsidian` (`mcp = "false"`); `prompt = false` config fields the wizards skip
- [x] T2 (S2) sync writes `mcp = true` for a project that already used the MCP; the worktree bootstrap honours the same rule without writing
- [x] T3 (S5) `internal/obsidian`: passive and live detection, one state per cause; `ai-specs doctor` check
- [x] T4 (S3, S7) `ai-specs vault status|use|search|list|read|create`; personal vault name outside version control; configure step
- [x] T5 (S9) `ref` on recipe dep skills, shared source cache keyed by commit
- [x] T6 (S6, S8) `vault-context`, brief, README, catalog docs, CHANGELOG
- [x] T7 real-CLI check in an isolated container, temporary new and upgraded projects, `bin/SHA256SUMS`, close

## Log
- L1: "ai-specs-cli: vault-canonical-store con CLI de Obsidian obligatorio y MCP opcional. […] El éxito se mide en que activar la recipe y guardar o encontrar una nota sea simple." (full brief: Trello card `h7kgrvSV`)
- L2: Facts measured against Obsidian 1.15.1 (linux/arm64, container without network, synthetic vault): every failure except "app not running" exits 0; with the setting off the CLI prints `Command line interface is not enabled…` and exits 0; `create` on an existing path silently writes `<name> 1.md`; `content=` turns `\n` and `\t` into control characters with no escape, and keeps everything else byte for byte; a misplaced `vault=` is ignored and the active vault is used; a note written straight to disk is not readable through the CLI for a moment.
- L3: S7 decision: the wrapper is worth adding. The vault name is personal, so something outside the versioned brief has to resolve it for the agent; the same command then removes the four traps of L2 (exit code, duplicate note, altered content, wrong vault). It stays at the five verbs an agent needs; everything else goes through `obsidian` directly.
- L4: S3 decision: the project folder is shared, so it stays in `[recipes.vault-canonical-store.config].vault_scope`. The vault name goes to `<git-common-dir>/ai-specs/vault.json` (one per clone, seen by every worktree, never versioned), or `ai-specs/.internal/vault.json` (already ignored) outside git. No path is stored: the CLI resolves it.
- L5: S2 decision: absence of `mcp` alone does not prove prior use (a hand-written new manifest also lacks it). The evidence is what an earlier sync or configure left: a `vault-canonical` record in the lock's `[mcp]` tables, `CANONICAL_VAULT_PATH` in `ai-specs.env.example` or `ai-specs.env`, or a `[mcp.vault-canonical]` entry. An explicit `mcp` value is never changed.
- L6: T3 detail: when the shell cannot find `obsidian` but the app ships `obsidian-cli`, the verbs use that copy; `doctor` still warns, because an unregistered command almost always means the setting is off.
- L7: The generic dependency gate stays out of the way while `obsidian` is the only dependency in force: it would refuse to save the folder and the vault until the CLI works, and the vault step already explains what is missing.
- L8: Independent review of the diff found seven defects, all fixed: the vault step could replace the chosen vault without asking; an unrelated `obsidian-cli` next to the command could be run; ambiguous vault names were accepted; a submodule worktree did not reach its superproject's manifest; the skill was wrong about the MCP's paths; `create` misreported a half-made note; `sync-agent` read the MCP switch before its migration.
- L9: Rebased onto the epic with block A (#822). Its `ai-specs deps` and `host needs:` line looked for `obsidian` on PATH only, so an installed app with the CLI off read as "missing"; both now use the recipe's own detection (`not registered`, `without CLI`, `missing`).
- L10: Real-CLI recheck after the rebase (Obsidian 1.15.1, container without network, synthetic vaults): status, search and read work, a new project and an upgraded one sync as specified, `ai-specs deps` tells the unregistered command apart. It found one unclear error: recreating a note deleted on disk a moment before makes Obsidian number the new one; the message now says where the text went.
- L11: Rebased again after block B (#823). Sync runs the gateway migration first and the vault opt-in second; both touch separate manifest tables.
- L12: Review R1 on #824: with the gateway migration also pending, the paths that do not write the manifest rendered from the gateway's text and lost the vault opt-in. Both now compose in memory, with a test on `sync-agent` and the bootstrap. Also: `--limit` is documented as a number of notes, and an old macOS PATH entry inside the app resolves to `obsidian-cli`.
- L13: Rebased over block C (#825), which starts MCP servers with `ai-specs mcp run` and drops direnv. README, catalog and spec keep the CLI first; the MCP section takes C's rule for the path (`ai-specs.env` or credentials) and describes the launcher instead of the old `env` block.
- L14: Rebased over #827 and its macOS test fix; only the digests conflicted.

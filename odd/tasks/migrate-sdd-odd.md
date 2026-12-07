# migrate-sdd-odd

Item 103: a CLI verb plus a bundled skill that migrate planning artifacts between
SDD (OpenSpec) and ODD + plan-build-flow in both directions, safely and repeatably.

## Specs

- S1 Verb: "`ai-specs migrate --to odd|sdd --root <root>`, con `--dry-run` (plan por defecto) / `--apply`, salida legible y `--json` para el agente."
- S2 Idempotent: "sobre un árbol ya migrado no cambia nada, exit 0 y \"nothing to do\"."
- S3 Mapping: "`odd/specs` canónicas, `odd/changes/<change>/specs` deltas, `odd/tasks/<change>.md` plan (+ `## Design`); `openspec/specs`, `openspec/changes/<change>/{proposal.md,design.md,tasks.md,specs}`."
- S4 SDD→ODD: "deltas normalizados a `## ADDED Requirements`; proposal/design se funden en el plan sin perder información (lo que no tenga destino claro queda en una sección explícita del plan, nunca se descarta); se conserva el estado de las tareas (checkboxes) y el archive/histórico; el change mantiene su slug y su fase."
- S5 ODD→SDD: "`tasks.md` y `specs` (con `## Requirements`) desde el plan y los deltas; `proposal.md`/`design.md` no existen en ODD, así que se generan como esqueleto con un aviso explícito de que el usuario o el agente deben completarlos. Nunca inventar decisiones, alcance ni diseño."
- S6 Safety: "no borra nada; el layout anterior queda respaldado y la ruta se informa. Se niega con salida clara y exit distinto de 0 si: el modo del toml no coincide con el origen pedido, hay cambios sin commitear en las rutas que toca, hay artefactos del modo destino en conflicto, o la topología multi-repo no sabe repartirla. No toca credenciales, config ni el harness de gentle-ai salvo specs/tasks."
- S7 Skill: "`doctor` → plan (`--dry-run`) → mostrar qué cambia y qué no se pudo mapear → aprobación explícita del usuario → `--apply` → verificar (`doctor`, `changes next`/`status`, `gates premerge`) → reportar. Debe servir igual con Gentle Shell/gentle-ai que con otro agente."
- S8 Flow coherence: "después de migrar, lo que `sync` genere para el agente no puede seguir nombrando el modo viejo (ya vimos `worktree-new.md` nombrando `openspec/changes/` en un proyecto odd). Si sigue pasando, entra en este trabajo."
- S9 Tests: "casos Go de mapeo, ida, vuelta, idempotencia y negativas; y de punta a punta en contenedor Linux (Docker está disponible en este Mac) sobre un checkout que todavía está en SDD [...] El árbol migrado tiene que pasar `doctor`, `changes next`/`status` y `gates premerge`, y la vuelta a SDD también. Nada de tocar la instalación global: se usa el binario construido del repo."
- S10 Reference fixture (Robert's correction): "Saca un checkout desde el commit **anterior** a la migración a ODD de este repo [...] corre ahí el verbo nuevo `ai-specs migrate --to odd --apply` con el binario construido del repo [...] **Compara el resultado con el `odd/` actual de development**: rutas, nombres de change, deltas, specs canónicas, contenido del plan. Toda diferencia se explica". Cazafallas is optional.
- S11 Questions in the contract: "El verbo detecta de forma determinista los puntos que no puede decidir solo [...] y los emite como **preguntas estructuradas** en la salida (`--json`, p. ej. un array `questions[]` con id, contexto, opciones y recomendación)." "Con preguntas pendientes, `--apply` **no aplica**: sale con exit distinto de 0 o pide las respuestas explícitas (p. ej. `--answer <id>=<opción>` o un archivo de respuestas). Nada de decidir en silencio." "Cúbrelo con tests (incluido el caso \"hay pregunta pendiente ⇒ no aplica\")."

## Tasks

- T1 [S1-S6] internal/migrate engine + `ai-specs migrate` verb, help, Go tests — inline — commit: see git log
- T2 [S7] bundled skill `harness-migrate` — inline — commit: pending
- T3 [S8] mode-aware agent-facing sync output (no old-mode paths) — inline — commit: pending
- T5 [S11] structured questions[] + --answer/--answers; apply refuses with pending questions — inline — commit: pending
- T4 [S9, S10] Linux container end-to-end over a pre-ODD checkout of this repo, diff against development odd/ — inline — commit: pending

## Log

- L1 (user, verbatim): "Trabajo nuevo. El encargo completo está en .git/encargos/01-migracion-sdd-odd.md — léelo entero antes de empezar. En corto: un verbo del CLI + una skill para que el agente migre los specs entre SDD (OpenSpec) y ODD+plan-build-flow en ambos sentidos, de forma segura (plan/dry-run, respaldo, sin borrar, idempotente), con pruebas en contenedor Linux sobre un checkout que todavía está en SDD. Sin push, sin PR, sin release. Al terminar: LISTO migracion-sdd-odd"
- L2 Fixture: cazafallas main checkout has empty openspec/ dirs, no manifest, no commits; real SDD content lives in its worktree `.worktrees/level-art-direction` (change `levels-redesign`). The e2e copies it into the container and adds a manifest with mode = "openspec".
- L3 Existing `ai-specs specs migrate-to-odd` already renames canonical domains (requires mode odd first); the new verb reuses the same rename semantics.
- L4 Robert's correction (verbatim summary in .git/encargos/01-migracion-sdd-odd.md, section "Corrección de Robert"): the fixture is this repo at the commit before its ODD migration, compared with development's odd/; reconciliation questions belong to the CLI contract, the skill only carries them.
- L5 Decision (technical): ODD→SDD keeps `## ADDED Requirements` instead of rewriting it to bare `## Requirements`, because the promoter only reads ADDED/MODIFIED/REMOVED (internal/specs/delta.go ParseDeltaSpec); a bare `## Requirements` delta would promote nothing. Flagged in the report.
- L6 Decision (technical): the previous layout is moved (os.Rename, never deleted) into `<git-common-dir>/ai-specs/migrate-backup/<UTC>-to-<target>/` with a copy of ai-specs.toml, so the backup never enters the tree or a commit.
- L7 E2E (tests/e2e/migrate-sdd-odd.sh, Linux arm64 container, fixture d2ee1d9e^ = this repo before mode = "odd"): to-odd plan asks 5 questions (manifest declare, config inventory, 3 conflicts where the OpenSpec tasks.md was a bridge to an existing odd/tasks plan → merge recommended); --apply without answers exit 3 and writes nothing; applied with explicit answers; rerun "nothing to do"; doctor 0 ERROR before and after both directions; generated agent files after sync no longer name openspec/changes except the user-owned AGENTS.md that sync preserves (migrate now warns about it).
- L8 Comparison with development odd/: canonical specs byte-identical to the fixture's openspec/specs (the 53 that differ from development were all edited after the fixture); the 3 bridged plans equal development's plans plus the verbatim OpenSpec bridge (the manual migration dropped it); the command keeps the 725-file OpenSpec archive verbatim where the manual migration retired it (development has 24 later ODD archive manifests); odd/specs/sdd-artifact-store exists only in the result because development retired it later; odd/openspec-config.md is the config inventory the manual migration put in PROJECT-CONTEXT.md.
- L9 R-a (R1) blocks `changes status/next` and `gates premerge` on the migration branch: moving canonical specs from openspec/specs to odd/specs is graded as a canonical change without a delta. The gate has no exception path (internal/gates/refute.go canonicalSpecRefutation: only a delta of the change in the diff or an archived change clear it), so a verb-side "exception" would have to fabricate evidence.
- L10 User decision (verbatim): "Sobre R-a: me parece bien no tocar el gate; deja el aviso del verbo documentado en el informe." Implemented as a plan warning ("R-a: this moves N canonical spec file(s) ... The migration does not fabricate a delta or an archive to silence that rule"), relayed by the skill and documented in docs/recipes-catalog.md.

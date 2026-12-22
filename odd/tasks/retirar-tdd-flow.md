# retirar-tdd-flow (ODD)

Remove the `tdd-flow` recipe from the catalog. Branch `rparada1104/retirar-tdd-flow`, one PR against
`development`. Card: https://trello.com/c/k4uXsL8b.

## Specs

- **S1** — «La recipe desaparece del catálogo, del wizard, de la documentación y de las referencias en
  otras recipes (`playwright-ui-flow` la menciona).»
- **S2** — «Un proyecto que la tenga activa sigue funcionando al ejecutar `ai-specs sync`: se retira su
  entrada y lo materializado por ai-specs, con un aviso breve. Conserva `[project].test_command`,
  comentarios y archivos editados por el usuario.»
- **S3** — «La migración antigua desde `[recipes.tdd-flow.config].test_command` sigue funcionando para
  quien salte desde una versión previa, incluido el conflicto con valores distintos.»
- **S4** — «El manifiesto del propio repo queda sin la recipe. `ai-specs verify` no cambia de
  comportamiento.»
- **S5** — «Verifica con uso real del binario en proyectos temporales (nuevo y existente que se
  actualiza), además de los tests.»
- Out of scope: «No se reemplaza ahora: más adelante habrá una recipe de testing agéntico, fuera de este
  encargo.» Host dependencies, the gateway and environment variables belong to another worker.

## Tasks

- [x] T1 — S2, S3 — retired-recipe entry, manifest removal that keeps comments and drops bindings,
  README and command cleanup that keeps user edits
- [x] T2 — S1 — delete the recipe; update rules-audit, docs, `playwright-ui-flow` and the evals
- [x] T3 — S4 — the repo's own `ai-specs/ai-specs.toml`
- [x] T4 — S1, S2, S3 — tests, goldens and spec deltas
- [x] T5 — S5 — real-binary upgrades from v0.26.2, v0.33.1, v0.50.0 and v1.0.0, and a new project
- [x] T6 — `./tests/validate.sh` and `bin/SHA256SUMS` with go1.24.13 in a container

## Log

- **L1** — User request (verbatim): «Robert decidió eliminar `tdd-flow` del catálogo. Desde el PR #797
  lo esencial vive en el CLI (`[project].test_command`, `[project.test_commands]`, `ai-specs verify`) y
  solo queda una skill de guía. No se reemplaza ahora: más adelante habrá una recipe de testing
  agéntico, fuera de este encargo.» Precedents named by the request: `session-context` (#794) and the
  retired-recipe cleanup (#810).
- **L2** — Versions up to 0.33.x shipped a `test-runner` capability, so a manifest may hold
  `[[bindings]] recipe = "tdd-flow"`. Binding resolution refuses an unknown recipe, so sync skips and
  removes those bindings. This also applies to `session-context`.
- **L3** — An edited README stays in place. An edited `/tdd` command cannot: sync owns the agent
  command directories, so its bytes are saved to the project cache and the path is printed.
- **L4** — `recipe remove` drops the comments that follow the removed section, which belong to the next
  one. The retirement keeps them; the user-facing verb is unchanged here and is a follow-up.
- **L5** — The repo's manifest is edited by hand, as the request asks. Its lock and `AGENTS.md` never
  mentioned the recipe, so no `ai-specs sync` ran on this repo.
- **L6** — The `ui-browser-testing` non-goal that names `tdd-flow` and the `runtime-brief-rendering`
  examples that use it as a sample id stay: a delta can only change requirements, and those examples do
  not depend on the catalog.

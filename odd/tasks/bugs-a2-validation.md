# bugs-a2-validation

Endurecimiento de validación: lo que hoy se acepta en silencio y explota después.

## Specs

- **S1.** `validation.regex` que no es string, o que RE2 no compila, SHALL fallar en el parse del manifiesto con un `*ValidationError` que nombre el campo y la clave, nunca en sync.
- **S2.** `mcpEnvVarRefName` SHALL aceptar solo referencias bien formadas: llaves balanceadas y sin salto de línea final; las formas malformadas quedan literales.
- **S3.** El `id` de capability SHALL ser kebab-case, con los errores missing/empty/duplicate cubiertos por tests.
- **S4.** Un `text` o `key` no-string en `brief_fragments` SHALL ser error de parse, nunca un bullet vacío.
- **S5.** Un `[brief].render` no booleano SHALL producir un WARN explícito en el paso de render del sync raíz, no un fallback silencioso.
- **S6.** `bb` SHALL ser guidance-only en los dos mapas (deps y CLI), sin plan brew.
- **S7.** Una jinja en PATH incompatible SHALL reportarse como tal, distinguiendo «no encontrada» de «versión incompatible».
- **S8.** Los siete comportamientos anteriores SHALL quedar reflejados en las specs canónicas que los describían de otra forma.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1-S4 | Validación en el parse | worker | pending |
| T2 | S5 | WARN del render no booleano | worker | pending |
| T3 | S6 | `bb` guidance-only en deps y CLI | worker | pending |
| T4 | S7 | Incompatibilidad de jinja en PATH | worker | pending |
| T5 | S8 | Deltas de las seis specs afectadas | parent | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/schema/ -run TestValidateRecipeRejectsInvalidInput/regex` |
| S2 | `go test ./internal/sync/ -run 'TestMCPEnvVarRefName|TestMCPEnvRefsForOpencode'` |
| S3 | `go test ./internal/schema/ -run TestValidateRecipeRejectsInvalidInput/capability` |
| S4 | `go test ./internal/schema/ -run TestValidateRecipeRejectsInvalidInput/brief` |
| S5 | `go test ./internal/sync/ -run TestRenderAgentsStepWarnsOnNonBooleanBriefRender` |
| S6 | `go test ./internal/deps/ ./internal/cli/ -run 'TestResolvePlanPackageKinds|TestDepGuidance'` |
| S7 | `go test ./internal/provider/ -run TestResolveProviderDepReportsIncompatiblePath` |
| S8 | `ai-specs specs promote bugs-a2-validation --root .` |

## Log

- **L1** — Lee y ejecuta .git/encargos/08-bugs-conciliacion.md (los 18 candidatos de tu informe triageados por Robert/Cody en 3 lotes: A1 contrato/pérdida de datos, A2 endurecimiento de validación, B specs/docs honestos; un change ODD + PR por lote, sin mergear). Cierra con LISTO bugs-conciliacion o LOTE LISTO por tanda.
- **L2** — Item 6 of the brief (auto-binding log) closed as not-a-bug: `odd/specs/auto-binding/spec.md` requires silence since #671, so emitting a notice would break the merged contract. Recorded here instead of changing the spec.
- **L3** — The worker could not reach `internal/cli/recipe.go`; the duplicate `bb` → `bb-cli` mapping and `depGuidanceOnly` were fixed by the parent so S6 holds in both maps.

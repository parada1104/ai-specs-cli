# ODD Tasks: Fix the compose.go panic and the mode-wrong canonical path message

## Specs

- **S1.** Composing a delta whose canonical text differs from its normalized form (CRLF, lone CR, invalid UTF-8) never panics and never composes against mismatched offsets.
- **S2.** The `MODIFIED ... has no canonical spec to modify` blocker names the canonical tree of the active mode, `odd/specs` or `openspec/specs`, instead of always claiming `openspec/specs`.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1 | Normalize the canonical text once so the parsed offsets and the edited text are the same string | internal/specs/compose.go | fddd4ec7 |
| T2 | S2 | Thread the canonical tree label from the promoter into the blockers | internal/specs/compose.go | fddd4ec7 |
| T3 | S2 | Pass the mode's canonical label from the promote path | internal/specs/promote.go | fddd4ec7 |
| T4 | S1, S2 | Pin the regression and the odd-label message | internal/specs/compose_test.go | fddd4ec7 |

## Verification

- **S1: PASS** — `go test ./internal/specs/ -run TestComposeSurvivesCanonicalTextThatNormalizationLengthens`, exit 0
- **S2: PASS** — `go test ./internal/specs/ -run TestMissingModifiedTargetNamesTheActiveCanonicalTree`, exit 0

## Log

- **L1** — Encargo 02-followups-v0304, F3: "Los dos defectos anotados en el change ledger-t12: el panic de `compose.go:159` y el texto incorrecto de `compose.go:55` (líneas de referencia de ese momento; localízalos por el síntoma si el archivo cambió). Arreglo puntual con test de regresión para el panic."

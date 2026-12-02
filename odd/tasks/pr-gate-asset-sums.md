# ODD Tasks: Fail the PR gate when embedded assets change without regenerating bin/SHA256SUMS

## Specs

- **S1.** A pull request that changes any path under a project-declared embedded asset root, without also adding or modifying the declared sums file, is blocked by the gate with a blocker prefixed `R-c`, naming the first changed asset path and the sums file.
- **S2.** The rule is declared by the project, never hardcoded: `[recipes.plan-build-flow.config] asset_roots` (array of strings) and `asset_sums` (string) read from `ai-specs/ai-specs.toml` at the trusted base revision. A project that declares neither key is graded by no asset-sums rule.
- **S3.** A change that touches an asset root and also adds or modifies the sums file passes, and a change that touches neither passes.
- **S4.** The rule needs no network and no build: it reads the diff against the base ref the gate already resolves.
- **S5.** The message says what to regenerate and how: regenerate the declared sums file from the release build and commit it in the same commit as the asset change.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2, S4 | Add the manifest-declared asset-sums refutation that reads the diff | internal/gates/assetsums.go | 3474c97d |
| T2 | S1 | Wire the refutation into the shared diff refutations of both modes | internal/gates/refute.go | 3474c97d |
| T3 | S2 | Declare asset_roots and asset_sums for this project | ai-specs/ai-specs.toml | 3474c97d |
| T4 | S1, S3, S5 | Pin the block, the pass and the undeclared-project cases with tests | internal/gates/assetsums_test.go | 3474c97d |

## Verification

- **S1: PASS** — `go test ./internal/gates/ -run TestAssetSumsBlocksAnAssetChangeWithoutTheSums`, exit 0
- **S2: PASS** — `go test ./internal/gates/ -run TestAssetSumsIsNotGradedWhenTheProjectDeclaresNothing`, exit 0
- **S3: PASS** — `go test ./internal/gates/ -run TestAssetSumsPasses`, exit 0
- **S4: PASS** — `go test ./internal/gates/ -run TestAssetSumsBlocksAnAssetChangeWithoutTheSums`, exit 0
- **S5: PASS** — `go test ./internal/gates/ -run TestAssetSumsBlocksAnAssetChangeWithoutTheSums`, exit 0

## Log

- **L1** — Encargo 02-followups-v0304, F1: "Hoy un PR puede tocar assets embebidos (catalog/, templates/, bundled-*) sin regenerar bin/SHA256SUMS, y el fallo solo aparece al taggear el release [...] El pr-gate debe detectar en el PR que bin/SHA256SUMS no coincide con los assets embebidos del head y fallar con un mensaje accionable (qué regenerar y cómo). Debe ser determinista y no depender de red."
- **L2** — Design note: the committed digests are digests of built binaries, so a content comparison needs the four release builds and the pinned toolchain. The invariant the repository already states in bin/SHA256SUMS:17-21 is the diff pairing: an asset change and the regenerated sums live in the same commit. The gate grades that pairing.

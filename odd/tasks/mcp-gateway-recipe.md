# ODD Tasks: opt-in mcp-gateway recipe (Executor and Composio)

## Specs

- **S1.** Opt-in and inert: a project that does not enable `[recipes.mcp-gateway]` gets byte-identical generated files, and the gateway code path contributes nothing.
- **S2.** Config shape: `provider` (enum `executor`, `executor-cloud`, `composio`, `custom`, default `executor`), `url` (optional, with a per-provider default; mandatory for `custom`), `auth_env` (optional, the **name** of the environment variable that holds the credential), `server_name` (optional, default `gateway`). No credential value is ever read from or written to the manifest.
- **S3.** The recipe materializes exactly one standard `[mcp.<server_name>]` http entry (`type`, `url`, and `headers` when `auth_env` is declared) and hands it to the existing renderer; no new renderer, no duplicated per-agent logic.
- **S4.** Providers live in one table: a row names the provider, its default URL, its auth header and its auth prefix. Adding a provider is a local change to that table plus its docs row; two providers with different header shapes (Executor `Authorization: Bearer`, Composio `x-consumer-api-key`) prove the table drives the entry.
- **S5.** The project manifest wins: an `[mcp.<server_name>]` the project already declares is never overwritten, and the skip is reported.
- **S6.** Doctor: when the recipe is enabled and declares `auth_env`, a missing or empty value in `ai-specs.env` is a WARN naming the variable and the file to edit; a present value is OK; a disabled or auth-less recipe adds no check output.
- **S7.** Disabling the recipe removes only the entry this sync manages and leaves every other server, and any user-owned entry of the same name, untouched.
- **S8.** Documentation, in the repository's language: a row and a section in `docs/recipes-catalog.md`, plus the recipe's own `README.md` and skill documenting the config, how to obtain credentials for each provider (names and dashboards, never values), and the equivalent manual `[mcp.<name>]` shape for a project that does not want the recipe.
- **S9.** The catalog schema oracle (`internal/schema/testdata/schema_golden.json`) records the new recipe, and the catalog-surface tests that enumerate recipes stay consistent.
- **S10.** This change touches `catalog/`, so `bin/SHA256SUMS` is regenerated from the four release builds of this exact tree, in the same commit, with go1.24.13.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S2, S8 | Author the recipe: config fields, README and skill | catalog/recipes/mcp-gateway | 682165e5 |
| T2 | S1, S3, S4, S5 | Provider table and the entry it materializes into the existing MCP plan | internal/sync/mcpgateway.go | 682165e5 |
| T3 | S3 | Wire the entry into the one materialize call site | internal/sync/materialize.go | 682165e5 |
| T4 | S6 | Doctor check for the declared auth variable | internal/doctor | 682165e5 |
| T5 | S9 | Record the recipe in the schema oracle and the catalog-surface tests | internal/schema/testdata/schema_golden.json | 682165e5 |
| T6 | S10 | Rebuild the four assets and regenerate the trust root | bin/SHA256SUMS | 682165e5 |

## Verification

- **S1: PASS** — `go test ./internal/sync/ -run TestGatewayRecipeIsInertWithoutTheRecipe`, exit 0
- **S2: PASS** — `go test ./internal/sync/ -run TestGatewayRecipeConfigShape`, exit 0
- **S3: PASS** — `go test ./internal/sync/ -run TestGatewayRecipeRendersOneHTTPEntry`, exit 0
- **S4: PASS** — `go test ./internal/sync/ -run TestGatewayProvidersTableDrivesTheHeader`, exit 0
- **S5: PASS** — `go test ./internal/sync/ -run TestGatewayRecipeYieldsToTheManifest`, exit 0
- **S6: PASS** — `go test ./internal/doctor/ -run TestGatewayRecipeAuthEnv`, exit 0
- **S7: PASS** — `go test ./internal/sync/ -run TestGatewayRecipeDisableRemovesOnlyItsEntry`, exit 0
- **S8: PASS** — `python3 -m unittest tests.test_recipes_catalog`, exit 0
- **S9: PASS** — `go test ./internal/schema/`, exit 0
- **S10: PASS** — `bash -c 'cd dist && shasum -a 256 ai-specs-darwin-amd64 ai-specs-darwin-arm64 ai-specs-linux-amd64 ai-specs-linux-arm64 > CLI-SHA256SUMS && bash ../scripts/verify-cli-sums.sh CLI-SHA256SUMS ../bin/SHA256SUMS'`, exit 0

## Log

- **L1** — Robert: "lee y ejecuta .git/encargos/03-mcp-gateway-recipe.md (recipe opt-in mcp-gateway con soporte Executor y Composio, providers extensibles; toca catalog/, así que bin/SHA256SUMS va regenerado en el mismo PR)."
- **L2** — Product decision carried from the encargo: the recipe must serve both Executor and Composio with an extensible provider table; Executor self-hosted/local first, Composio cloud second.
- **L3** — Verified upstream facts before writing docs: Executor's MCP endpoint is `https://mcp.executor.sh/mcp` (Cloud) and `http://127.0.0.1:4312/mcp` (Local default, self-host is `<host>/mcp`), authenticated with a personal access token or the Local server key; Composio's consumer endpoint is `https://connect.composio.dev/mcp` and its header-based auth is `x-consumer-api-key` with a `ck_` consumer key from Dashboard → For You → AI Clients (or browser OAuth). Two different header shapes is why the header belongs to the provider row, not to the code.
- **L4** — Real sync validation outside the repo: built CLI, isolated `AI_SPECS_HOME` pointing at this worktree's catalog, throwaway project with the recipe enabled against a fake local endpoint. Claude `.mcp.json`, Pi `.pi/mcp.json` and Codex `.codex/config.toml` each got `gateway` with `Authorization: Bearer ${GW_TOKEN}`; doctor WARNed without the value and reported OK with it; disabling the recipe removed `gateway` from all three and left the hand-declared `mine` server untouched; `provider = "composio"` produced `x-consumer-api-key: ${GW_TOKEN}` in all three.
- **L5** — `bin/SHA256SUMS` regenerated from the four assets built out of this tree with go1.24.13 (no version bump, no release); `scripts/verify-cli-sums.sh` reports the four digests match.

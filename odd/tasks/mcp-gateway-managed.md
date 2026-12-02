# ODD Tasks: managed mode for the mcp-gateway recipe (MetaMCP registration at sync)

## Specs

- **S1.** `[recipes.mcp-gateway.config] mode` accepts `endpoint` (default) and `managed`. `endpoint` keeps the behaviour of #662 exactly; a project without the recipe, or with `mode = "endpoint"`, sees no change at all.
- **S2.** `managed` is valid only with `provider = "metamcp"`. Any other provider with `mode = "managed"` fails the sync with a clear validation error naming the pair.
- **S3.** A sync in managed mode registers every `[mcp.<name>]` of the manifest in the gateway as `<project_slug>-<name>`: STDIO carries command, args and env, HTTP carries url and headers. Global servers are **not** managed: the operator registers them and adds them to the project namespace by hand.
- **S4.** `${VAR}` placeholders in a server's `env` are resolved to their **values** at registration time, from `ai-specs.env` and the process environment. Values are stored in the gateway; they are never written to the manifest or to generated files.
- **S5.** The sync reconciles a namespace `<project_slug>` holding the project's servers plus every known global, and an endpoint `<project_slug>` with API-key auth. A re-sync updates servers, namespace membership and endpoint, and is idempotent: with nothing changed it reports zero changes.
- **S6.** Reconciliation is complete for the project's own servers, no orphans: an `[mcp.<name>]` that disappears from the manifest leaves the namespace **and its server is deleted**. Any other namespace member (a global the operator added by hand) is untouchable: reconciliation never removes or modifies it, and every namespace update carries it back.
- **S7.** In managed mode the agents receive **only** the project endpoint entry (url plus the `${<auth_env>}` header). The individual `[mcp.*]` servers are no longer rendered, and no separate global endpoint is rendered.
- **S8.** The endpoint's API key is referenced by variable **name** in `ai-specs.env`; gateway administration uses a better-auth session with email/password taken from configurable environment variable names in the recipe. An `sk_mt_...` API key does not authenticate the management API (verified against a live instance), so it is never used for it. No credential value ever reaches the manifest or a generated file.
- **S9.** Doctor reports an unreachable gateway, missing administration credentials, or a missing project endpoint, with actionable messages; it says nothing when the recipe is disabled or in `endpoint` mode.
- **S10.** Documentation: the recipe README and skill plus `docs/recipes-catalog.md` cover managed mode, the env flow (stating that resolved values are stored in the self-hosted MetaMCP database), how to bring MetaMCP up with docker compose, and the "no reverse import for now" limitation.
- **S11.** Real validation against a **disposable** self-hosted MetaMCP: one STDIO and one HTTP project server plus a global registered by hand through the API; sync; namespace, endpoint and servers verified through the API; a `tools/list` through the project endpoint showing the expected `<server>__<tool>` prefixes; an idempotent re-sync; removing a server from the manifest removes it from the namespace **and deletes it** (verified through the API); and the global keeps its membership across a re-sync and is never modified or deleted by a project deletion (verified through the API: same row, same updated timestamp). The generated `.mcp.json`, `.pi/mcp.json` and `.codex/config.toml` contain only the gateway entry.
- **S12.** `catalog/` changes, so `bin/SHA256SUMS` is regenerated from the four assets built out of this tree with go1.24.13, in the same PR.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2, S10 | Add mode, the metamcp provider row and the administration/endpoint config keys | catalog/recipes/mcp-gateway | 103edec1 |
| T2 | S3, S4, S8 | Gateway client: session auth, server reconciliation, env resolution | internal/sync/metamcp.go | 103edec1 |
| T3 | S5, S6 | Namespace and endpoint reconciliation, complete deletion | internal/sync/metamcpsync.go | 103edec1 |
| T4 | S1, S7 | Render only the project endpoint in managed mode, inert otherwise | internal/sync/mcpgateway.go | 103edec1 |
| T5 | S9 | Doctor checks for reachability, credentials and the project endpoint | internal/doctor | 103edec1 |
| T6 | S11 | Run the real validation against a disposable MetaMCP and record it | odd/tasks/mcp-gateway-managed.md | 103edec1 |
| T7 | S12 | Rebuild the four assets and regenerate the trust root | bin/SHA256SUMS | 103edec1 |

## Verification

- **S1: PASS** — `go test ./internal/sync/ -run TestGatewayManagedIsInertInEndpointMode`, exit 0
- **S2: PASS** — `go test ./internal/sync/ -run TestGatewayManagedRequiresMetamcp`, exit 0
- **S3: PASS** — `go test ./internal/sync/ -run 'TestGatewayManagedRegistersOnlyProjectServers|TestGatewayManagedPreservesForeignNamespaceMembers'`, exit 0
- **S4: PASS** — `go test ./internal/sync/ -run TestGatewayManagedResolvesEnvValues`, exit 0
- **S5: PASS** — `go test ./internal/sync/ -run TestGatewayManagedReconcilesNamespaceAndEndpoint`, exit 0
- **S6: PASS** — `go test ./internal/sync/ -run TestGatewayManagedDeletesRemovedServers`, exit 0
- **S7: PASS** — `go test ./internal/sync/ -run TestGatewayManagedRendersOnlyTheEndpoint`, exit 0
- **S8: PASS** — `go test ./internal/sync/ -run TestGatewayManagedSessionAuth`, exit 0
- **S9: PASS** — `go test ./internal/doctor/ -run TestGatewayManagedDoctor`, exit 0
- **S10: PASS** — `python3 -m unittest tests.test_recipes_catalog`, exit 0
- **S11: PASS** — `bash /tmp/gw-managed/validate-managed.sh`, exit 0
- **S12: PASS** — `bash -c 'cd dist && shasum -a 256 ai-specs-darwin-amd64 ai-specs-darwin-arm64 ai-specs-linux-amd64 ai-specs-linux-arm64 > CLI-SHA256SUMS && bash ../scripts/verify-cli-sums.sh CLI-SHA256SUMS ../bin/SHA256SUMS'`, exit 0

## Log

- **L1** — Robert: "lee y ejecuta .git/encargos/04-mcp-gateway-managed.md (modo managed: registrar los [mcp.*] en MetaMCP al sync, envs resueltas, render solo del endpoint; encadenado sobre la rama de PR #662)."
- **L2** — Product decisions carried from the encargo: providers are MetaMCP and Composio, only MetaMCP has managed mode; no gateway→toml import; one connection per agent (the project namespace includes the globals, no separate global endpoint); env values are resolved at sync so the MCPs run inside the gateway with the right environment.
- **L3** — Scope adjustment from Robert, replacing the orphan-WARN point: "la conciliación es completa — si un [mcp.*] desaparece del toml, el sync lo quita del namespace Y BORRA el server del gateway (no dejar huérfanos con WARN). Matiz para scope=global: al quitarlo de un proyecto se quita la membresía; el server global solo se borra cuando ya no es miembro de ningún namespace. Cubre ambos casos en la validación real (borrado efectivo verificado por API)."
- **L4** — Robert's first scope adjustment, replacing the orphan-WARN point: "la conciliación es completa — si un [mcp.*] desaparece del toml, el sync lo quita del namespace Y BORRA el server del gateway (no dejar huérfanos con WARN)."
- **L5** — Robert's second scope adjustment, replacing that one for globals: "el sync NO gestiona MCPs globales — ni los crea, ni los actualiza, ni los borra; se registran manualmente en MetaMCP. Elimina scope=global del alcance. [...] la recipe acepta una lista opcional de nombres (p. ej. include_globals = [\"deepwiki\"]) y lo ÚNICO que hace sync con ella es asegurar la membresía de esos servers ya existentes en el namespace del proyecto (y WARN accionable si no existen en el gateway); jamás toca el server en si. La conciliación completa (borrado incluido) aplica solo a los servers del proyecto <project>-<name>."
- **L6** — Robert's third scope adjustment: "elimina include_globals; no existe. Modelo final: sync solo gestiona los servers <project>-<name> y su membresia en el namespace del proyecto. Cualquier otro miembro del namespace (globales agregados a mano en la UI de MetaMCP) es intocable: la conciliacion NUNCA quita ni modifica miembros que no sean <project>-*."
- **L7** — Real validation ran against a disposable MetaMCP I raised with docker compose (`gw-managed` project, port 12010, own postgres volume), never against a running instance. Transcript: sync #1 reported 4 changes (2 servers + namespace + endpoint); the API showed `<project>-<name>` rows carrying the ownership marker, and a resolved env value (`GW_TEST_PREFIX=E` from `ai-specs.env`) stored in the gateway; `tools/list` through `/metamcp/gw-demo/mcp` returned `gw-demo-fake_http__echo_http` and `gw-demo-local_stdio__echo_stdio`, and a real `tools/call` answered `stdio:E:hi` — the env value the CLI resolved, used by the MCP inside the gateway. The operator then added a hand-registered server to the namespace through the API; the next sync reported 0 changes and left that member untouched. Removing `[mcp.fake_http]` produced 2 changes (namespace update + server deletion); the API then listed only `deepwiki-probe` and `gw-demo-local_stdio` as servers and namespace members, so the project server went and the operator's server stayed. `.mcp.json`, `.pi/mcp.json` and `.codex/config.toml` contained only `gateway`.
- **L8** — Two defects only the real instance exposed, both fixed here: tRPC serves queries as `GET ?input=` and refuses a POSTed query with METHOD_NOT_SUPPORTED, and the API answers endpoint rows in snake_case (`namespace_uuid`) while accepting camelCase input, which made every sync re-update the endpoint. The fake gateway in the tests now enforces both.

# ODD Tasks: guided MetaMCP install (`ai-specs gateway up` + wizard offer)

## Specs

- **S1.** `ai-specs gateway up` is idempotent: when the gateway configured in the managed recipe already answers, it changes nothing and says so, exit 0.
- **S2.** When it does not answer and the configured URL is local, the command installs and starts a CLI-managed MetaMCP: its own compose file under `<AI_SPECS_HOME>/metamcp/` with a **pinned image version**, no clone of the MetaMCP repository, and it waits until the gateway answers before continuing.
- **S3.** On a first boot it creates the administrator through the better-auth API (not MetaMCP's env bootstrap), creates the endpoint API key, and writes the variable **names and values** into the project's `ai-specs.env`, creating the file when absent and preserving what is already there. No value ever reaches the manifest, a generated file, or the command output.
- **S4.** A remote URL that does not answer produces an actionable message and no install attempt.
- **S5.** The command ends by offering the first sync, running it only with confirmation; without a TTY it prints the command instead.
- **S6.** The recipe wizard, when the chosen recipe is `mcp-gateway` with `mode = "managed"`, offers that same command after the recipe is configured: one implementation, no duplicated logic, and only the suggested command printed without a TTY.
- **S7.** The doctor's unreachable-gateway warning names the exact command `ai-specs gateway up`.
- **S8.** The recipe README and skill plus `docs/recipes-catalog.md` describe the guided flow.
- **S9.** `catalog/` changes, so `bin/SHA256SUMS` is regenerated from the four assets built out of this tree with go1.24.13, in the same PR.
- **S10.** Real validation against a **disposable** MetaMCP of my own: `gateway up` end to end (nothing running → installs, admin created, key in `ai-specs.env`, a second run is a no-op), then a managed sync against that gateway with a test MCP and a `tools/list` through the project endpoint. Robert's instance on `:12008` is never touched, and everything disposable is removed at the end.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2, S4 | The gateway installer: reachability, pinned compose, docker up, health wait | internal/gateway | 7a4b75bf |
| T2 | S3 | First-boot bootstrap: admin via better-auth, endpoint key, ai-specs.env write | internal/gateway | 7a4b75bf |
| T3 | S1, S5 | The `gateway up` verb, its flags and the first-sync offer | internal/cli | 7a4b75bf |
| T4 | S6 | Wizard offer reusing the verb | internal/cli | 7a4b75bf |
| T5 | S7, S8 | Doctor hint and docs | internal/doctor, catalog/recipes/mcp-gateway, docs/recipes-catalog.md | 7a4b75bf |
| T6 | S9, S10 | Regenerate the trust root and run the real validation | bin/SHA256SUMS | 7a4b75bf |

## Verification

- **S1: PASS** — `go test ./internal/gateway/ -run TestGatewayUpIsIdempotent`, exit 0
- **S2: PASS** — `go test ./internal/gateway/ -run TestGatewayUpInstallsALocalGateway`, exit 0
- **S3: PASS** — `go test ./internal/gateway/ -run TestGatewayUpBootstrapWritesEnvNames`, exit 0
- **S4: PASS** — `go test ./internal/gateway/ -run TestGatewayUpRefusesARemoteURL`, exit 0
- **S5: PASS** — `go test ./internal/cli/ -run TestGatewayUpOffersTheFirstSync`, exit 0
- **S6: PASS** — `go test ./internal/cli/ -run TestGatewayWizardOffersGatewayUp`, exit 0
- **S7: PASS** — `go test ./internal/doctor/ -run TestGatewayManagedDoctor`, exit 0
- **S8: PASS** — `python3 -m unittest tests.test_recipes_catalog`, exit 0
- **S9: PASS** — `bash -c 'cd dist && shasum -a 256 ai-specs-darwin-amd64 ai-specs-darwin-arm64 ai-specs-linux-amd64 ai-specs-linux-arm64 > CLI-SHA256SUMS && bash ../scripts/verify-cli-sums.sh CLI-SHA256SUMS ../bin/SHA256SUMS'`, exit 0
- **S10: PASS** — `bash /tmp/gw-guided/validate-guided.sh`, exit 0

## Log

- **L1** — Robert: "lee y ejecuta .git/encargos/06-metamcp-guided-install.md (comando gateway up + oferta en el wizard + doctor accionable; validación real con instancia desechable, sin tocar la de :12008)."
- **L2** — Product goal carried from the encargo: from the wizard to a working gateway with no manual steps; today a managed choice without a running MetaMCP only surfaces as a doctor warning.
- **L3** — Image pin: the registry publishes numbered tags (latest `2.4.22`), so the compose file pins a version instead of `latest`, per S2.
- **L4** — Real validation ran against a disposable gateway of my own (`ai-specs gateway up` on `127.0.0.1:12011`, its own compose project, Robert's `:12008` untouched). Transcript: with nothing running, `gateway up --yes --no-sync` pulled the pinned image, started the containers, created the administrator and the endpoint key, and wrote `METAMCP_ADMIN_EMAIL` (20), `METAMCP_ADMIN_PASSWORD` (32) and `GW_KEY` (70) into `ai-specs.env` with no value appearing in the output; the compose file is `0600`; a second run printed `already running … (nothing to do)`. Then `ai-specs sync` registered the project's test MCP in that fresh gateway (`3 change(s)`) and `tools/list` through `/metamcp/guided-demo/mcp` returned `guided-demo-fake_http__echo_http`, with a real `tools/call` answering `http:hi`. Containers, volume and the temporary home were removed afterwards.
- **L5** — Two findings from that run, both fixed here: the `apiKeys` procedures answer `result.data` without the success/data envelope (the bootstrap now reads both shapes), and adding the verb changes the root help, so the frozen `tests/parity/goldens/*/surface-verbs.json` help goldens were updated. The fake STDIO upstream used in the earlier validation crashes inside MetaMCP's stdio spawner (exit 1 with no child output) while the same file runs fine when invoked by hand in the container, so the validation registers its test MCP over HTTP instead; that is an upstream quirk, not a CLI path.

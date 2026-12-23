# ODD Tasks: jinna-secret-opcional

- **Branch:** `rparada1104/jinna-secret-opcional`

## Specs
- S1: The OpenProject OAuth client secret is optional: "solo dejémoslo opcional y ya: lo dejamos como parte del render pero que no falle si falta" (Robert, item 537). It is sent when set; `sync`, `doctor`, `mcp login` and `mcp run` neither fail nor warn without it (delta: `jinna-mcp-recipe`, `mcp-env-rendering`).
- S2: On `invalid_client` the login error says what to check (delta: `mcp-env-rendering`).

## Tasks
- [x] T1 (S1) `mcp run` and `mcp login` honour `env_optional`; the `jinna` preset lists the secret
- [x] T2 (S2) Advice on `invalid_client`, with the variable's name and without its value
- [x] T3 (S1, S2) Texts, CHANGELOG, spec delta, schema golden
- [x] T4 Suite in Docker and the real flow against an OpenProject 18.0.2 container

## Log
- L1: `env_optional` already silenced `sync` and `doctor`, but `mcp login` and `mcp run` ignored it, so the recipe line alone was not enough. The rule is general; only this preset uses it today.
- L2: OpenProject forces PKCE on public applications and marks a new one as confidential by default. Nothing but the login can tell which one it is, so `doctor` stays silent and the advice is in the login error.
- L3: A public application with a wrong secret is rejected too, so the advice also covers a secret that should be removed.

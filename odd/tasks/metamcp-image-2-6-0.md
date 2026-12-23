# Task: pin the MetaMCP 2.6.0 image, for amd64 and arm64

- **Branch**: `feat/metamcp-image-2-6-0` → `epic/host-deps-sin-direnv` (`development` once #826 is merged)
- **Card**: https://trello.com/c/Wg35x0zH
- **Delta**: `odd/changes/metamcp-image-2-6-0/specs/mcp-gateway/`

## Decisions

- The container pin is `ghcr.io/parada1104/metamcp:2.6.0` by the digest of its index, which publishes linux/amd64 and linux/arm64.
- `runtime = "local"` keeps commit `664d234`: v2.6.0 lacks metamcp#14, which keeps the backend on loopback, and that runtime needs it.

## Tasks

- [x] T1 Pin, preflight tests, docs, spec delta.
- [x] T2 Published image with `gateway up` end to end on arm64 and on emulated amd64, and an existing gateway moved with `--recreate`.
- [x] T3 Whether the container needs metamcp#14.
- [x] T4 Found in T2: MetaMCP reopens registration on every start. The container now carries it closed.
- [x] T5 Review of #828: whether to start open is read from the gateway's database, and a first boot that fails or is interrupted stops the container.
- [x] T6 Suite and SHA256SUMS.

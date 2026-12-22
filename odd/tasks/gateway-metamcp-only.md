# Task: mcp-gateway with MetaMCP as the only provider

- **Branch**: `feat/gateway-metamcp-only` → stacked on `feat/host-cli-deps` → `epic/host-deps-sin-direnv` (block B of 3)
- **Card**: https://trello.com/c/Wg35x0zH
- **Delta**: promoted; record in `odd/changes/archive/2026-12-22-gateway-metamcp-only/`

## Decisions (Robert)

- MetaMCP is the only provider. executor, executor-cloud, composio and custom are retired.
- A project already using one of them keeps its connection as a normal `[mcp.*]` entry, with a clear notice; `sync` never breaks.
- Container by default, with our fork's pinned image. While it is published only for arm64, amd64 fails early and explains why.
- Local install only when the user chooses it: MetaMCP from our fork, pinned to a commit (since the review of #823, the one that keeps the backend on loopback); Node, pnpm and Postgres are declared, never installed silently.
- The image pin is ready to move to version + digest once the fork publishes a multi-arch release (its `docker-publish.yml` builds amd64 and arm64 on a version tag; nobody creates that tag here).

## Checklist

- [x] T1 provider retirement and manifest migration.
- [x] T2 architecture preflight for the pinned image.
- [x] T3 `runtime = "local"` install from the pinned fork commit.
- [x] T4 docs, skill, evals, goldens.
- [x] T5 validate in containers; real binary in a new and an existing project; SHA256SUMS; specs promoted.
- [x] amd64 image verified locally (build + start), not published.
- [x] PR in `parada1104/metamcp` against `ai-dev`: lint, check-types, tests and build on every PR.

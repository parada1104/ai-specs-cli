# Task: host dependencies — detect, explain, install only on an explicit yes

- **Branch**: `feat/host-cli-deps` → `epic/host-deps-sin-direnv` (block A of 3)
- **Card**: https://trello.com/c/Wg35x0zH
- **Delta**: promoted; record in `odd/changes/archive/2026-12-22-host-cli-deps/`
- **Why**: recipes need host tools that ai-specs either did not declare, checked against the wrong thing, or reported with a misleading message.

## Decisions (Robert)

- `bb` disappears: no requirement, option, probe or guide. Bitbucket works only through its remote MCP; cleanup and `delivery sync` say what to do.
- `gh`, `glab`, `jq` are installed by ai-specs only after an explicit yes. Linux: brew, else the official binary (pinned version + pinned SHA-256) in a user folder without sudo, else apt.
- `sync` prints one line naming what is missing for the active provider/mode. It never installs.
- Docker + Compose, Node/npx and git are user requirements: declared, detected with their real minimum, guided, never installed.
- Playwright: Chromium is a requirement; the download is offered with confirmation; the MCP uses Chromium, not system Chrome; the check looks at the exact browser build each of the CLI and the MCP launches. Linux system libraries are detected and documented (sudo).

## Checklist

- [x] T1 remove `bb`; honest messages in `delivery sync` and worktree cleanup (missing CLI, missing login, Bitbucket).
- [x] T2 installers for gh/glab/jq, `ai-specs deps` verb, sync line, doctor login check, guidance-only docker/node/git.
- [x] T3 Playwright: `--browser chromium`, exact-build check, download offer, Linux libraries.
- [x] T4 real minimums (git 2.31, gh, Node 20), plan-build-flow `go build` instruction, prerequisites docs.
- [x] T5 validate in containers; real binary in a new and an existing project; SHA256SUMS; specs promoted.

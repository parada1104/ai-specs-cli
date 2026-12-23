# Task: `mcp run` from the Dock when the entry mentions `$PATH`

- **Branch**: `fix/mcp-run-path` → `epic/host-deps-sin-direnv`
- **Card**: https://trello.com/c/Wg35x0zH
- **Delta**: `odd/changes/mcp-run-path/specs/mcp-env-rendering/`

Optional findings of the second review of #825.

- [x] T1 The login shell's `PATH` is taken before the variables are resolved, so `$PATH` in `env`, `args` or a `sh -c` text has the user's directories.
- [x] T2 `PWD` and identifiers such as `JIRA_PROJECT_KEY` are not secrets.
- [x] T3 Suite, real binary with the system `PATH`, SHA256SUMS.

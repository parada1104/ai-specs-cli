# Task: Native Antigravity Agent Support

- **Card**: [b98JCuNR](https://trello.com/c/b98JCuNR)
- **Branch**: `feat/antigravity-agent-support`
- **Base**: `origin/development` (`e75acfa7`, `v0.50.0`)

## Scope

1. Register `"antigravity"` in `agentPlatformMatrix`, `doctor/platform.go`, `initwizard.go`, `hub/interactive.go`, `templates/gitignore-root.tmpl`, `templates/ai-specs.toml.tmpl`, docs, and parity goldens using the isolated plugin bundle `.agents/plugins/ai-specs/`.
2. Emit `.agents/plugins/ai-specs/plugin.json` (`{"name": "ai-specs"}`), `skills` symlink, `mcp_config.json`, and `hooks.json`, tracked in `ai-specs/.ai-specs.lock`.
3. Cleanly prune `.agents/plugins/ai-specs/` (and empty parents) on retire without touching user files elsewhere under `.agents/`.
4. Render strict Antigravity `mcp_config.json` (`command`/`args`/`env` for stdio, `url` only for Streamable HTTP); skip `oauth`, legacy `sse`, and unresolved env-ref `url` servers with non-fatal warnings.
5. Render Antigravity `hooks.json` with `ai-specs-*` keys, grouped `PreToolUse`/`PostToolUse` format, matcher translation (`write_file|edit_file`, `run_command`), and `ai-specs <gate> --format antigravity` commands.
6. Support Antigravity camelCase protojson stdin (`toolCall.name`, `toolCall.args.Path`, `toolCall.args.CommandLine`, `cwd`, `workspacePaths[0]`) and strict protojson stdout (`decision`, optional `reason`, always exit `0`) across `worktree-gate`, `plan-build-gate`, and `tracker-card-gate`.
7. Verify in Docker (`golang:1.24.13-bookworm`): `go vet`, `go test -count=1 ./...` on root and gate modules, `scripts/build-cli.sh` + `bin/SHA256SUMS` + `scripts/verify-cli-sums.sh`, `./tests/run.sh`, `./tests/evals/run.sh`, and isolated E2E check in `mktemp -d`.

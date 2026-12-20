# Archive: Native Antigravity Agent Support

- **Card**: [b98JCuNR](https://trello.com/c/b98JCuNR)
- **Branch**: `feat/antigravity-agent-support`
- **Task**: `odd/tasks/antigravity-agent-support.md`
- **Date**: `2026-12-19`

## Summary

Adds native `"antigravity"` agent support via the isolated workspace plugin bundle `.agents/plugins/ai-specs/` (`plugin.json`, `skills` symlink, `mcp_config.json`, `hooks.json`), strict MCP and hooks rendering, safe pruning on agent retirement, doctor checks, and `--format antigravity` protojson stdin/stdout contract across `worktree-gate`, `plan-build-gate`, and `tracker-card-gate`.

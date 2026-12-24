# Find out why something does not work

```bash
ai-specs doctor
```

It only reads. Fix ERROR first, then WARN; each line says what to do. After a fix run
`ai-specs sync` and `ai-specs doctor` again.

| Symptom | Usual cause |
| --- | --- |
| A change in the manifest has no effect | `ai-specs sync` was not run, or the agent was not restarted |
| New rules do not reach `AGENTS.md` | the file is `untracked` or `user_modified`: `ai-specs guide brief` |
| sync stops at `CLAUDE.md` | it is a regular file; that path must be a link to `AGENTS.md`. Move its lines as in step 6 of `ai-specs guide init` |
| An agent receives nothing | it is not in `[agents].enabled` |
| An MCP server does not start | a variable has no value, or it needs `ai-specs mcp login` |
| A gate blocks a write | it is working: read its message and choose one of its exits |

sync stops at the first failure and does not undo what it already wrote. Running it again
is safe. Edits made by the user are kept and reported; do not delete them to get a clean
report.

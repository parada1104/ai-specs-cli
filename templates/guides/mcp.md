# MCP servers

Recipes bring their own servers. For another one, declare it in
`ai-specs/ai-specs.toml`; `ai-specs sync` writes it in the format of each agent.

```toml
[mcp.example]
command = "npx"
args = ["-y", "@example/mcp-server"]
env = { EXAMPLE_TOKEN = "$EXAMPLE_TOKEN" }

[brief.mcp_descriptions]
example = "What this server is for, in one line."
```

- Write the name of the variable, never its value. A value comes from the process
  environment, then `ai-specs.env`, then `ai-specs credentials set <NAME>`. The user
  sets it; do not ask them to paste it in the chat and do not read those files.
- `ai-specs mcp login <name>` logs in, in the browser, to a server that uses OAuth. The
  user runs it. `ai-specs mcp logout <name>` forgets it.
- After sync, the agent must be restarted to see a new server.
- `ai-specs doctor` reports a missing variable or client.

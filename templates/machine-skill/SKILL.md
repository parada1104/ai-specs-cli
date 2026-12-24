---
name: ai-specs
description: Set up and operate AI Specs in a repository (ai-specs.toml, AGENTS.md, recipes, sync, doctor). Use it to start a project ("ai-specs init"), change its configuration, or diagnose it.
---

# AI Specs

`ai-specs/ai-specs.toml` is the source. `AGENTS.md` is generated from it and from
the enabled recipes by `ai-specs sync`: change the source, never the generated file.

The instructions live in the CLI, so they always match the installed version. Run the
guide for the topic and follow it:

| The user wants to | Run |
| --- | --- |
| Start using AI Specs here, or review an existing setup (argument `init`) | `ai-specs guide init` |
| Change what `AGENTS.md` says | `ai-specs guide brief` |
| Add, configure or remove a recipe | `ai-specs guide recipes` |
| Add a project skill or an external one | `ai-specs guide skills` |
| Configure an MCP server | `ai-specs guide mcp` |
| Follow a change from plan to merge | `ai-specs guide changes` |
| Move between OpenSpec and ODD | `ai-specs guide migrate` |
| Find out why something does not work | `ai-specs guide doctor` |
| Update the CLI, or choose which agents have this skill | `ai-specs guide upgrade` |

With no argument, ask what they need, or run `ai-specs guide` to list the topics.

## Always

1. Inspect, propose, wait for an explicit yes, apply, `ai-specs sync`, `ai-specs doctor`.
2. Ask with your own question tool. If you have none, or it fails, number the
   questions in the chat and end your turn.
3. An automatic or timed-out answer is never a yes. With nobody to answer, deliver the
   plan with its open questions and write nothing.
4. Never read `.env` files or credentials. Never commit unless asked.
5. Never use `--adopt-brief`, in `sync`, `init` or `sync-agent`. It hands over a hand-written `AGENTS.md`: give
   the command to the user, who runs it.
6. Talk to the user in their language.
7. Set `AI_SPECS_NO_SETUP=1` when you run `ai-specs`, and never answer the list of agents that
   `ai-specs setup` opens: the user chooses.

If the `ai-specs` command is missing, say so and offer to install it from
https://github.com/parada1104/ai-specs-cli. Do not imitate its effects by hand.

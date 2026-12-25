# Skills of the project

A skill is a procedure the agent loads only when it needs it. A rule that always applies
goes in `[brief]` instead (`ai-specs guide brief`).

## A local skill

1. Agree with the user on the steps and on when it should load.
2. Write `ai-specs/skills/<name>/SKILL.md`. Prefix the name with the project's:
   `store-release`.

   ```markdown
   ---
   name: store-release
   description: Publish a version of the store API. Trigger: when releasing or tagging a version.
   license: MIT
   metadata:
     author: store-team
     version: "1.0"
     scope: [root]
     auto_invoke:
       - "Publishing a version"
   ---

   Steps, with their commands. Then what to avoid.
   ```

   The description decides whether the agent loads it: say what it does and when. The
   `skill-creator` skill of the project has the full contract.
3. `ai-specs skills validate ai-specs/skills/<name>/SKILL.md`, then `ai-specs sync`.

Codex and Copilot do not receive the project's skills from sync today. If the team uses
them, say it, and keep in `[brief]` the line they cannot miss.

## An external skill

```bash
ai-specs skills add <git-url> --subdir <folder>   # registers [[deps]] and syncs
ai-specs skills list
ai-specs skills remove <id>
```

Read it before you add it: it is somebody else's instructions for your agent.

If names collide, the local skill wins over the recipe's, the recipe's over the external
one, and that one over the CLI's own. Never edit `ai-specs/.deps/` or the agents' skill folders: sync owns them.

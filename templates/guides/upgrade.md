# Update the CLI

```bash
ai-specs version
ai-specs upgrade --dry-run
ai-specs upgrade
```

`upgrade` changes the CLI on this machine, not the project. Ask first: other projects use
the same installation. Then, in each project the user chooses, `ai-specs sync` applies the
new version and `ai-specs doctor` checks it. A project can pin its version in `[tool]`.

## The global skill

`upgrade` also renews the copies of the `ai-specs` skill that nobody edited.

```bash
ai-specs setup                       # choose, change or remove agents, in a terminal
ai-specs setup --agents claude,pi    # the exact list, without a terminal
ai-specs setup --agents none
ai-specs setup --list
```

This list belongs to the person and the machine. The agents of a project are another
list, `[agents].enabled` in its manifest, shared with the team. Never copy one into the
other.

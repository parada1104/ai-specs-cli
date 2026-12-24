# Follow a change

These verbs matter when the project uses `plan-build-flow`, `worktree-flow`,
`tracker-flow` or `vcs-flow`. The skill of each recipe has the detail.

```bash
ai-specs changes status --root .     # phase, and what this branch owes
ai-specs changes next --root .       # the one next step
ai-specs changes target --root .     # where this branch integrates
ai-specs changes tracker --root . --link <item-id>
ai-specs verify --root .             # runs [project].test_command and records it
ai-specs changes finish --root .     # promotes and archives the specs, before the PR
ai-specs gates premerge <change> --root .   # last check before merging
```

Start with `changes next`: it names the step and whether it blocks. Report what a gate
says; never work around it. Merging and pushing need the user's explicit request.

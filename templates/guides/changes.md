# Follow a branch

These verbs matter when the project uses `worktree-flow`, `tracker-flow` or
`vcs-flow`. The skill of each recipe has the detail.

```bash
ai-specs changes status --root .     # where this branch is, from Git and the tracker
ai-specs changes next --root .       # the one next step
ai-specs changes target --root .     # where this branch integrates
ai-specs changes tracker --root . --link <item-id>
ai-specs verify --root .             # runs [project].test_command and records it
ai-specs changes prepush --root .    # reports the tracker item before a push
```

Start with `changes next`: it names the step. Report what a gate says; never work around
it. Merging and pushing need the user's explicit request.

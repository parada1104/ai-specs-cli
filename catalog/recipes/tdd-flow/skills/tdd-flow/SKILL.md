---
name: tdd-flow
description: >
  Optional, light red-green guidance. When a deterministic test exists, write it
  first (RED), make it pass (GREEN), then refactor. Run the project's declared
  [project].test_command.
license: MIT
metadata:
  author: ai-specs
  version: "2.0"
  scope: runtime
  auto_invoke:
    - "Writing or changing code that has a deterministic test"
---

# TDD Flow (light)

This skill is optional guidance, not a rule set.

- When a deterministic test exists for the behavior you are changing, prefer
  red-green: write the test first, see it fail for the right reason, make it
  pass with the smallest change, then refactor.
- Run the project's declared test command: `[project].test_command` in
  `ai-specs/ai-specs.toml` (per subrepo: `[project.test_commands]`). The runtime
  brief's Useful Commands section lists it. If it is not declared, ask how the
  project runs its tests instead of guessing.
- `ai-specs verify` runs the declared commands and records the result for HEAD.

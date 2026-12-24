## MODIFIED Requirements

### Requirement: Catalog and cache reconcile without in-project leftovers

Isolated `sync` SHALL populate CLI-bundled skills and commands through
the cache layout. It SHALL NOT leave CLI-bundled skill copies under
the temporary `ai-specs/skills/`.

#### Scenario: Bundled skills stay out of the local skill tree

- **GIVEN** isolated `sync` has run
- **WHEN** the temporary `ai-specs/skills/` directory is inspected
- **THEN** it MUST NOT contain CLI-bundled skill ids such as
  `skill-sync` or `skill-creator`
- **AND** those ids MUST resolve from the cache / bundled-skill tier

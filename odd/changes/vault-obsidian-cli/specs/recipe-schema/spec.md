# recipe-schema Delta

## ADDED Requirements

### Requirement: Pinned dep skills

A `[[provides.skills]]` entry with `source = "dep"` MAY declare `ref`, a full 40-character commit SHA. Any
other value, or `ref` on a bundled skill, SHALL be a validation error. Sync SHALL download a pinned source
once per CLI home and reuse it for every skill, project and later sync, so a sync whose pinned sources are
already cached needs no network. Without network and without a cached copy, sync SHALL fail and name the
source and the commit. An interrupted download SHALL NOT leave a source that a later sync would accept.

#### Scenario: Second sync is offline

- **GIVEN** a project whose recipe dep skills are pinned and were synced once
- **WHEN** the source repository becomes unreachable and sync runs again
- **THEN** sync succeeds and the skills are unchanged

#### Scenario: Several skills from one source

- **GIVEN** five dep skills with the same `url` and `ref`
- **WHEN** sync runs with an empty cache
- **THEN** the source is downloaded once

### Requirement: Config fields the wizards do not ask

A `[config.<field>]` MAY declare `prompt = false`. The interactive wizards SHALL skip that field and keep its
manifest value or default; `recipe configure --set` and hand edits SHALL keep working for it.

#### Scenario: Field skipped

- **GIVEN** a recipe field with `prompt = false` and a default
- **WHEN** `ai-specs configure-recipes` runs
- **THEN** no question names that field and its value is unchanged

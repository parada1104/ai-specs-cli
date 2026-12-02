# Delta for recipe-manifest-contract

## MODIFIED Requirements

### Requirement: [brief].render validation

The value of `[brief].render` MUST be a TOML boolean (`true` or `false`).
Non-boolean values (including capitalized `True`/`False` or string `"false"`)
SHALL be rejected by `ai-specs doctor` with an ERROR (check `brief-render`) reading
`[brief].render must be a boolean (true or false); got <type>` and the hint
`use true or false in lowercase`. Sync still does not reject them: a non-boolean
value falls back to the fail-safe default, managed `AGENTS.md` rendering enabled,
but the root sync step SHALL NOT stay silent: it prints
`  ! <manifest>: [brief].render must be a boolean (true or false); got <type>; brief rendering stays enabled`
on stderr and still exits 0, so an operator who never runs `doctor` learns that
the value is ignored.

#### Scenario: Lowercase boolean accepted

- **GIVEN** a manifest declaring `[brief] render = false`
- **WHEN** the manifest is validated
- **THEN** validation SHALL pass

#### Scenario: Sync warns instead of silently falling back

- **GIVEN** a manifest declaring `[brief] render = "false"` (string)
- **WHEN** `ai-specs sync` runs its root render step
- **THEN** stderr carries the `[brief].render must be a boolean` notice naming the manifest
- **AND** rendering proceeds with the fail-safe default and the command exits 0

#### Scenario: Invalid boolean rejected by doctor

- **GIVEN** a manifest declaring `[brief] render = "false"` (string)
- **WHEN** `ai-specs doctor` runs
- **THEN** doctor SHALL report an ERROR referencing `[brief].render`
- **AND** the error MUST indicate that a boolean is required

#### Scenario: Invalid boolean does not fail sync

- **GIVEN** a manifest declaring `[brief] render = "false"` (string)
- **WHEN** `ai-specs sync` runs
- **THEN** sync SHALL treat rendering as enabled
- **AND** sync SHALL NOT fail because of `[brief].render`

#### Scenario: Capitalized True rejected at parse time

- **GIVEN** a manifest file containing `render = True` (invalid TOML boolean)
- **WHEN** the manifest is parsed
- **THEN** parsing SHALL fail with a TOML decode error
- **OR** if caught by doctor, report an explicit boolean-format guidance message

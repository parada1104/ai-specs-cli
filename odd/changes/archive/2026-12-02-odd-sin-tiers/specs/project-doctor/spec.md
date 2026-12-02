## ADDED Requirements

### Requirement: Residual OpenSpec tree WARN in odd mode

`ai-specs doctor` SHALL warn, actionably, when a project resolves
`mode = "odd"` and still carries an active OpenSpec tree. The check
`openspec-residual` SHALL report WARN when `openspec/` holds an active
artifact — `openspec/config.yaml` or `openspec/config.yml`, or a change folder
under `openspec/changes/` that is not inside `openspec/changes/archive/` — and
SHALL carry the guidance that odd mode plans in `odd/tasks/<change>.md` and keeps
deltas in `odd/changes/<change>/specs/`, so the OpenSpec tree is retired rather
than edited.

A retired tree SHALL produce no finding: `openspec/README.md`, together with
`openspec/changes/archive/` and `openspec/specs/`, is inert history. A project
resolving `mode = "openspec"` SHALL never be graded by this check, and the check
SHALL write nothing to disk and SHALL NOT fail the command on its own (WARN, not
ERROR).

#### Scenario: Active config in an odd repo warns

- **GIVEN** a project with `mode = "odd"` and an `openspec/config.yaml`
- **WHEN** `ai-specs doctor` runs
- **THEN** it reports `WARN openspec-residual`
- **AND** the guidance names `odd/tasks/<change>.md` and `odd/changes/<change>/specs/`

#### Scenario: Active stale change folder in an odd repo warns

- **GIVEN** a project with `mode = "odd"` and `openspec/changes/<change>/tasks.md`
- **WHEN** `ai-specs doctor` runs
- **THEN** it reports `WARN openspec-residual` naming the stale change

#### Scenario: Retired tree is clean

- **GIVEN** a project with `mode = "odd"`, `openspec/README.md`,
  `openspec/changes/archive/<dated>-<change>/` and `openspec/specs/`
- **WHEN** `ai-specs doctor` runs
- **THEN** no `openspec-residual` finding is reported

#### Scenario: OpenSpec project is never graded

- **GIVEN** a project with `mode = "openspec"` and a live `openspec/config.yaml`
- **WHEN** `ai-specs doctor` runs
- **THEN** no `openspec-residual` finding is reported

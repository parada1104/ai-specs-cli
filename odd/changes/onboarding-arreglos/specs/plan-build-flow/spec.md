## ADDED Requirements

### Requirement: A refused second archive names the way out

When `ai-specs changes archive` or `changes finish` refuses an active change folder because an archive for that change already exists, the refusal MUST say to rename the folder to the first `<change>-rN-fixes` without an archive and to run `ai-specs changes finish <change>-rN-fixes --root .`.

#### Scenario: A review fix after the archive
- GIVEN an archived change `thing` and a new delta under `odd/changes/thing/specs/`
- WHEN `ai-specs changes finish thing --root .` runs
- THEN it refuses and names `odd/changes/thing-r1-fixes`
- AND after the rename, `ai-specs changes finish thing-r1-fixes --root .` archives it

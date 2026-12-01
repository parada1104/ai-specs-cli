# Delta for plan-build-flow

## ADDED Requirements

### Requirement: Artifact scope per repository

Plan Build SHALL resolve the root that holds its ODD artifacts from
`[project].artifact_scope` in the project manifest, with the values `root` and
`subrepo` and the default `root`. An absent, unreadable or unknown value SHALL
resolve to `root`, and an unknown value SHALL be reported as invalid rather than
silently applied. The manifest SHALL remain the centralized project configuration
and SHALL be discovered from the central superproject when a session runs inside a
submodule; discovering it MUST NOT move artifact resolution back to the superrepo.

`root` SHALL keep the pre-existing behavior unchanged: the artifact root is the
repository root the command was given. `subrepo` SHALL make the artifact root the
repository where the session runs, so a session inside a submodule reads and
writes its own `odd/tasks/<change>.md`, `odd/changes/<change>/` and
`odd/specs/<domain>/spec.md`, while a session in the superrepo keeps configuration,
recipes, dependency and `sync` fan-out work flowing through that same manifest.
Artifacts of one change SHALL NOT be read or written across repositories: a change
spanning two repositories is two changes with the same name, coordinated outside
the CLI.

Under `subrepo` scope with the topology resolved to `monorepo-submodules`, the
superrepo SHALL owe no ODD artifact for a session running in it: the pre-tool-use
artifact gate SHALL NOT block a production write there for a missing plan or change
folder, and no change artifact SHALL be synthesized for it.

#### Scenario: The default scope keeps root behavior

- GIVEN a project manifest with no `artifact_scope` key
- WHEN any artifact root is resolved
- THEN the resolved scope is `root`
- AND the artifact root is the repository root the command was given

#### Scenario: An explicit subrepo scope follows the session repository

- GIVEN a superproject manifest declaring `artifact_scope = "subrepo"`
- AND a session running inside a declared submodule of that superproject
- WHEN the pre-tool-use artifact gate looks for the active plan on branch `feat/thing`
- THEN it requires `odd/tasks/thing.md` in the submodule
- AND the manifest that declares the mode, posture and tracker configuration is still the superproject one

#### Scenario: The superrepo owes no artifact under subrepo scope

- GIVEN a superproject manifest declaring `artifact_scope = "subrepo"`
- AND a `Write` targeting a production path of the superrepo
- WHEN the pre-tool-use artifact gate runs
- THEN it exits 0 without requiring a plan or a change folder

#### Scenario: An unknown scope value is reported, not applied

- GIVEN the manifest declares `artifact_scope = "workspace"`
- WHEN the artifact scope is resolved
- THEN the resolved scope is `root`
- AND the invalid declared value is reported as an error

#### Scenario: A standalone repository is unaffected

- GIVEN a standalone repository whose manifest declares `artifact_scope = "subrepo"`
- WHEN the artifact root is resolved
- THEN the artifact root is that repository root
- AND no superproject or subrepo is inferred

### Requirement: Subrepo artifact scaffold on sync

With `artifact_scope = "subrepo"` and the topology resolved to
`monorepo-submodules`, `sync` SHALL keep distributing derived configuration from
the superproject and SHALL ensure each declared subrepo target carries a usable
`odd/` tree (`odd/specs`, `odd/tasks`, `odd/changes`) when it is missing. The
scaffold SHALL NOT copy or duplicate the superproject's canonical specs: the
canonical specs of a repository live in that repository. An existing subrepo
`odd/` tree SHALL be left byte-identical.

#### Scenario: Each subrepo target gets its own odd tree

- GIVEN a superproject declaring `artifact_scope = "subrepo"` and two subrepo targets
- WHEN `sync` materializes the targets
- THEN each target has `odd/specs`, `odd/tasks` and `odd/changes`
- AND no canonical spec from the superproject is copied into them

#### Scenario: An existing odd tree is untouched

- GIVEN a subrepo target that already carries `odd/specs/thing/spec.md`
- WHEN `sync` runs
- THEN that file is byte-identical afterward

#### Scenario: Default scope scaffolds nothing

- GIVEN a project manifest with no `artifact_scope` key
- WHEN `sync` materializes its targets
- THEN no `odd/` tree is created in a target

### Requirement: Sibling change name reporting

`changes status` SHALL report, without blocking, a change whose name exists in
more than one repository of the workspace: when the resolved change name also
appears as `odd/tasks/<change>.md` or `odd/changes/<change>/` in another subrepo
of the same superproject, the command SHALL add a note naming the sibling
repositories and SHALL expose the same fact in its JSON report. The report MUST
NOT change the exit code, block the change, or create any artifact.

#### Scenario: The same change name in two subrepos is reported

- GIVEN subrepos `apps` and `api` of the same superproject
- AND `odd/tasks/thing.md` exists in both
- WHEN `changes status` runs for `thing` in `apps`
- THEN the report notes `thing` in `api`
- AND the exit code is unchanged by that note

#### Scenario: No sibling report without a sibling artifact

- GIVEN only one subrepo carries `thing`
- WHEN `changes status` runs there
- THEN no sibling note is emitted

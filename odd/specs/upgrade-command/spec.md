# upgrade-command Specification

## Purpose

Define the behavior of `ai-specs upgrade`, a first-class CLI command that detects the current installation channel, validates pre-flight conditions, fast-forwards the global checkout safely, and reports the result.

## Requirements

### Requirement: Command availability and help

The system SHALL expose `ai-specs upgrade [--dry-run] [--force] [-v|--verbose]` as a top-level subcommand implemented by `internal/upgrade`. An unknown argument MUST print `Unknown argument: <arg>` and the usage on stderr and exit 2.

#### Scenario: Help lists upgrade
- **GIVEN** the CLI is installed
- **WHEN** a user runs `ai-specs help`
- **THEN** the help output MUST list `upgrade` as an available command
- **AND** the description MUST identify it as an update command for the global installation

#### Scenario: Upgrade accepts dry-run flag
- **GIVEN** a valid global installation exists
- **WHEN** a user runs `ai-specs upgrade --dry-run`
- **THEN** the command MUST print what would change without mutating the repository
- **AND** the exit code MUST be 0

### Requirement: Detection of a valid global install

The system SHALL classify the installation, in order: `AI_SPECS_HOME` is set; the entry `~/.local/bin/ai-specs` is a regular executable file (not a symlink) that is the running binary, which is a binary install; otherwise the resolved path of the running `ai-specs` binary lies inside `~/.ai-specs`, `AI_SPECS_HOME` equals `~/.ai-specs`, `~/.ai-specs/.git` exists, and `~/.local/bin/ai-specs` is a symlink resolving into `~/.ai-specs`, which is a legacy install.

#### Scenario: Valid legacy install detected
- **GIVEN** `AI_SPECS_HOME` is set to `~/.ai-specs`
- **AND** `~/.ai-specs/.git` exists
- **AND** `~/.local/bin/ai-specs` is a symlink resolving into `~/.ai-specs`
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST identify the installation as the stable global channel
- **AND** the command MUST proceed to pre-flight checks

#### Scenario: Binary install detected
- **GIVEN** `AI_SPECS_HOME` is set to `~/.ai-specs`
- **AND** `~/.local/bin/ai-specs` is a regular executable file that is the running binary
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST identify the installation as a binary install
- **AND** it MUST NOT require `~/.ai-specs/.git` or the symlink checks

#### Scenario: Binary install with a mismatched home aborts
- **GIVEN** a binary install and `AI_SPECS_HOME` not equal to `~/.ai-specs`
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST abort with exit code 1 naming both paths and recommending `install.sh`

#### Scenario: Missing or broken install detected
- **GIVEN** `AI_SPECS_HOME` is unset or empty
- **OR** `~/.ai-specs/.git` does not exist
- **OR** `~/.local/bin/ai-specs` is missing, not a symlink, or resolves outside `~/.ai-specs`
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST abort with an explicit error message describing the broken installation
- **AND** the error message MUST recommend re-running `install.sh`
- **AND** the exit code MUST be non-zero

### Requirement: Dev channel protection

The system MUST refuse to upgrade installations that live outside the standard global path (`~/.ai-specs`), including `ai-specs-dev` checkouts and any local development clones, to prevent accidental mutation of a developer's working tree.

#### Scenario: Dev channel detected and protected
- **GIVEN** the resolved `ai-specs` binary lives outside `~/.ai-specs` (for example, a symlink to `ai-specs-dev/bin/ai-specs` or a local clone)
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST abort with an explicit message identifying the non-standard installation path
- **AND** the message MUST instruct the user to pull manually with `git pull` in the correct directory
- **AND** the command MUST NOT mutate any git repository
- **AND** the exit code MUST be non-zero

### Requirement: Pre-flight checks

For a legacy install, the system SHALL verify that the target repository is on a branch that can fast-forward to `origin/main`, that `origin/main` is reachable, and that the working tree is clean. A dirty working tree MUST block the upgrade unless `--force` is passed. A tree whose only changes are file-mode differences MUST NOT block: the command restores the modes with `git checkout -- .`, except under `--dry-run`, which writes nothing. A binary install does not run the working-tree check.

#### Scenario: Dirty working tree blocks upgrade
- **GIVEN** a valid global installation
- **AND** the working tree contains uncommitted changes
- **AND** the user did not pass `--force`
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST abort with an explicit message listing the dirty state
- **AND** the message MUST suggest using `--force` or stashing the changes
- **AND** the command MUST NOT pull or mutate the repository
- **AND** the exit code MUST be non-zero

#### Scenario: Dirty working tree with force flag
- **GIVEN** a valid global installation
- **AND** the working tree contains uncommitted changes
- **AND** the user passed `--force`
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST print a warning about the dirty tree
- **AND** the command MAY proceed with the fast-forward pull
- **AND** the exit code on success MUST be 0

### Requirement: Fast-forward upgrade

The system SHALL perform the upgrade by fetching `main` from `origin` into `origin/main` and merging it with `--ff-only`. If a fast-forward is not possible, the command MUST abort with actionable guidance.

#### Scenario: Successful fast-forward upgrade
- **GIVEN** a valid global installation on a branch behind `origin/main`
- **AND** the working tree is clean
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST fetch `main` from `origin` into `origin/main`
- **AND** the command MUST execute `git merge --ff-only origin/main`
- **AND** on success the command MUST print a summary of the upgrade
- **AND** the exit code MUST be 0

#### Scenario: Non-fast-forward blocked
- **GIVEN** a valid global installation
- **AND** the local branch has diverged from `origin/main` such that `--ff-only` would fail
- **WHEN** `ai-specs upgrade` runs
- **THEN** the merge MUST NOT be attempted with `--no-ff` or any other fallback
- **AND** the command MUST abort with an explicit message explaining the divergence
- **AND** the message MUST recommend manual resolution or a fresh `install.sh`
- **AND** the exit code MUST be non-zero

### Requirement: Dry-run mode behavior

The system SHALL support `--dry-run` to preview the upgrade without modifying the working tree or installed files. In dry-run mode, the command MUST perform all read-only detection and pre-flight checks and print the expected change, but MUST NOT merge or otherwise mutate the working tree. For a legacy install the command MAY fetch `origin/main`, which only moves `refs/remotes/origin/main`, so the preview reports the real target version; a failed fetch MUST abort with exit code 4.

#### Scenario: Dry-run previews the upgrade
- **GIVEN** a valid legacy installation that is behind `origin/main`
- **WHEN** `ai-specs upgrade --dry-run` runs
- **THEN** the command MUST perform detection and pre-flight checks
- **AND** the command MUST print `Dry-run: no changes will be made.`, `Current version: <A>` and `Target version:  <B>`
- **AND** the command MUST NOT merge or write to the working tree
- **AND** the exit code MUST be 0

#### Scenario: Binary dry-run installs nothing
- **GIVEN** a binary install
- **WHEN** `ai-specs upgrade --dry-run` runs
- **THEN** the command MUST NOT fetch, merge, download or replace anything
- **AND** it MUST print `Dry-run: no changes will be made.` and the current version
- **AND** the exit code MUST be 0

### Requirement: Post-upgrade version verification

After a successful pull, the system SHALL verify that the upgraded checkout reports a different version than before and print a clear old-to-new version diff.

#### Scenario: Version diff printed after upgrade
- **GIVEN** a successful fast-forward upgrade from version `A` to version `B`
- **WHEN** the pull completes
- **THEN** the command MUST read the new version from the repository
- **AND** the command MUST print the old version `A` and the new version `B`
- **AND** if `A` equals `B`, the command MUST print a message stating that the installation was already up to date
- **AND** the exit code MUST be 0

### Requirement: Symlink integrity check

For a legacy install, after a successful pull, the system SHALL verify that the symlink at `~/.local/bin/ai-specs` still resolves to `bin/ai-specs` inside the upgraded checkout. If the symlink is broken or points elsewhere, the command MUST warn the user and recommend running `install.sh`.

#### Scenario: Symlink remains valid after upgrade
- **GIVEN** a successful fast-forward upgrade
- **AND** `~/.local/bin/ai-specs` was a valid symlink before the upgrade
- **WHEN** post-upgrade verification runs
- **THEN** the command MUST confirm the symlink still resolves to `~/.ai-specs/bin/ai-specs`
- **AND** the confirmation MUST be printed as part of the upgrade summary

#### Scenario: Symlink broken after upgrade
- **GIVEN** a successful fast-forward upgrade
- **AND** `~/.local/bin/ai-specs` no longer resolves to `~/.ai-specs/bin/ai-specs` after the pull (for example, because the file was renamed)
- **WHEN** post-upgrade verification runs
- **THEN** the command MUST emit a warning
- **AND** the warning MUST recommend re-running `install.sh` to repair the symlink
- **AND** the command MUST exit non-zero

### Requirement: Compact upgrade output by default

`ai-specs upgrade` SHALL NOT forward raw `git` output to the terminal in its
default mode. Each mutating step SHALL print exactly one labelled progress line.

Output discipline SHALL match the established `run_step` contract already used
by `ai-specs sync` (`runStep` in `internal/sync/step.go`), implemented for upgrade by `runStep` in
`internal/upgrade/upgrade.go`.

#### Scenario: Successful upgrade prints no git transfer log
- **WHEN** `ai-specs upgrade` fast-forwards from one version to another
- **THEN** no `remote:` counting lines, transfer progress, or fast-forward
  diffstat appear
- **AND** one labelled line is printed per mutating step

#### Scenario: Verbose restores full detail
- **WHEN** `ai-specs upgrade -v` (or `--verbose`) runs
- **THEN** the complete unfiltered `git` output is printed

#### Scenario: A failing step always prints everything
- **WHEN** any step exits non-zero
- **THEN** that step's full captured stdout and stderr are printed regardless of
  verbosity
- **AND** the existing exit code for that failure is preserved unchanged

#### Scenario: Safety behavior is unchanged
- **WHEN** the installation is a dev checkout, the tree is dirty, or the local
  branch has diverged
- **THEN** the abort message and exit code are exactly what they were before
  this change

### Requirement: Version crossing summary

On a successful upgrade that changes the version, `ai-specs upgrade` SHALL
summarize what the user crossed, sourced from `CHANGELOG.md` in the upgraded
checkout.

#### Scenario: Single version step
- **WHEN** the upgrade moves from `0.21.0` to `0.22.0`
- **THEN** the summary covers the `0.22.0` entry

#### Scenario: Multiple versions crossed
- **WHEN** the upgrade moves from `0.19.0` to `0.22.0`
- **THEN** the summary covers `0.20.0`, `0.20.1`, `0.21.0` and `0.22.0`
- **AND** entries are ordered newest first

#### Scenario: Already up to date
- **WHEN** the installation is already at the target version
- **THEN** no summary is printed and the existing up-to-date message is
  preserved

#### Scenario: Changelog is unreadable
- **WHEN** `CHANGELOG.md` is missing, unparseable, or has no matching section
- **THEN** the upgrade still succeeds
- **AND** the plain `Upgraded: <old> -> <new>` line is printed
- **AND** no traceback or parser error reaches the user

### Requirement: Version-keyed upgrade notices

A release MAY declare post-upgrade actions. Notices SHALL be authored in
`CHANGELOG.md` under the version they belong to, in a subsection titled
`### Upgrade notes`.

`ai-specs upgrade` SHALL replay the notices of every version in the crossed
range, ordered oldest first, so that instructions are applied in release order.

Notices SHALL be unconditional prose. `ai-specs upgrade` operates on the global
installation and has no consumer project in scope, so a notice SHALL NOT express
project-dependent conditions and SHALL NOT be evaluated, templated, or executed.
Project-dependent guidance belongs to `ai-specs doctor`.

#### Scenario: Crossing a version that declares a notice
- **WHEN** the upgrade crosses a version whose changelog entry has an
  `### Upgrade notes` subsection
- **THEN** that notice text is printed under a clearly separated heading
- **AND** it is visually distinguishable from the version summary

#### Scenario: Notices replay in release order across multiple versions
- **WHEN** the upgrade crosses several versions and more than one declares a
  notice
- **THEN** every such notice is printed
- **AND** they appear oldest version first

#### Scenario: No notice declared
- **WHEN** no crossed version declares an `### Upgrade notes` subsection
- **THEN** no notice section is printed and no placeholder appears

#### Scenario: Notices are never suppressed by compact mode
- **WHEN** `ai-specs upgrade` runs without `--verbose`
- **THEN** declared notices are still printed in full

#### Scenario: A notice is not executed
- **WHEN** a notice contains a command such as `ai-specs sync`
- **THEN** the command is displayed as text and is never run by `upgrade`

### Requirement: Narrowed global installation

The global installation SHALL NOT materialize subtrees that the CLI does not
read at runtime. `openspec/`, `tests/`, `.github/` and `tmp/` SHALL be excluded
from the working tree of `~/.ai-specs`.

Narrowing SHALL use a partial clone (`--filter=blob:none`) with a cone-mode
sparse checkout. Narrowing SHALL NOT use a shallow clone, because
`ai-specs upgrade` depends on `git merge-base --is-ancestor` for its divergence
guard.

#### Scenario: Fresh install is narrowed
- **WHEN** `install.sh` provisions a new installation on a Git that supports
  partial clone and cone-mode sparse checkout
- **THEN** `openspec/`, `tests/`, `.github/` and `tmp/` are absent from the
  working tree
- **AND** every path the CLI reads at runtime is present

#### Scenario: Upgrade does not narrow
- **WHEN** `ai-specs upgrade` runs against an installation that was cloned in
  full
- **THEN** the checkout is left as it is

#### Scenario: Full commit history is preserved
- **WHEN** an installation has been narrowed
- **THEN** `git merge-base --is-ancestor HEAD origin/main` still resolves
  correctly
- **AND** the divergence guard behaves identically to a full clone

#### Scenario: Unsupported Git falls back
- **WHEN** the available Git does not support `--filter=blob:none` or cone-mode
  sparse checkout
- **THEN** the installation is provisioned as a full checkout
- **AND** install succeeds

#### Scenario: Narrowing failure never blocks an install
- **WHEN** narrowing fails for any reason
- **THEN** a warning is emitted
- **AND** the install completes successfully with the checkout left usable

### Requirement: Binary install upgrade

For a binary install, `ai-specs upgrade` SHALL refresh the checkout when `~/.ai-specs/.git` exists, then install the release asset for the platform (`ai-specs-<os>-<arch>`) as the regular executable `~/.local/bin/ai-specs`. The asset's SHA-256 MUST match the digest committed in `~/.ai-specs/bin/SHA256SUMS` before anything is replaced, and the replacement MUST be atomic. When the checkout has `origin/main` and `HEAD` is not an ancestor of it, the command MUST abort with exit code 3. In a real upgrade the checkout is fetched (`fetching origin/main`) and fast-forwarded with `--ff-only`; a failed fetch or merge MUST abort with exit code 4. A missing digest for the asset MUST abort with exit code 1 without touching the installed binary. A failed download or verification MUST abort with exit code 4 leaving the installed binary intact. After a successful install the launcher copy `$AI_SPECS_HOME/dist/ai-specs` MUST be refreshed; a failure there MUST exit with code 5.

#### Scenario: Verified asset replaces the binary
- **GIVEN** a binary install and a release asset whose digest matches `bin/SHA256SUMS`
- **WHEN** `ai-specs upgrade` runs
- **THEN** `~/.local/bin/ai-specs` MUST be replaced by the asset
- **AND** the command MUST print `Upgraded: <old> -> <new>`, or `Already up to date (version <v>).` when the version is unchanged
- **AND** the exit code MUST be 0

#### Scenario: Unverifiable asset is never installed
- **GIVEN** a binary install and a downloaded asset whose digest does not match
- **WHEN** `ai-specs upgrade` runs
- **THEN** the installed binary MUST be left unchanged
- **AND** the exit code MUST be 4

#### Scenario: No committed digest means no install
- **GIVEN** a binary install and a `bin/SHA256SUMS` without a digest for the platform asset
- **WHEN** `ai-specs upgrade` runs
- **THEN** the command MUST abort with exit code 1 naming the asset
- **AND** the installed binary MUST be left unchanged

# Delta for jinna-mcp-recipe

## MODIFIED Requirements

### Requirement: Select and verify the provider release

The GitHub installer MUST use HTTPS, bounded requests, and the allowlisted repository only. It MUST select a non-draft, non-prerelease stable release under the declared policy.

For the host target it MUST derive the expected artifact name exactly as follows, where `<tag>` is the release tag verbatim (the leading `v` included):

- `jinna_<tag>_linux_amd64.tar.gz`;
- `jinna_<tag>_linux_arm64.tar.gz`;
- `jinna_<tag>_darwin_amd64.tar.gz`;
- `jinna_<tag>_darwin_arm64.tar.gz`;
- `jinna_<tag>_windows_amd64.zip`.

It MUST require the matching `SHA256SUMS` entry, compare the downloaded archive digest using SHA-256, and reject malformed, missing, duplicated, or mismatched entries. It MUST not accept a user-supplied arbitrary URL or filename.

#### Scenario: Correct host artifact is selected

- **Given** the latest stable release lists all supported provider artifacts
- **And** the host maps to `darwin/arm64`
- **When** the installer resolves the release
- **Then** it MUST select `jinna_<tag>_darwin_arm64.tar.gz`
- **And** it MUST not select a different architecture, prerelease, or draft asset.

#### Scenario: Unsupported platform is rejected

- **Given** the host is not one of the five supported target pairs
- **When** installation is requested
- **Then** the installer MUST not download or execute an artifact
- **And** it MUST report the supported targets and a manual guidance URL.

#### Scenario: Checksum mismatch is rejected

- **Given** the selected archive's digest differs from its `SHA256SUMS` entry
- **When** verification runs
- **Then** the archive MUST be deleted or quarantined before extraction
- **And** no binary MUST be executed or installed
- **And** the prior provider installation MUST remain unchanged.

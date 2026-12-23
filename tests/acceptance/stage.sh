#!/usr/bin/env bash
# stage.sh <dir> [arch...] — what a new user downloads, built from this tree:
#   <dir>/src.git     the repository install.sh clones, on branch main
#   <dir>/release/    the release binaries for linux/<arch> (default: this machine's)
#   <dir>/old.git, <dir>/old-release/   the same for the last published version, taken
#                     from its tag and its release page, to upgrade from it
#
# The tree gets the next version number when it still has the published one: upgrade
# compares versions, and a release always changes it.
#
# The tree is the working tree (tracked and new files), or the commit SOURCE_REF: the
# way to see a scenario fail on the code from before a fix. bin/SHA256SUMS keeps its
# real header and gets the digests of the binaries built here: between releases the
# committed digests may be older than the code, and the release workflow is what
# compares them.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT="$1"
shift
if [ $# -eq 0 ]; then
    case "$(uname -m)" in arm64 | aarch64) set -- arm64 ;; *) set -- amd64 ;; esac
fi

if [ -n "$(ls -A "$OUT" 2>/dev/null)" ]; then
    echo "stage.sh: $OUT is not empty; give it a new directory" >&2
    exit 1
fi
mkdir -p "$OUT/src" "$OUT/old" "$OUT/release" "$OUT/old-release"
cd "$ROOT"
if [ -n "${SOURCE_REF:-}" ]; then
    git archive "$SOURCE_REF" | tar -xf - -C "$OUT/src"
else
    git ls-files -z --cached --others --exclude-standard |
        while IFS= read -r -d '' path; do
            if [ -e "$path" ] || [ -L "$path" ]; then printf '%s\0' "$path"; fi
        done | tar --null -T - -cf - | tar -xf - -C "$OUT/src"
fi

old_tag="$(git describe --tags --abbrev=0 --match 'v[0-9]*')" ||
    { echo "stage.sh: no release tag here; fetch the tags (git fetch --tags)" >&2; exit 1; }
git archive "$old_tag" | tar -xf - -C "$OUT/old"
if [ "$(cat "$OUT/src/VERSION")" = "${old_tag#v}" ]; then
    echo "${old_tag#v}" | awk -F. -v OFS=. '{ $NF++; print }' >"$OUT/src/VERSION"
fi

sums="$OUT/src/bin/SHA256SUMS"
for arch in "$@"; do
    asset="ai-specs-linux-$arch"
    (cd "$OUT/src" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
        go build -trimpath -buildvcs=false -o "$OUT/release/$asset" ./cmd/ai-specs)
    digest="$( (sha256sum "$OUT/release/$asset" 2>/dev/null || shasum -a 256 "$OUT/release/$asset") | cut -d' ' -f1)"
    awk -v asset="$asset" -v digest="$digest" \
        '$1 !~ /^#/ && $2 == asset { print digest "  " asset; next } { print }' "$sums" >"$sums.new"
    mv "$sums.new" "$sums"
    grep -q "^$digest  $asset$" "$sums" || { echo "stage.sh: no digest line for $asset" >&2; exit 1; }
    curl -fsSL --retry 3 -o "$OUT/old-release/$asset" \
        "https://github.com/parada1104/ai-specs-cli/releases/download/$old_tag/$asset"
done

# repo <tree> <git args>: src.git, with that directory as its working tree.
repo() {
    local tree="$OUT/$1"
    shift
    git --git-dir="$OUT/src.git" --work-tree="$tree" -c user.name=stage -c user.email=stage@example.invalid "$@"
}
git init -q --bare "$OUT/src.git"
repo src config core.bare false
# A background gc would still be moving objects while the caller copies them.
repo src config gc.auto 0
repo src config maintenance.auto false
# Like GitHub: serve the installer's partial clone.
repo src config uploadpack.allowFilter true
repo src config uploadpack.allowAnySHA1InWant true
repo src symbolic-ref HEAD refs/heads/main
repo old add -A -f
repo old commit -qm "$old_tag"
repo src config core.bare true
cp -R "$OUT/src.git" "$OUT/old.git"
repo src config core.bare false
repo src add -A -f
repo src commit -qm "tree under test"
repo src config core.bare true
rm -rf "$OUT/src" "$OUT/old"

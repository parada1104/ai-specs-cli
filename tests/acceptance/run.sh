#!/usr/bin/env bash
# run.sh [image...] — run new-user.sh in a clean container of each system.
#
#   bash tests/acceptance/run.sh                    every supported system
#   bash tests/acceptance/run.sh ubuntu:22.04       one of them
#   ONLY=WT-1,WT-2 bash tests/acceptance/run.sh debian:12
#   SOURCE_REF=<commit> bash tests/acceptance/run.sh debian:12     that commit's product
#
# Needs Docker and Go. The architecture is this machine's: CI runs it once on amd64
# and once on arm64. Containers run one at a time and are removed at the end.
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ $# -gt 0 ] || set -- ubuntu:20.04 ubuntu:22.04 ubuntu:24.04 ubuntu:26.04 debian:12 debian:13

# STAGE: a directory stage.sh already filled.
STAGE="${STAGE:-}"
if [ -z "$STAGE" ]; then
    STAGE="$(mktemp -d)"
    trap 'rm -rf "$STAGE"' EXIT
    bash "$HERE/stage.sh" "$STAGE" || exit 1
fi

# As root: only what the README asks for (git, and curl to download).
# shellcheck disable=SC2016 # expanded inside the container
PREPARE='set -e
export DEBIAN_FRONTEND=noninteractive
{ apt-get update -qq && apt-get install -y -qq --no-install-recommends git curl ca-certificates; } >/tmp/apt.log 2>&1 ||
    { tail /tmp/apt.log; exit 1; }
useradd -m -s /bin/bash newuser
cp -R /stage /srv/ai-specs && cp -R /acceptance /srv/acceptance && chown -R newuser /srv/ai-specs
exec su - newuser -c "ONLY=$ONLY bash /srv/acceptance/new-user.sh"'

failed=""
for image in "$@"; do
    echo
    echo "== $image ($(uname -m))"
    if ! docker run --rm --init --memory 1g --cpus 2 -e ONLY="${ONLY:-}" \
        -v "$STAGE:/stage:ro" -v "$HERE:/acceptance:ro" "$image" bash -c "$PREPARE"; then
        failed="$failed $image"
    fi
done

echo
if [ -n "$failed" ]; then
    echo "acceptance: FAILED on:$failed"
    exit 1
fi
echo "acceptance: passed on $# system(s)"

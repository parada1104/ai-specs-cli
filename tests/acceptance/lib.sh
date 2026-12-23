# Shared by the acceptance scenarios. A scenario is a function; `scenario` runs it
# in a subshell, prints one PASS/FAIL line with its id from docs/acceptance.md and
# keeps going, so one failure never hides the ones after it.
# shellcheck shell=bash

SCENARIOS_FAILED=""
SCENARIOS_KNOWN=""
SCENARIOS_RUN=0

# scenario <id> <function> <title> [known failure]
# With a fourth argument the scenario is expected to fail for that reason, which has
# to be written in docs/acceptance.md too. It does not fail the run, and the day it
# passes it does, so that the mark is removed. Never mark a high-severity failure.
scenario() {
    local id="$1" fn="$2" title="$3" known="${4:-}" log rc
    if [ -n "${ONLY:-}" ] && [[ ",$ONLY," != *",$id,"* ]]; then return 0; fi
    SCENARIOS_RUN=$((SCENARIOS_RUN + 1))
    log="$(mktemp)"
    # `|| rc=` would switch off the errexit the scenarios rely on.
    set +e
    (set -eu; trap 'echo "stopped at line $LINENO: $BASH_COMMAND"' ERR; set -E; "$fn") >"$log" 2>&1
    rc=$?
    if [ "$rc" -eq 0 ] && [ -n "$known" ]; then
        printf 'FAIL  %s  %s\n    | it passes now: remove its known-failure mark (%s)\n' "$id" "$title" "$known"
        SCENARIOS_FAILED="$SCENARIOS_FAILED $id"
    elif [ "$rc" -eq 0 ]; then
        printf 'PASS  %s  %s\n' "$id" "$title"
    elif [ -n "$known" ]; then
        printf 'KNOWN %s  %s\n    | %s\n' "$id" "$title" "$known"
        grep -A6 '^ASSERT' "$log" | sed 's/^/    | /'
        SCENARIOS_KNOWN="$SCENARIOS_KNOWN $id"
    else
        printf 'FAIL  %s  %s\n' "$id" "$title"
        tail -n "${FAIL_LINES:-25}" "$log" | sed 's/^/    | /'
        SCENARIOS_FAILED="$SCENARIOS_FAILED $id"
    fi
    rm -f "$log"
}

# finish: the exit code of the whole run. A run that measured nothing is a failure.
finish() {
    if [ "$SCENARIOS_RUN" -eq 0 ]; then
        echo "no scenario ran (ONLY=${ONLY:-})"
        exit 1
    fi
    if [ -n "$SCENARIOS_FAILED" ]; then
        echo "failed:$SCENARIOS_FAILED"
        exit 1
    fi
    if [ -n "$SCENARIOS_KNOWN" ]; then
        echo "$SCENARIOS_RUN scenarios ran; the only failures are the known ones:$SCENARIOS_KNOWN"
    else
        echo "all $SCENARIOS_RUN scenarios passed"
    fi
}

# To stderr: a scenario may be capturing the output of the helper that fails.
die() {
    echo "ASSERT: $*" >&2
    exit 1
}

# has <text> <needle>, lacks <text> <needle>
has() { case "$1" in *"$2"*) ;; *) die "expected to find: $2
in: $1" ;; esac }
lacks() { case "$1" in *"$2"*) die "expected NOT to find: $2
in: $1" ;; esac }

# serve <dir> <port>: an http server for the release binaries, until the script ends.
serve() {
    perl "$HERE/httpd.pl" "$1" "$2" &
    SERVERS="${SERVERS:-} $!"
    # shellcheck disable=SC2064,SC2086 # the pids known now
    trap "kill $SERVERS 2>/dev/null" EXIT
    local _
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        curl -s -o /dev/null "http://127.0.0.1:$2/" && return 0
        sleep 0.5
    done
    echo "nothing listens on port $2"
    exit 1
}

# installer: the README's one-liner, downloading this tree instead of the release.
installer() {
    git --git-dir="$RELEASE/src.git" show main:install.sh >"$HOME/install.sh"
    curl -fsSL "file://$HOME/install.sh" |
        AI_SPECS_REPO="file://$RELEASE/src.git" AI_SPECS_RELEASE_BASE="$RELEASE_URL" bash
}

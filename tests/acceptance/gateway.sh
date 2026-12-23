#!/usr/bin/env bash
# gateway.sh — the acceptance scenarios of mcp-gateway, with the real MetaMCP.
#
# Everything is a new user's default: `recipe add` without answers and `gateway up`,
# which downloads the pinned image (about 4 GB) and starts it on port 12010. A second
# project then shares it. Ids are the ones of docs/acceptance.md.
#
#   bash tests/acceptance/gateway.sh
#
# Needs Docker with compose, Go, and a machine without a gateway: it refuses to run
# where one exists, because the containers and the volume have fixed names. HOME is a
# temporary directory; the containers and their volume are removed at the end.

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=tests/acceptance/lib.sh
. "$HERE/lib.sh"

existing="$(docker ps -a --format '{{.Names}}' && docker volume ls --format '{{.Name}}')" || exit 1
if grep -q '^ai-specs-metamcp' <<<"$existing"; then
    echo "this machine already has an ai-specs gateway; not touching it"
    exit 1
fi
if curl -s -o /dev/null http://127.0.0.1:12010; then
    echo "something already listens on port 12010"
    exit 1
fi

WORK="$(mktemp -d)"
RELEASE="${STAGE:-$WORK/stage}"
[ -n "${STAGE:-}" ] || bash "$HERE/stage.sh" "$RELEASE" || exit 1
export HOME="$WORK/home"
mkdir "$HOME"
RELEASE_URL="http://127.0.0.1:8099"
serve "$RELEASE/release" 8099

cleanup() {
    local ids
    # shellcheck disable=SC2086 # one word per id
    kill $SERVERS 2>/dev/null
    ids="$(docker ps -aq --filter label=com.docker.compose.project=ai-specs-metamcp)"
    # shellcheck disable=SC2086
    [ -z "$ids" ] || docker rm -f $ids >/dev/null
    ids="$(docker volume ls -q --filter label=com.docker.compose.project=ai-specs-metamcp)"
    # shellcheck disable=SC2086
    [ -z "$ids" ] || docker volume rm $ids >/dev/null
    rm -rf "$WORK" 2>/dev/null || true
}
trap cleanup EXIT

installer >"$WORK/install.log" 2>&1 || { cat "$WORK/install.log"; exit 1; }
PATH="$HOME/.local/bin:$PATH"
git config --global user.name "New User"
git config --global user.email new-user@example.invalid

# project <dir> <server>: a new project with one MCP server and the gateway recipe.
project() {
    mkdir -p "$1"
    cd "$1"
    git init -q
    ai-specs init </dev/null
    printf '\n[mcp.%s]\ncommand = "npx"\nargs = ["-y", "@modelcontextprotocol/server-everything@2026.8.31"]\n' "$2" \
        >>ai-specs/ai-specs.toml
    ai-specs recipe add mcp-gateway </dev/null
}

# tools <dir>: the tool names an agent of that project gets, through the command that
# sync wrote in its config. The gateway starts each server on first use, so it retries.
# Always assign the result first: inside another command's arguments its failure is lost.
tools() {
    local names="" _
    for _ in 1 2 3 4 5 6 7 8; do
        names="$( (
            echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"acceptance","version":"1"}}}'
            sleep 2
            echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
            echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
            sleep 12
        ) | (cd "$1" && timeout 60 ai-specs mcp run gateway --root "$1" 2>>"$WORK/mcp.log") |
            grep '"id":2' | grep -o '"name":"[^"]*__[^"]*"' | sort || true)"
        [ -z "$names" ] || break
        sleep 5
    done
    [ -n "$names" ] || die "the agent of $1 gets no tools: $(tail -n5 "$WORK/mcp.log")"
    echo "$names"
}

gw_1() {
    local out code mine
    project "$HOME/demo" everything
    ai-specs gateway up --yes </dev/null
    grep -q '"run"' .mcp.json || die "the agent's config does not launch the gateway: $(cat .mcp.json)"
    code="$(curl -s -o /dev/null -w '%{http_code}' -X POST http://127.0.0.1:12010/metamcp/demo/mcp)"
    [ "$code" = 401 ] || die "without the key the endpoint answers $code, expected 401"
    mine="$(tools "$HOME/demo")"
    has "$mine" "demo-everything__"
    out="$(ai-specs doctor 2>&1)" || die "doctor failed: $out"
    has "$out" "0 ERROR"
    has "$out" "OK     gateway-auth-env"
}

gw_2() {
    local before out
    before="$(tools "$HOME/demo")"
    project "$HOME/other/demo" solo
    if out="$(ai-specs sync </dev/null 2>&1)"; then die "a second project named demo was accepted: $out"; fi
    has "$out" "another project already uses that name"
    [ "$(tools "$HOME/demo")" = "$before" ] || die "the first project's tools changed"
}

# GW-2's way out, and a second project on a running gateway (GW-3 of the report).
gw_3() {
    local mine first
    cd "$HOME/other/demo"
    sed -i 's/^name = "demo"/name = "second"/' ai-specs/ai-specs.toml
    ai-specs sync </dev/null
    mine="$(tools "$HOME/other/demo")"
    has "$mine" "second-solo__"
    lacks "$mine" "demo-everything__"
    first="$(tools "$HOME/demo")"
    lacks "$first" "second-solo__"
}

# What removes or restarts something in the gateway leaves the neighbour's alone.
gw_4() {
    local before mine
    before="$(tools "$HOME/demo")"
    cd "$HOME/other/demo"
    ai-specs gateway up --recreate --yes </dev/null
    [ "$(tools "$HOME/demo")" = "$before" ] || die "gateway up --recreate changed the other project's tools"
    awk '/^\[/ { skip = ($0 == "[mcp.solo]") } !skip' ai-specs/ai-specs.toml >toml.new
    mv toml.new ai-specs/ai-specs.toml
    printf '\n[mcp.renamed]\ncommand = "npx"\nargs = ["-y", "@modelcontextprotocol/server-everything@2026.8.31"]\n' >>ai-specs/ai-specs.toml
    ai-specs sync </dev/null
    mine="$(tools "$HOME/other/demo")"
    has "$mine" "second-renamed__"
    lacks "$mine" "second-solo__"
    [ "$(tools "$HOME/demo")" = "$before" ] || die "removing a server changed the other project's tools"
}

scenario GW-1 gw_1 "with the defaults, an agent gets its tools through the gateway"
scenario GW-2 gw_2 "a second project with the same name is refused and takes nothing"
scenario GW-3 gw_3 "renamed, the second project works beside the first"
scenario GW-4 gw_4 "recreating the gateway or removing a server keeps the neighbour's"
finish

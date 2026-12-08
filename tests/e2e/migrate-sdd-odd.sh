#!/usr/bin/env bash
# migrate-sdd-odd.sh — end-to-end check of `ai-specs migrate` in a Linux
# container (odd/tasks/migrate-sdd-odd.md S9, S10).
#
# Fixture: this repository at the commit before its own move to ODD (default
# d2ee1d9e^, the parent of the commit that declared mode = "odd"), extracted
# with `git archive` into a temporary directory; the working repository is never
# changed. The binary is built from this checkout for linux; the global
# installation is never used. The container migrates SDD -> ODD with explicit
# answers, verifies, migrates back ODD -> SDD, verifies again, and compares the
# ODD result with development's odd/.
#
# Usage: tests/e2e/migrate-sdd-odd.sh [fixture-ref] [compare-ref] [out-dir]
# Needs docker with an image that has git and bash (built on the fly as
# ai-specs-migrate-e2e:git from debian:bookworm-slim).
set -euo pipefail

repo="$(git rev-parse --show-toplevel)"
fixture_ref="${1:-d2ee1d9e^}"
compare_ref="${2:-development}"
out="${3:-$(mktemp -d -t migrate-e2e)}"
image="ai-specs-migrate-e2e:git"
mkdir -p "$out"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

arch="$(docker info --format '{{.Architecture}}')"
case "$arch" in aarch64|arm64) goarch=arm64 ;; *) goarch=amd64 ;; esac
# The CLI home is this checkout's tracked and new files (templates, catalog,
# VERSION) with the linux binary at dist/ai-specs, the layout install.sh makes.
mkdir -p "$work/home/dist"
(cd "$repo" && git ls-files -co --exclude-standard | tar -cf - -T - | tar -xf - -C "$work/home")
(cd "$repo" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -o "$work/home/dist/ai-specs" ./cmd/ai-specs)

mkdir -p "$work/fixture" "$work/compare"
git -C "$repo" archive "$fixture_ref" | tar -x -C "$work/fixture"
git -C "$repo" archive "$compare_ref" odd | tar -x -C "$work/compare"
git -C "$repo" rev-parse "$fixture_ref" > "$out/fixture-sha"

if ! docker image inspect "$image" >/dev/null 2>&1; then
  printf 'FROM debian:bookworm-slim\nRUN apt-get update -qq && apt-get install -y -qq --no-install-recommends git ca-certificates >/dev/null && rm -rf /var/lib/apt/lists/*\n' |
    docker build -q -t "$image" - >/dev/null
fi

cat > "$work/inside.sh" <<'INSIDE'
#!/usr/bin/env bash
set -uo pipefail
cp -a /e2e/home /cli; bin=/cli/dist/ai-specs
export HOME=/tmp/home GIT_AUTHOR_NAME=e2e GIT_AUTHOR_EMAIL=e2e@e2e GIT_COMMITTER_NAME=e2e GIT_COMMITTER_EMAIL=e2e@e2e
mkdir -p "$HOME"
cp -a /e2e/fixture /work && cd /work
git init -q -b development && git add -A && git commit -qm "fixture (pre-ODD)"
git checkout -q -b feat/migrate-to-odd
log() { printf '\n### %s\n' "$*" | tee -a /out/report.txt; }
run() { log "$*"; "$@" >>/out/report.txt 2>&1; local c=$?; echo "exit=$c" | tee -a /out/report.txt; return 0; }
answers_from() { # explicit answers for every question: the harness plays the user and picks the recommendation
  awk '/^      "id":/{gsub(/[",]/,"",$2); id=$2} /^      "recommended":/{gsub(/[",]/,"",$2); print "--answer\n" id "=" $2}' "$1"
}
# premerge: odd derives the change itself; openspec names it (the change that
# was active before the migration).
premerge() {
  if grep -q '^mode = "odd"' ai-specs/ai-specs.toml; then run $bin gates premerge --root . --base development
  else run $bin gates premerge tracker-observation-step --root . --base development; fi
}
verify() {
  run $bin doctor .
  run $bin changes status --root .
  run $bin changes next --root .
  premerge
}

: > /out/report.txt
log "doctor before migration (sdd)"; $bin sync . >/out/sync-sdd.log 2>&1; echo "sync exit=$?" >>/out/report.txt
run $bin doctor .
premerge
git stash -u -q 2>/dev/null; git stash drop -q 2>/dev/null

log "SDD -> ODD dry run"
$bin migrate --to odd --root . --json > /out/to-odd-plan.json; echo "exit=$?" | tee -a /out/report.txt
run $bin migrate --to odd --root . --apply
mapfile -t answers < <(answers_from /out/to-odd-plan.json)
log "answers: ${answers[*]}"
$bin migrate --to odd --root . --apply "${answers[@]}" > /out/to-odd-apply.txt 2>&1; echo "apply exit=$?" | tee -a /out/report.txt
tail -1 /out/to-odd-apply.txt >> /out/report.txt
git add -A && git commit -qm "migrate to odd"
run $bin migrate --to odd --root . --apply
log "sync (odd)"; $bin sync . >/out/sync-odd.log 2>&1; echo "sync exit=$?" >>/out/report.txt
verify
log "generated agent files naming openspec/changes (odd project)"
grep -rIl 'openspec/changes' AGENTS.md CLAUDE.md .claude .cursor .opencode .pi .omp 2>/dev/null | sort > /out/old-mode-mentions.txt
cat /out/old-mode-mentions.txt >> /out/report.txt
for f in $(cat /out/old-mode-mentions.txt); do grep -n 'openspec/changes' "$f" | sed "s|^|$f:|" | cut -c1-300; done >> /out/report.txt
git stash -u -q 2>/dev/null; git stash drop -q 2>/dev/null
cp -a odd /out/odd-result

log "ODD -> SDD"
git checkout -q -b feat/migrate-to-sdd
$bin migrate --to sdd --root . --json > /out/to-sdd-plan.json; echo "exit=$?" | tee -a /out/report.txt
mapfile -t answers < <(answers_from /out/to-sdd-plan.json)
echo "questions: $(( ${#answers[@]} / 2 ))" >> /out/report.txt
$bin migrate --to sdd --root . --apply "${answers[@]}" > /out/to-sdd-apply.txt 2>&1; echo "apply exit=$?" | tee -a /out/report.txt
tail -1 /out/to-sdd-apply.txt >> /out/report.txt
git add -A && git commit -qm "migrate back to sdd"
run $bin migrate --to sdd --root . --apply
log "sync (sdd)"; $bin sync . >/out/sync-sdd2.log 2>&1; echo "sync exit=$?" >>/out/report.txt
verify
log "round trip: openspec/ before vs after (excluding generated skeletons)"
git diff --stat development HEAD -- openspec | tail -3 >> /out/report.txt
git diff --name-status development HEAD -- openspec > /out/roundtrip-namestatus.txt
INSIDE
chmod +x "$work/inside.sh"

docker run --rm -v "$work:/e2e:ro" -v "$out:/out" "$image" bash /e2e/inside.sh

# Compare the ODD result with the compare ref's odd/ on the host.
{
  echo "# ODD result vs $compare_ref:odd/"
  (cd "$out/odd-result" && find . -type f | sort) > "$out/result-files.txt"
  (cd "$work/compare/odd" && find . -type f | sort) > "$out/compare-files.txt"
  echo "files: result=$(wc -l < "$out/result-files.txt") $compare_ref=$(wc -l < "$out/compare-files.txt")"
  echo "only in result: $(comm -23 "$out/result-files.txt" "$out/compare-files.txt" | wc -l)"
  echo "only in $compare_ref: $(comm -13 "$out/result-files.txt" "$out/compare-files.txt" | wc -l)"
  same=0; differ=0
  while read -r f; do
    if cmp -s "$out/odd-result/$f" "$work/compare/odd/$f"; then same=$((same+1)); else differ=$((differ+1)); echo "$f" >> "$out/differ.txt"; fi
  done < <(comm -12 "$out/result-files.txt" "$out/compare-files.txt")
  echo "common identical: $same, common differing: $differ"
  comm -23 "$out/result-files.txt" "$out/compare-files.txt" > "$out/only-result.txt"
  comm -13 "$out/result-files.txt" "$out/compare-files.txt" > "$out/only-compare.txt"
  for d in specs tasks changes/archive; do
    echo "$d: only-result=$(grep -c "^\./$d/" "$out/only-result.txt") only-$compare_ref=$(grep -c "^\./$d/" "$out/only-compare.txt") differ=$(grep -c "^\./$d/" "$out/differ.txt" 2>/dev/null || echo 0)"
  done
} | tee "$out/compare.txt"
echo "report: $out/report.txt"

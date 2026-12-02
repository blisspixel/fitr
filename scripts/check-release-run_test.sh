#!/bin/sh
set -eu

checker="$(CDPATH= cd -- "$(dirname "$0")" && pwd)/check-release-run.sh"
sha=81456c01861249c005b710c7a2d1bf95a6731af8
run='{"head_sha":"'"$sha"'","head_branch":"main","event":"push","status":"completed","conclusion":"success"}'
page='{"workflow_runs":['"$run"']}'

printf '%s\n' "$page" | sh "$checker" "$sha" push
printf '%s\n' '{"workflow_runs":[]}' "$page" | sh "$checker" "$sha" push
printf '%s\n' "$(printf '%s' "$page" | sed 's/"push"/"workflow_dispatch"/')" |
  sh "$checker" "$sha" workflow_dispatch

reject() {
  if printf '%s\n' "$1" | sh "$checker" "$sha" push 2>/dev/null; then
    echo "release gate accepted invalid evidence: $2" >&2
    exit 1
  fi
}

reject '' 'empty response'
reject '{' 'malformed JSON'
reject '{"workflow_runs":[]}' 'no runs'
reject "$(printf '%s' "$page" | sed 's/"success"/"failure"/')" 'failed conclusion'
reject "$(printf '%s' "$page" | sed 's/"completed"/"queued"/')" 'unfinished run'
reject "$(printf '%s' "$page" | sed 's/"main"/"other"/')" 'wrong branch'
reject "$(printf '%s' "$page" | sed 's/"push"/"pull_request"/')" 'wrong event'
reject "$(printf '%s' "$page" | sed "s/$sha/other/")" 'wrong commit'

echo ok

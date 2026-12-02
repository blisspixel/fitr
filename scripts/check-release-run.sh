#!/bin/sh
# Read workflow-run pages from GitHub and require a completed success for the
# exact main commit and trigger. The list endpoint's status filter can omit a
# run whose returned object already reports a successful conclusion.
set -eu

sha=$1
event=$2
if ! jq -se --arg sha "$sha" --arg event "$event" '
  any(.[] | .workflow_runs[];
    .head_sha == $sha and .head_branch == "main" and .event == $event
    and .status == "completed" and .conclusion == "success")
' >/dev/null; then
  echo "release gate: no completed successful $event run on main for $sha" >&2
  exit 1
fi

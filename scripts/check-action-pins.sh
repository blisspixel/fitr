#!/bin/sh
# Mirror the repository's full-SHA requirement for workflow action references.
# Check every workflow in PR CI, including workflows that only run on tags.
set -eu

root="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
if [ "$#" -eq 0 ]; then
  set -- "$root"/.github/workflows/*.y*ml
fi

awk '
  /^[[:space:]]*(-[[:space:]]+)?uses[[:space:]]*:/ {
    reference = $0
    sub(/^[[:space:]]*(-[[:space:]]+)?uses[[:space:]]*:[[:space:]]*/, "", reference)
    sub(/[[:space:]]+#.*/, "", reference)
    sub(/[[:space:]]+$/, "", reference)
    if (reference ~ /^".*"$/ || reference ~ /^\047.*\047$/) {
      reference = substr(reference, 2, length(reference) - 2)
    }
    if (reference ~ /^\.\//) {
      next
    }
    ref = reference
    sub(/^.*@/, "", ref)
    if (reference !~ /@/ || length(ref) != 40 || ref !~ /^[0-9a-fA-F]+$/) {
      printf "%s:%d uses %s without a full commit SHA\n", FILENAME, FNR, reference
      failed = 1
    }
  }
  END { exit failed }
' "$@" >&2

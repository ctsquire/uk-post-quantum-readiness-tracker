#!/usr/bin/env bash
# A scan-triggered refresh includes its append, even when newer runs exist.
set -euo pipefail
required=${1:-}
[[ -z $required || $required =~ ^[0-9a-f]{40}$ ]]
ref=refs/heads/scan-results
status=0
git ls-remote --exit-code --refs origin "$ref" >/dev/null || status=$?
case "$status" in
  0)
    git fetch --no-tags origin "$ref"
    revision=$(git rev-parse FETCH_HEAD)
    if [[ -n $required ]]; then git merge-base --is-ancestor "$required" "$revision"; fi
    mkdir raw
    git archive "$revision" data/raw | tar -x -C raw
    echo "raw_revision=$revision" >> "$GITHUB_OUTPUT"
    ;;
  2) [[ -z $required ]] || { echo "Appended history is missing" >&2; exit 1; }
     echo "No raw history yet. Building the empty dashboard." ;;
  *) exit "$status" ;;
esac

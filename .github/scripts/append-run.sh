#!/usr/bin/env bash
# Run from the default-branch workflow checkout. Install only the two verified
# files into a clean raw-history worktree. Never execute code from the artifact.
set -euo pipefail
candidate=$1
here=$(cd -- "$(dirname -- "$0")" && pwd)
meta=$(python3 "$here/raw-candidate.py" "$candidate" "$TAG" "$REVISION" "$INVENTORY")
run=$(basename "$meta" .run.json)
year=${run:0:4}
base="data/raw/$year/$run"
ref=refs/heads/scan-results
status=0
git ls-remote --exit-code --refs origin "$ref" >/dev/null || status=$?
case "$status" in
  0) git fetch --no-tags --depth=1 origin "$ref"
     git worktree add --detach results FETCH_HEAD ;;
  2) git worktree add --orphan -b scan-results results ;;
  *) exit "$status" ;;
esac

cd results
for dir in data data/raw "data/raw/$year"; do
  [[ ! -L $dir ]]
  mkdir -p "$dir"
done
# A retry after a successful push may see the exact same pair.
if [[ -e $base.run.json || -e $base.jsonl.gz ]]; then
  for ext in run.json jsonl.gz; do
    [[ ! -L $base.$ext && -f $base.$ext ]]
    cmp -- "$candidate/$year/$run.$ext" "$base.$ext"
  done
else
  for ext in run.json jsonl.gz; do
    [[ ! -L $base.$ext ]]
    cp -- "$candidate/$year/$run.$ext" "$base.$ext"
  done
fi
[[ ! -e $base.jsonl && ! -L $base.jsonl ]]
git add -- "$base.run.json" "$base.jsonl.gz"
if ! git diff --cached --quiet; then
  python3 "$here/check-raw-append.py"
  git -c user.name=pqtracker-bot \
    -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
    commit -m "Append $run ($TAG, ${REVISION:0:7})"
  git -c credential.helper= -c 'credential.helper=!gh auth git-credential' push origin "HEAD:$ref"
fi
echo "raw_revision=$(git rev-parse HEAD)" >> "$GITHUB_OUTPUT"

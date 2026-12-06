#!/usr/bin/env bash
# Run from a checkout of the default branch. The production-state branch
# contains only the tag and full commit SHA of the deployed release.
set -euo pipefail

state=refs/heads/production-state

fail() { echo "$*" >&2; exit 1; }

fetch_state() {
  local status=0
  git ls-remote --exit-code --refs origin "$state" >/dev/null || status=$?
  case "$status" in
    0) git fetch --no-tags --depth=1 origin "$state"; parent=$(git rev-parse FETCH_HEAD) ;;
    2) parent= ;;
    *) fail "Could not look up $state (exit $status)" ;;
  esac
}

validate_pin() {
  [[ $tag =~ ^v[0-9][0-9A-Za-z.+-]*$ ]] || fail "Invalid release tag: $tag"
  [[ $revision =~ ^[0-9a-f]{40}$ ]] || fail "Invalid release commit: $revision"
}

case "${1:-}" in
  resolve)
    tag=${2:-}
    if [[ -n $tag ]]; then
      [[ $tag =~ ^v[0-9][0-9A-Za-z.+-]*$ ]] || fail "Invalid release tag: $tag"
      [[ $(gh release view "$tag" --json isDraft,isPrerelease --jq '(.isDraft or .isPrerelease) | not') == true ]] ||
        fail "Select a published stable release: $tag"
      revision=$(gh release download "$tag" --pattern production-revision.txt --output -)
      validate_pin
      git fetch --no-tags --depth=1 origin "refs/tags/$tag"
      [[ $(git rev-parse 'FETCH_HEAD^{commit}') == "$revision" ]] ||
        fail "Tag $tag no longer matches the commit tested by the Release workflow"
    else
      fetch_state
      if [[ -z $parent ]]; then
        echo "No release promoted yet. Skipping until the first Pages promotion."
        exit 0
      fi
      pin=$(git show "$parent:release")
      read -r tag revision _ <<< "$pin"
      [[ $pin == "$tag $revision" ]] || fail "Invalid production release record"
      validate_pin
      git fetch --no-tags --depth=1 origin "$revision"
    fi
    [[ $(git rev-parse 'FETCH_HEAD^{commit}') == "$revision" ]] ||
      fail "Fetched revision does not match $revision"
    printf 'tag=%s\nrevision=%s\n' "$tag" "$revision" >> "$GITHUB_OUTPUT"
    ;;
  record)
    tag=$2 revision=$3
    validate_pin
    fetch_state
    if [[ -n $parent && $(git show "$parent:release") == "$tag $revision" ]]; then
      exit 0
    fi
    blob=$(printf '%s %s\n' "$tag" "$revision" | git hash-object -w --stdin)
    tree=$(printf '100644 blob %s\trelease\n' "$blob" | git mktree)
    parents=()
    if [[ -n $parent ]]; then parents=(-p "$parent"); fi
    commit=$(git -c user.name=pqtracker-bot \
      -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
      commit-tree "$tree" "${parents[@]}" -m "Promote $tag ($revision)")
    git -c credential.helper= -c 'credential.helper=!GH_TOKEN="$WRITER_TOKEN" gh auth git-credential' \
      push origin "$commit:$state"
    ;;
  *) fail "Usage: production.sh resolve [tag] | record tag revision" ;;
esac

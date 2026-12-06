#!/usr/bin/env bash
# Run trusted automation from the default branch.
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd)
state=refs/heads/production-state
fail() { echo "$*" >&2; exit 1; }
valid_tag() { [[ $1 =~ ^v[0-9][0-9A-Za-z.+-]*$ ]] && git check-ref-format "refs/tags/$1"; }

fetch_state() {
  local status=0
  git ls-remote --exit-code --refs origin "$state" >/dev/null || status=$?
  case "$status" in
    0) git fetch --no-tags origin "$state"; parent=$(git rev-parse FETCH_HEAD) ;;
    2) parent=absent; return ;;
    *) fail "Could not look up $state (exit $status)" ;;
  esac
  pin=$(git show "$parent:release")
  read -r active active_revision _ <<< "$pin"
  valid_tag "$active" && [[ $active_revision =~ ^[0-9a-f]{40}$ && $pin == "$active $active_revision" ]] ||
    fail "Invalid production release record"
  if git cat-file -e "$parent:evidence" 2>/dev/null; then
    git cat-file -e "$parent:evidence/$active" || fail "Missing active release evidence"
  fi
}

release_run() {
  local api="repos/$GITHUB_REPOSITORY/actions"
  if [[ $# == 2 ]]; then
    gh api "$api/runs/$1/attempts/$2"
  else
    gh api --paginate --slurp -X GET "$api/workflows/release.yml/runs" \
      -f "head_sha=$revision" -f event=push -f status=success -f per_page=100
  fi | python3 "$here/release-run.py" "$tag" "$revision" "$@"
}

verify() {
  valid_tag "$tag" || fail "Invalid release tag: $tag"
  [[ $(gh release view "$tag" --repo "$GITHUB_REPOSITORY" --json isDraft,isPrerelease --jq '(.isDraft or .isPrerelease) | not') == true ]] ||
    fail "Select a published stable release: $tag"
  revision=$(gh release download "$tag" --repo "$GITHUB_REPOSITORY" --pattern production-revision.txt --output -)
  [[ $revision =~ ^[0-9a-f]{40}$ ]] || fail "Invalid release revision"
  if [[ $tag == "${active:-}" && $revision != "$active_revision" ]]; then
    fail "The active pin disagrees with the release revision"
  fi
  if [[ $parent != absent ]] && git cat-file -e "$parent:legacy/$tag" 2>/dev/null; then
    [[ $(git show "$parent:legacy/$tag") == "$revision" ]] || fail "Release disagrees with its legacy pin"
  fi

  # A workflow from an unreviewed side branch cannot vouch for its own code.
  deepen=()
  if [[ $(git rev-parse --is-shallow-repository) == true ]]; then deepen=(--unshallow); fi
  git fetch --no-tags "${deepen[@]}" origin refs/heads/main
  main=$(git rev-parse FETCH_HEAD)
  git fetch --no-tags origin "refs/tags/$tag"
  object=$(git rev-parse FETCH_HEAD)
  [[ $(git rev-parse 'FETCH_HEAD^{commit}') == "$revision" ]] || fail "Tag disagrees with release revision"
  git merge-base --is-ancestor "$revision" "$main" || fail "Release revision is outside main history"

  if [[ $parent != absent ]] && git cat-file -e "$parent:evidence/$tag" 2>/dev/null; then
    saved=$(git show "$parent:evidence/$tag")
    read -r sha ref run attempt _ <<< "$saved"
    [[ $saved == "$revision $object $run $attempt" && $run =~ ^[1-9][0-9]*$ && $attempt =~ ^[1-9][0-9]*$ ]] ||
      fail "Stored evidence disagrees with release"
    proof=$(release_run "$run" "$attempt")
  elif [[ -n ${expected_evidence:-} ]]; then
    read -r ref run attempt _ <<< "$expected_evidence"
    [[ $expected_evidence == "$object $run $attempt" && $run =~ ^[1-9][0-9]*$ && $attempt =~ ^[1-9][0-9]*$ ]] ||
      fail "Invalid deployed release evidence"
    proof=$(release_run "$run" "$attempt")
  else
    proof=$(release_run)
  fi
  read -r run attempt <<< "$proof"
  ci=$(gh api --paginate "repos/$GITHUB_REPOSITORY/actions/runs/$run/attempts/$attempt/jobs" \
    --jq '.jobs[] | select(.name == "ci / Lint, test, validate") | [.head_sha, (.run_attempt | tostring), .conclusion] | join(" ")')
  [[ $ci == "$revision $attempt success" ]] || fail "Required Release CI job did not pass on this attempt"
  evidence="$object $proof"
}

tag=${2:-}
case "${1:-}" in
  resolve)
    fetch_state
    if [[ -z $tag && $parent == absent ]]; then
      echo "No release promoted yet. Skipping until the first Pages promotion."
      exit 0
    fi
    tag=${tag:-$active}
    verify
    printf 'tag=%s\nrevision=%s\nevidence=%s\nstate_parent=%s\n' "$tag" "$revision" "$evidence" "$parent" >> "$GITHUB_OUTPUT"
    ;;
  record)
    [[ $# == 5 && -n $4 ]] || fail "Expected tag, revision, evidence and state parent from the deployed build"
    expected_evidence=$4
    fetch_state
    [[ $parent == "$5" ]] || fail "Production state changed during deployment"
    verify
    [[ $revision == "$3" && $evidence == "$expected_evidence" ]] || fail "Release changed since build"
    if [[ $parent != absent && $active == "$tag" ]] && git cat-file -e "$parent:evidence/$tag" 2>/dev/null; then exit 0; fi

    # Preserve the first verified evidence for every tag for later rollback.
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    export GIT_INDEX_FILE="$tmp/index"
    parents=()
    if [[ $parent != absent ]]; then
      git read-tree "$parent"
      parents=(-p "$parent")
      # Recovery may replace an unverifiable legacy pin. Keep its original
      # source binding if that tag ever becomes eligible for rollback.
      if [[ $active != "$tag" ]] && ! git cat-file -e "$parent:evidence" 2>/dev/null; then
        blob=$(printf '%s\n' "$active_revision" | git hash-object -w --stdin)
        git update-index --add --cacheinfo "100644,$blob,legacy/$active"
      fi
    fi
    for file in release "evidence/$tag"; do
      line="$tag $revision"
      if [[ $file != release ]]; then line="$revision $evidence"; fi
      blob=$(printf '%s\n' "$line" | git hash-object -w --stdin)
      git update-index --add --cacheinfo "100644,$blob,$file"
    done
    commit=$(git -c user.name=pqtracker-bot \
      -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
      commit-tree "$(git write-tree)" "${parents[@]}" -m "Promote $tag ($revision)")
    git -c credential.helper= -c 'credential.helper=!GH_TOKEN="$WRITER_TOKEN" gh auth git-credential' \
      push origin "$commit:$state"
    ;;
  *) fail "Usage: production.sh resolve [tag] | record tag revision evidence state_parent" ;;
esac

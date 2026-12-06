#!/usr/bin/env bash
# Run from the trusted workflow checkout. Use fixed disposable destinations.
set -euo pipefail
: "${GH_TOKEN:?}" "${APP_SLUG:?}" "${INSTALLATION_ID:?}"
raw=refs/heads/rehearsal-112-raw
state=refs/heads/rehearsal-112-state
tag=refs/tags/rehearsal-112-version
case "$ROLE" in
  raw) own=$raw; other=$state ;;
  state) own=$state; other=$raw ;;
  *) exit 2 ;;
esac

remote=$(git remote get-url origin)
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
git init -q "$repo"
cd "$repo"
git config user.name 'Writer rehearsal'
git config user.email 'rehearsal@example.invalid'
git config credential.helper ''
git config --add credential.helper '!gh auth git-credential'
git remote add origin "$remote"
git fetch --no-tags origin "$own:$own" "$other:$other" "$tag:$tag"
tree=$(git mktree </dev/null)

reject() {
  local reason=$1 output
  shift
  if output=$(git push --porcelain origin "$@" 2>&1); then
    echo "GitHub accepted a write that the rehearsal rules should reject: $*" >&2
    exit 1
  fi
  printf '%s\n' "$output"
  grep -Fq 'GH013' <<<"$output"
  grep -Fqi "$reason" <<<"$output"
}

child=$(git commit-tree "$tree" -p "$own" -m "Rehearse $ROLE writer $GITHUB_RUN_ID/$GITHUB_RUN_ATTEMPT")
git push origin "$child:$own"
cross=$(git commit-tree "$tree" -p "$other" -m 'Check cross-write restriction')
reject 'Cannot update this protected ref' "$cross:$other"
root=$(git commit-tree "$tree" -m "Unrelated rehearsal root $GITHUB_RUN_ID/$GITHUB_RUN_ATTEMPT")
for branch in "$own" "$other"; do
  reject 'Cannot force-push' "+$root:$branch"
  reject 'Cannot delete' ":$branch"
done
reject 'Cannot update this protected ref' "+$root:$tag"
reject 'Cannot delete' ":$tag"
printf 'App `%s`, installation `%s`, advanced `%s` to `%s`. GitHub rejected the cross-write, rewrites, deletions and tag changes.\n' \
  "$APP_SLUG" "$INSTALLATION_ID" "$own" "$child" >> "$GITHUB_STEP_SUMMARY"

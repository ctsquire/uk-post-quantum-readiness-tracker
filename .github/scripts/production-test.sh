#!/usr/bin/env bash
# All remote refs and API responses are local fixtures.
set -euo pipefail
scripts=$(cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q --bare -b main "$tmp/origin.git"
git init -q -b main "$tmp/seed"
cd "$tmp/seed"
git config user.name Test
git config user.email test@example.invalid
git remote add origin "$tmp/origin.git"
git commit -qm 'First release' --allow-empty
first=$(git rev-parse HEAD)
git tag -am 'First release' v1.0.0
first_object=$(git rev-parse v1.0.0)
git commit -qm 'Second release' --allow-empty
second=$(git rev-parse HEAD)
git tag v1.1.0
git commit -qm 'Unreleased code and register correction' --allow-empty
main=$(git rev-parse HEAD)
git push -q --tags origin main
git clone -q --depth=1 --no-local --no-tags "$tmp/origin.git" "$tmp/checkout"
cd "$tmp/checkout"

mkdir "$tmp/bin"
cat > "$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
set -eu
case "$1 $2" in
  "release view") echo "${PUBLISHED_RELEASE:-true}" ;;
  "release download") echo "$TESTED_REVISION" ;;
  "api "*)
    if [[ $TESTED_TAG == "${UNAVAILABLE_TAG:-}" ]]; then
      [[ " $* " == *" repos/fixture/tracker/actions/workflows/release.yml/runs "* ]] || exit 1
      echo '[{"workflow_runs":[]}]'
      exit 0
    fi
    response=$(printf '{"id":41,"run_attempt":2,"status":"completed","conclusion":"%s","path":"%s","event":"%s","head_sha":"%s","head_branch":"%s","repository":{"full_name":"fixture/tracker"},"head_repository":{"full_name":"%s"}}' \
      "${CONCLUSION:-success}" "${WORKFLOW:-.github/workflows/release.yml}" "${EVENT:-push}" \
      "${RUN_SHA:-$TESTED_REVISION}" "$TESTED_TAG" "${SOURCE_REPO:-fixture/tracker}")
    if [[ ${3:-} == repos/fixture/tracker/actions/runs/41/attempts/2/jobs ]]; then
      echo "$TESTED_REVISION 2 ${CI_JOB:-success}"
    elif [[ $2 == repos/fixture/tracker/actions/runs/41/attempts/2 ]]; then
      echo "$response"
    elif [[ " $* " == *" repos/fixture/tracker/actions/workflows/release.yml/runs "* ]]; then
      printf '[{"workflow_runs":[%s]}]\n' "$response"
    else
      exit 1
    fi ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH" GITHUB_REPOSITORY=fixture/tracker GITHUB_OUTPUT="$tmp/output"
export TESTED_REVISION=$first TESTED_TAG=v1.0.0
resolve() {
  : > "$GITHUB_OUTPUT"
  bash "$scripts/production.sh" resolve "$@"
}
expect_pin() {
  test "$(sed -n 's/^tag=//p' "$GITHUB_OUTPUT")" = "$TESTED_TAG"
  test "$(sed -n 's/^revision=//p' "$GITHUB_OUTPUT")" = "$TESTED_REVISION"
  evidence=$(sed -n 's/^evidence=//p' "$GITHUB_OUTPUT")
  parent=$(sed -n 's/^state_parent=//p' "$GITHUB_OUTPUT")
  test "$evidence" = "$1 41 2"
}
record() {
  bash "$scripts/production.sh" record "$TESTED_TAG" "$TESTED_REVISION" "$evidence" "$parent"
}
reject() {
  if "$@"; then echo "Unexpected success: $*" >&2; exit 1; fi
}

resolve
test ! -s "$GITHUB_OUTPUT"
resolve "$TESTED_TAG"
expect_pin "$first_object"
test "$parent" = absent
resolve
test ! -s "$GITHUB_OUTPUT"
record
reject record # competing deployment built against the absent state
resolve
expect_pin "$first_object"
record # idempotent with current state
test "$(git rev-parse HEAD)" = "$main"

PUBLISHED_RELEASE=false reject resolve v1.1.0
reject resolve v1.1.0 # release asset still identifies first commit
export TESTED_REVISION=$second TESTED_TAG=v1.1.0
CONCLUSION=failure reject resolve "$TESTED_TAG"
CI_JOB=skipped reject resolve "$TESTED_TAG"
EVENT=pull_request reject resolve "$TESTED_TAG"
WORKFLOW=.github/workflows/ci.yml reject resolve "$TESTED_TAG"
SOURCE_REPO=elsewhere/tracker reject resolve "$TESTED_TAG"
RUN_SHA=$first reject resolve "$TESTED_TAG"
resolve "$TESTED_TAG"
expect_pin "$second"
CONCLUSION=failure reject record
record
resolve
expect_pin "$second"
CONCLUSION=failure reject resolve # refresh must recheck the saved attempt

export TESTED_REVISION=$first TESTED_TAG=v1.0.0
EVENT=workflow_dispatch reject resolve "$TESTED_TAG" # rollback rechecks evidence
resolve "$TESTED_TAG"
expect_pin "$first_object"
record
resolve
expect_pin "$first_object"
# Replacing an annotated tag with a lightweight tag at the same source still fails.
git -C "$tmp/seed" tag -f v1.0.0 "$first"
git -C "$tmp/seed" push -q --force origin refs/tags/v1.0.0
reject resolve

# A legacy pin has no recorded run attempt. Verify it before use and
# upgrade it on explicit promotion of the same release.
git -C "$tmp/seed" push -q --force origin "$first_object:refs/tags/v1.0.0"
blob=$(printf 'v1.0.0 %s\n' "$first" | git hash-object -w --stdin)
tree=$(printf '100644 blob %s\trelease\n' "$blob" | git mktree)
legacy=$(git -c user.name=Fixture -c user.email=test@example.invalid commit-tree "$tree" -p "$parent" -m legacy)
git push -q origin "$legacy:refs/heads/production-state"
CONCLUSION=failure reject resolve
resolve
expect_pin "$first_object"
test "$parent" = "$legacy"
record
resolve
expect_pin "$first_object"
test "$parent" != "$legacy"

# If the legacy run is unavailable, an independently verified replacement
# can be deployed, while the old tag remains bound to its original source.
legacy=$(git -c user.name=Fixture -c user.email=test@example.invalid commit-tree "$tree" -p "$parent" -m 'legacy recovery fixture')
git push -q origin "$legacy:refs/heads/production-state"
export UNAVAILABLE_TAG=v1.0.0
reject resolve
reject resolve "$TESTED_TAG"
export TESTED_REVISION=$second TESTED_TAG=v1.1.0
resolve "$TESTED_TAG"
expect_pin "$second"
test "$parent" = "$legacy"
record
resolve
expect_pin "$second"
test "$(git rev-parse "$parent^")" = "$legacy"
test "$(git show "$parent:legacy/v1.0.0")" = "$first"
unset UNAVAILABLE_TAG
export TESTED_TAG=v1.0.0
git -C "$tmp/seed" push -q --force origin "$second:refs/tags/v1.0.0"
reject resolve "$TESTED_TAG"
git -C "$tmp/seed" push -q --force origin "$first_object:refs/tags/v1.0.0"
export TESTED_REVISION=$first
resolve "$TESTED_TAG"
expect_pin "$first_object"
record

bash "$scripts/raw-append-test.sh"
echo "Production bootstrap, release evidence, refresh, rollback and legacy migration passed."

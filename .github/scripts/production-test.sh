#!/usr/bin/env bash
# Exercise the production resolver against a local remote, with a fixture
# standing in for the GitHub release response. No network or deployments.
set -euo pipefail
script=$(cd -- "$(dirname -- "$0")" && pwd)/production.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q --bare -b main "$tmp/origin.git"
git init -q -b main "$tmp/seed"
cd "$tmp/seed"
git config user.name Test
git config user.email test@example.invalid
git remote add origin "file://$tmp/origin.git"
git commit -qm 'First release' --allow-empty
first=$(git rev-parse HEAD)
git tag -am 'First release' v1.0.0
git commit -qm 'Second release' --allow-empty
second=$(git rev-parse HEAD)
git tag v1.1.0
git commit -qm 'Unreleased code and register correction' --allow-empty
main=$(git rev-parse HEAD)
git push -q --tags origin main
git push -q origin "$main:refs/heads/scan-results"
git clone -q --depth=1 --no-tags "file://$tmp/origin.git" "$tmp/checkout"
cd "$tmp/checkout"

mkdir "$tmp/bin"
cat > "$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
set -eu
case "$2" in
  view) echo "${PUBLISHED_RELEASE:-true}" ;;
  download) printf '%s\n' "$TESTED_REVISION" ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"
export GITHUB_OUTPUT="$tmp/output"
export TESTED_REVISION="$first"
expect_pin() {
  printf 'tag=%s\nrevision=%s\n' "$1" "$2" | diff - "$GITHUB_OUTPUT"
}

# Before bootstrap, schedule and refresh have no production code to use.
touch "$GITHUB_OUTPUT"
bash "$script" resolve
test ! -s "$GITHUB_OUTPUT"

# Resolving and testing a candidate does not update production. Only a
# separate record call, made after Pages deploy succeeds, changes it.
bash "$script" resolve v1.0.0
expect_pin v1.0.0 "$first"
: > "$GITHUB_OUTPUT"
bash "$script" resolve
test ! -s "$GITHUB_OUTPUT"
bash "$script" record v1.0.0 "$first"
bash "$script" resolve
expect_pin v1.0.0 "$first"
test "$(git rev-parse HEAD)" = "$main"

# Reject unpublished releases and mismatched tag/CI revisions. Production
# keeps the old pin both times.
if PUBLISHED_RELEASE=false bash "$script" resolve v1.1.0; then exit 1; fi
if bash "$script" resolve v1.1.0; then exit 1; fi
: > "$GITHUB_OUTPUT"
bash "$script" resolve
expect_pin v1.0.0 "$first"

export TESTED_REVISION="$second"
: > "$GITHUB_OUTPUT"
bash "$script" resolve v1.1.0
expect_pin v1.1.0 "$second"
bash "$script" record v1.1.0 "$second"
: > "$GITHUB_OUTPUT"
bash "$script" resolve
expect_pin v1.1.0 "$second"

export TESTED_REVISION="$first"
: > "$GITHUB_OUTPUT"
bash "$script" resolve v1.0.0
expect_pin v1.0.0 "$first"
bash "$script" record v1.0.0 "$first"
bash "$script" record v1.0.0 "$first"
: > "$GITHUB_OUTPUT"
bash "$script" resolve
expect_pin v1.0.0 "$first"
test "$(git ls-remote origin refs/heads/scan-results | cut -f1)" = "$main"
echo "Production bootstrap, promotion, failed candidate, refresh and rollback passed."

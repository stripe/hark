#!/usr/bin/env bash
set -euo pipefail

action_script=$(cd "$(dirname "$0")" && pwd)/release-pr.sh
test_root=$(mktemp -d "${RUNNER_TEMP:-$PWD}/hark-release-test.XXXXXXXX")
trap 'rm -r -- "$test_root"' EXIT
export RUNNER_TEMP="$test_root"
export GITHUB_OUTPUT="$test_root/output"
export MODE=update PREPARE_COMMAND
mkdir "$test_root/repo"
cd "$test_root/repo"
git init -q
git config user.email test@example.com
git config user.name Test
mkdir -p .hark packages/binaries packages/syntax/.hark packages/terraform/.hark
touch .hark/fixture packages/{syntax,terraform}/.hark/fixture
for file in version packages/{binaries,syntax}/version; do printf '1.0.0\n' > "$file"; done
git add .
git commit -qm base
base_commit=$(git rev-parse HEAD)
base_tree=$(git rev-parse 'HEAD^{tree}')

hark() {
  case "$1" in
    inspect)
      [[ "$2" == --next-version ]]
      changes=$(cat)
      case "$PWD" in
        */terraform) jq -cn --argjson changes "$changes" '{currentVersion:"2.0.0",version:"2.0.1",hasPendingChanges:($changes | length > 0)}' ;;
        *) jq -cn --argjson changes "$changes" '{currentVersion:"1.0.0",version:"1.0.1",hasPendingChanges:($changes | length > 0)}' ;;
      esac
      ;;
    changes)
      [[ "$2" == --unreleased ]]
      case "$PWD" in
        */syntax|*/terraform)
          if [[ "${PENDING:-}" == true ]]; then printf '["authored.change.md"]\n'; else printf '[]\n'; fi ;;
        *)
          if [[ -f dependency.change.md ]]; then printf '["dependency.change.md"]\n'; else printf '[]\n'; fi ;;
      esac
      ;;
    release)
      [[ "$2" == --date && "$4" == -- && "$5" == 1.0.1 ]]
      printf '%s\n' "$3" > released-date
      ;;
    *) return 1 ;;
  esac
}
export -f hark

prepare() {
  : > "$GITHUB_OUTPUT"
  bash "$action_script" prepare
}

date() {
  [[ "$*" == '-u +%F' ]] || return 1
  if [[ "$MODE" == update ]]; then
    printf '%s\n' 2026-09-09
  else
    printf '%s\n' 2026-09-10
  fi
}
export -f date

prepare_release() {
  jq -e 'map(.root) == [".", "packages/syntax", "packages/terraform"] and map(.hasPendingChanges) == [false, true, true]' "$1" >/dev/null
  [[ $# == 2 ]]
  printf '1.0.1\n' > version
  printf '1.0.1\n' > packages/binaries/version
  printf '%s\n' "$2" > dependency.change.md
  printf '%s\n' '[{"root":".","packages":["core","binaries"]}]'
}
export -f prepare_release

PREPARE_COMMAND=false
prepare
[[ $(sed -n 's/^tree=//p' "$GITHUB_OUTPUT") == "$base_tree" ]]

export PENDING=true
PREPARE_COMMAND="printf '[]\\n'"
prepare
[[ $(sed -n 's/^tree=//p' "$GITHUB_OUTPUT") == "$base_tree" ]]

for invalid in 'not json' '[{"root":"other","packages":["core"]}]'   '[{"root":".","packages":["core"]},{"root":".","packages":["binaries"]}]'; do
  export invalid
  PREPARE_COMMAND='printf "%s\\n" "$invalid"; :'
  if prepare; then
    echo 'Accepted an invalid selection' >&2
    exit 1
  fi
done
PREPARE_COMMAND='printf extra > extra; printf "[]\\n"; :'
if prepare; then
  echo 'Accepted changes without a selection' >&2
  exit 1
fi
git restore --source="$base_commit" --staged --worktree -- .
# A YAML literal-block input includes its trailing newline.
PREPARE_COMMAND=$'prepare_release\n'
prepare
prepared_date=$(sed -n 's/^effective-date=//p' "$GITHUB_OUTPUT")
[[ "$prepared_date" == 2026-09-09 && $(cat released-date) == "$prepared_date" ]]
prepared_tree=$(sed -n 's/^tree=//p' "$GITHUB_OUTPUT")
summary_path=$(sed -n 's/^summary-path=//p' "$GITHUB_OUTPUT")
diff -u - "$summary_path" <<'SUMMARY'
## Packages to release

- <code>binaries</code> at <code>1.0.1</code>
- <code>core</code> at <code>1.0.1</code>
SUMMARY
export HEAD_SHA
HEAD_SHA=$(GIT_AUTHOR_DATE="$prepared_date 00:00:00 +0000" git commit-tree "$prepared_tree" -p "$base_commit" -m 'Version packages')
git restore --source="$base_commit" --staged --worktree -- .

MODE=check
prepare
[[ $(sed -n 's/^tree=//p' "$GITHUB_OUTPUT") == "$prepared_tree" ]]
git restore --source="$base_commit" --staged --worktree -- .
prepare_extra() {
  prepare_release "$@"
  printf extra > extra
}
export -f prepare_extra
PREPARE_COMMAND=prepare_extra
if prepare; then
  echo 'Check accepted an unexpected file' >&2
  exit 1
fi

gh() {
  case "$1 $2" in
    'api repos/test/repo/git/ref/heads/master') printf '%s\n' "$BASE_SHA" ;;
    'api '*'/git/commits/'*) jq -n --arg tree "$TREE" --arg base "$BASE_SHA" '{tree: {sha: $tree}, parents: [{sha: $base}]}' ;;
    'pr view') jq -n --arg head "$OLD_HEAD_SHA" --rawfile body "$RUNNER_TEMP/pr-body" '{state:"OPEN", headRefOid:$head, autoMergeRequest:null, body:$body}' ;;
    'pr create'|'pr edit')
      cp -- "${@: -1}" "$RUNNER_TEMP/pr-body"
      printf '%s\n' "$2" >> "$RUNNER_TEMP/pr-writes"
      printf 'https://github.com/test/repo/pull/42\n'
      ;;
    *) return 1 ;;
  esac
}
export -f gh
export GH_REPO=test/repo BASE_BRANCH=master HEAD_BRANCH=release/version-packages PR_BODY='Initial instructions'
export BASE_SHA="$base_commit" TREE="$prepared_tree" PROPOSAL_BASE_TREE="$base_tree" SUMMARY_PATH="$summary_path"
export OLD_HEAD_SHA="$HEAD_SHA" PR_NUMBER='' FROZEN=false
bash "$action_script" update
grep -Fx 'Initial instructions' "$RUNNER_TEMP/pr-body"
grep -Fx -- '- <code>core</code> at <code>1.0.1</code>' "$RUNNER_TEMP/pr-body"

PR_NUMBER=42
bash "$action_script" update
[[ $(cat "$RUNNER_TEMP/pr-writes") == create ]]

printf '\nReviewer notes\n' >> "$RUNNER_TEMP/pr-body"
SUMMARY_PATH="$RUNNER_TEMP/refreshed-summary"
sed 's/1\.0\.1/1.0.2/g' "$summary_path" > "$SUMMARY_PATH"
bash "$action_script" update
diff -u - "$RUNNER_TEMP/pr-body" <<'BODY'
Initial instructions

<!-- hark-release-summary:start -->
## Packages to release

- <code>binaries</code> at <code>1.0.2</code>
- <code>core</code> at <code>1.0.2</code>
<!-- hark-release-summary:end -->

Reviewer notes
BODY
[[ $(cat "$RUNNER_TEMP/pr-writes") == $'create\nedit' ]]

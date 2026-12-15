#!/usr/bin/env bash
set -euo pipefail

fail() { printf '%s\n' "$*" >&2; exit 1; }
output() { printf '%s=%s\n' "$1" "$2" >> "$GITHUB_OUTPUT"; }
title='Version packages'

case "$1" in
  state)
    case "$MODE" in
      check)
        [[ "$HEAD_SHA" =~ ^[0-9a-f]{40}$ ]] || fail 'Check mode requires a full head SHA'
        ;;
      update)
        [[ -n "$GH_TOKEN" ]] || fail 'Update mode requires a PR creator token'
        [[ "$BASE_BRANCH" != "$HEAD_BRANCH" ]] || fail 'Release branches must be distinct'
        git check-ref-format "refs/heads/$BASE_BRANCH"
        git check-ref-format "refs/heads/$HEAD_BRANCH"
        pulls=$(gh pr list --base "$BASE_BRANCH" --head "$HEAD_BRANCH" --json number,headRefOid,isCrossRepository,autoMergeRequest,title,author)
        jq -e 'length <= 1' <<< "$pulls" >/dev/null || fail 'Multiple open release PRs'
        old_head=$(gh api "repos/$GH_REPO/git/matching-refs/heads/$HEAD_BRANCH" | jq -r --arg ref "refs/heads/$HEAD_BRANCH" '.[] | select(.ref == $ref) | .object.sha')
        if [[ $(jq length <<< "$pulls") == 1 ]]; then
          jq -e --arg title "$title" --arg head "$old_head" --arg login "$EXPECTED_CREATOR" \
            '.[0] | .isCrossRepository == false and .title == $title and .headRefOid == $head and ($login == "" or .author.login == $login)' \
            <<< "$pulls" >/dev/null || fail 'Unexpected PR using the reserved release branch'
          output pull-request-number "$(jq -r '.[0].number' <<< "$pulls")"
          output frozen "$(jq '.[0].autoMergeRequest != null' <<< "$pulls")"
        fi
        output old-head-sha "$old_head"
        ;;
      *) fail "Unknown mode: $MODE" ;;
    esac
    ;;
  prepare)
    [[ -z $(git status --porcelain) ]] || fail 'Preparation requires a clean checkout'
    BASE_SHA=$(git rev-parse HEAD)
    base_tree=$(git rev-parse 'HEAD^{tree}')
    if [[ "$MODE" == check ]]; then
      [[ $(git rev-list --parents -n 1 "$HEAD_SHA") == "$HEAD_SHA $BASE_SHA" ]] || fail 'The proposed commit must have the checked-out base as its only parent'
      effective_date=$(git show -s --format=%as "$HEAD_SHA")
    else
      effective_date=$(date -u +%F)
    fi
    roots=$(mktemp "$RUNNER_TEMP/hark-roots.XXXXXXXX")
    git ls-files -z -- '.hark/**' ':(glob)**/.hark/**' | jq -jRs '
      split("\u0000") | map(select(length > 0)
        | capture("^(?:(?<root>.*)/)?[.]hark/") | .root // ".")
      | unique[] | ., "\u0000"
    ' > "$roots"
    candidates=$(mktemp "$RUNNER_TEMP/hark-candidates.XXXXXXXX")
    while IFS= read -r -d '' root; do
      candidate=$(cd -- "$root" && hark changes --unreleased | hark inspect --next-version)
      jq -c --arg root "$root" 'objects | . + {root: $root}' <<< "$candidate"
    done < "$roots" | jq -s . > "$candidates"

    selected=$(mktemp "$RUNNER_TEMP/hark-selected.XXXXXXXX")
    if jq -e 'any(.[]; .hasPendingChanges)' "$candidates" >/dev/null; then
      bash -euo pipefail -c "$(printf '%s' "$PREPARE_COMMAND")"' "$@"' hark-prepare "$candidates" "$effective_date" > "$selected"
    else
      printf '[]\n' > "$selected"
    fi
    [[ $(git rev-parse HEAD) == "$BASE_SHA" ]] || fail 'The prepare command must not commit'
    jq -es --slurpfile candidates "$candidates" '
      ($candidates[0] | INDEX(.root)) as $byRoot
      | length == 1 and (.[0] | type == "array"
        and all(.[]; type == "object" and (.root | type == "string" and in($byRoot))
          and (.packages | type == "array" and length > 0
            and all(.[]; type == "string" and length > 0 and (test("[[:cntrl:]]") | not))))
        and (map(.root) | length == (unique | length))
        and ([.[].packages[]] | length == (unique | length)))
    ' "$selected" >/dev/null || fail 'Prepare command must return a JSON array of unique candidate roots and their package names'
    selected_count=$(jq length "$selected")
    while IFS= read -r -d '' root && IFS= read -r -d '' version; do
      (
        cd -- "$root"
        changes=$(hark changes --unreleased)
        jq -e 'length > 0' <<< "$changes" >/dev/null || fail "Selected Hark root has no pending changefiles: $root"
        hark release --date "$effective_date" -- "$version"
      )
    done < <(jq -j --slurpfile candidates "$candidates" '
      ($candidates[0] | INDEX(.root)) as $byRoot | .[]
      | .root, "\u0000", $byRoot[.root].version, "\u0000"
    ' "$selected")
    git add -A
    generated_tree=$(git write-tree)
    if [[ "$selected_count" == 0 && "$generated_tree" != "$base_tree" ]]; then
      fail 'Prepare command changed files without selecting any releases'
    fi
    if [[ "$MODE" == check ]]; then
      [[ "$generated_tree" != "$base_tree" ]] || fail 'No release changes were generated'
      [[ "$generated_tree" == "$(git rev-parse "$HEAD_SHA^{tree}")" ]] || fail 'Release PR does not match the generated release tree'
    elif [[ "$generated_tree" != "$base_tree" ]]; then
      summary=$(mktemp "$RUNNER_TEMP/hark-summary.XXXXXXXX")
      jq -r --slurpfile candidates "$candidates" '
        def code: "<code>" + @html + "</code>";
        ($candidates[0] | INDEX(.root)) as $byRoot
        | [.[] | .root as $root | .packages[] | {name: ., version: $byRoot[$root].version}]
        | sort_by(.name)
        | ["## Packages to release", "", (map("- \(.name | code) at \(.version | code)") | join("\n"))] | join("\n")
      ' "$selected" > "$summary"
      output summary-path "$summary"
    fi
    output base-sha "$BASE_SHA"
    output effective-date "$effective_date"
    output tree "$generated_tree"
    output base-tree "$base_tree"
    ;;
  update)
    if [[ "$FROZEN" == true ]]; then
      output pull-request-number "$PR_NUMBER"
      exit 0
    fi
    live_base=$(gh api "repos/$GH_REPO/git/ref/heads/$BASE_BRANCH" --jq '.object.sha')
    [[ "$BASE_SHA" == "$live_base" ]] || fail 'The base branch advanced during preparation'
    current='{}'
    if [[ -n "$PR_NUMBER" ]]; then
      current=$(gh pr view "$PR_NUMBER" --json state,headRefOid,autoMergeRequest,body)
      jq -e --arg head "$OLD_HEAD_SHA" '.state == "OPEN" and .headRefOid == $head and .autoMergeRequest == null' <<< "$current" >/dev/null || fail 'The PR changed during preparation'
    fi
    if [[ "$TREE" == "$PROPOSAL_BASE_TREE" ]]; then
      if [[ -n "$PR_NUMBER" ]]; then
        gh pr close "$PR_NUMBER"
      fi
      exit 0
    fi
    body=$(mktemp "$RUNNER_TEMP/hark-release-body.XXXXXXXX")
    jq -jr --rawfile summary "$SUMMARY_PATH" --arg initial "$PR_BODY" '
      "<!-- hark-release-summary:start -->" as $start | "<!-- hark-release-summary:end -->" as $end
      | ($start + "\n" + $summary + $end) as $section
      | (.body // $initial) as $body
      | if ($body | contains($start) or contains($end)) then
          ($body | split($start)) as $parts
          | if ($parts | length) != 2 or ($parts[0] | contains($end)) then error("Invalid Hark summary markers")
            else ($parts[1] | split($end)) as $tail
              | if ($tail | length) != 2 then error("Invalid Hark summary markers")
                else $parts[0] + $section + $tail[1] end end
        else $body + (if $body == "" then "" else "\n\n" end) + $section + "\n" end
    ' <<< "$current" > "$body"
    if [[ -n "$OLD_HEAD_SHA" ]]; then
      existing=$(gh api "repos/$GH_REPO/git/commits/$OLD_HEAD_SHA" | jq -r '[.tree.sha, (.parents | map(.sha) | join(" "))] | @tsv')
    else
      existing=''
    fi
    if [[ "$existing" != "$TREE"$'\t'"$BASE_SHA" ]]; then
      commit=$(GIT_AUTHOR_DATE="$EFFECTIVE_DATE 00:00:00 +0000" \
        git -c user.name='Release automation' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
        commit-tree "$TREE" -p "$BASE_SHA" -m "$title")
      git -c credential.helper= -c 'credential.helper=!gh auth git-credential' push \
        "--force-with-lease=refs/heads/$HEAD_BRANCH:$OLD_HEAD_SHA" \
        "https://github.com/$GH_REPO.git" "$commit:refs/heads/$HEAD_BRANCH"
    fi
    if [[ -z "$PR_NUMBER" ]]; then
      url=$(gh pr create --base "$BASE_BRANCH" --head "$HEAD_BRANCH" --title "$title" --body-file "$body")
      PR_NUMBER=${url##*/}
    elif ! jq -e --rawfile body "$body" '.body == $body' <<< "$current" >/dev/null; then
      gh pr edit "$PR_NUMBER" --body-file "$body"
    fi
    output pull-request-number "$PR_NUMBER"
    ;;
  *) fail "Unknown step: $1" ;;
esac

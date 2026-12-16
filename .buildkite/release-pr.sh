#!/usr/bin/env bash
set -euo pipefail

repo=buildkite/go-buildkite
api_base="https://api.github.com/repos/$repo"

fail() {
  echo "Error: $*" >&2
  exit 1
}

github_get() {
  local path=$1 body status=0
  local -a headers=(
    -H 'Accept: application/vnd.github+json'
    -H 'X-GitHub-Api-Version: 2022-11-28'
  )
  if [[ -n "${token:-}" ]]; then
    headers+=(-H "Authorization: Bearer $token")
  fi
  body=$(curl --silent --show-error --fail-with-body "${headers[@]}" "$api_base/$path") || status=$?
  if [[ "$status" != 0 ]]; then
    [[ -z "$body" ]] || printf '%s\n' "$body" >&2
    return "$status"
  fi
  printf '%s' "$body"
}

github_post() {
  local path=$1 body status=0
  body=$(curl --silent --show-error --fail-with-body \
    -H 'Accept: application/vnd.github+json' \
    -H 'X-GitHub-Api-Version: 2022-11-28' \
    -H "Authorization: Bearer $token" \
    -H 'Content-Type: application/json' \
    --data-binary @- \
    "$api_base/$path") || status=$?
  if [[ "$status" != 0 ]]; then
    [[ -z "$body" ]] || printf '%s\n' "$body" >&2
    return "$status"
  fi
  printf '%s' "$body"
}

github_status() {
  local path=$1
  curl --silent --show-error --output /dev/null --write-out '%{http_code}' \
    -H 'Accept: application/vnd.github+json' \
    -H 'X-GitHub-Api-Version: 2022-11-28' \
    -H "Authorization: Bearer $token" \
    "$api_base/$path"
}

top_heading() {
  local rev=$1
  git show "$rev:CHANGELOG.md" | awk '/^## / && !found++ { print }'
}

extract_heading_version() {
  local heading=$1
  local pattern='^## \[(v5\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))\]'
  [[ "$heading" =~ $pattern ]] || return 1
  printf '%s' "${BASH_REMATCH[1]}"
}

version_gt() {
  local a=${1#v} b=${2#v}
  [[ "$a" != "$b" && $(printf '%s\n' "$a" "$b" | sort -t. -k1,1n -k2,2n -k3,3n | tail -1) == "$a" ]]
}

parse_release_notes() {
  local base=$1 previous_heading previous_version
  notes=$(git show HEAD:CHANGELOG.md | awk '/^## / { section++ } section == 1')
  heading=${notes%%$'\n'*}
  version=$(extract_heading_version "$heading") || fail "Add a stable v5 release heading (## [v5.x.y]) at the top of CHANGELOG.md"
  if [[ "$notes" != *$'\n'* || "${notes#*$'\n'}" != *[![:space:]]* ]]; then
    fail "Add release notes under $heading in CHANGELOG.md"
  fi
  previous_heading=$(top_heading "$base")
  if [[ -n "$previous_heading" ]]; then
    previous_version=$(extract_heading_version "$previous_heading") || fail "Previous CHANGELOG.md heading is not a stable v5 version: $previous_heading"
    version_gt "$version" "$previous_version" || fail "CHANGELOG.md version $version must be newer than $previous_version"
  fi
}

remote_v5_tags() {
  # Fail on remote errors so a network failure is never mistaken for a missing tag.
  v5_tags=$(git ls-remote --tags origin 'refs/tags/v5.*')
  local latest_bare
  latest_bare=$(printf '%s\n' "$v5_tags" | awk '$2 ~ /^refs\/tags\/v5\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/ {sub("refs/tags/v", "", $2); print $2}' | sort -t. -k1,1n -k2,2n -k3,3n | tail -1)
  [[ -n "$latest_bare" ]] || fail "No released v5 tag found on origin"
  latest_tag="v${latest_bare}"
}

tag_commit_for() {
  local tag=$1 refs
  refs=$(git ls-remote --tags origin "refs/tags/$tag" "refs/tags/$tag^{}")
  awk '$2 ~ /\^\{\}$/ { peeled = $1 } { obj = $1 } END { print (peeled ? peeled : obj) }' <<< "$refs"
}

check_pr() {
  if [[ "${BUILDKITE_PULL_REQUEST:-false}" == false || -z "${BUILDKITE_PULL_REQUEST:-}" ]]; then
    exit 0
  fi

  token="${GH_TOKEN:-${GITHUB_TOKEN:-${MISE_GITHUB_TOKEN:-}}}"
  local pr base_ref base_repo pr_title has_release_label has_release_title
  pr=$(github_get "pulls/${BUILDKITE_PULL_REQUEST}") || fail "Could not read PR #${BUILDKITE_PULL_REQUEST}"
  base_ref=$(jq -r '.base.ref // ""' <<< "$pr")
  base_repo=$(jq -r '.base.repo.full_name // ""' <<< "$pr")
  pr_title=$(jq -r '.title // ""' <<< "$pr")
  has_release_label=$(jq -r 'any(.labels[]?; .name == "release")' <<< "$pr")
  has_release_title=$(jq -r '(.title // "") | test("^release:"; "i")' <<< "$pr")

  if [[ "$base_ref" != main || "$base_repo" != "$repo" ]]; then
    if [[ "$has_release_label" == true || "$has_release_title" == true ]]; then
      fail "Release PRs must target main on $repo"
    fi
    exit 0
  fi

  git fetch --no-tags origin main
  local base head_heading base_heading head_version base_version top_changed=false
  base=$(git merge-base HEAD FETCH_HEAD)
  head_heading=$(top_heading HEAD)
  base_heading=$(top_heading "$base")
  if [[ "$head_heading" != "$base_heading" ]]; then
    if ! head_version=$(extract_heading_version "$head_heading"); then
      top_changed=true
    else
      base_version=$(extract_heading_version "$base_heading" 2>/dev/null || true)
      if [[ "$head_version" != "$base_version" ]]; then
        top_changed=true
      fi
    fi
  fi

  if [[ "$top_changed" != true && "$has_release_label" != true && "$has_release_title" != true ]]; then
    exit 0
  fi

  parse_release_notes "$base"
  remote_v5_tags
  if printf '%s\n' "$v5_tags" | awk '{print $2}' | grep -Fx "refs/tags/$version" >/dev/null; then
    fail "Tag $version already exists"
  fi
  version_gt "$version" "$latest_tag" || fail "CHANGELOG.md version $version must be newer than released tag $latest_tag"
  [[ "$pr_title" == "release: $version" ]] || fail "Release PR title must be 'release: $version' (got '$pr_title')"
  [[ "$has_release_label" == true ]] || fail "Release PR must have the 'release' label"
}

publish_release() {
  [[ "${BUILDKITE_PIPELINE_SLUG:-}" == go-buildkite-release &&
     "${BUILDKITE_BRANCH:-}" == main &&
     "${BUILDKITE_PULL_REQUEST:-false}" == false &&
     -z "${BUILDKITE_TAG:-}" &&
     "${BUILDKITE_SOURCE:-}" == webhook &&
     "${BUILDKITE_GITHUB_EVENT:-}" == push ]] || fail "Only main push webhook builds in go-buildkite-release can publish"

  local commit
  commit=$(git rev-parse HEAD)
  [[ "${BUILDKITE_COMMIT:-}" == "$commit" ]] || fail "Checkout does not match the build commit"

  token="${MISE_GITHUB_TOKEN:-}"
  local pulls match_count pr_number pr_title
  pulls=$(github_get "commits/$commit/pulls?per_page=100") || fail "Could not look up PRs for $commit"
  match_count=$(jq -r --arg commit "$commit" --arg repo "$repo" '[.[] | select(
    .merge_commit_sha == $commit and .merged_at != null and
    .base.ref == "main" and .base.repo.full_name == $repo)] | length' <<< "$pulls")
  if [[ "$match_count" == 0 ]]; then
    echo "No merged PR for $commit; skipping publication."
    exit 0
  fi
  if [[ "$match_count" != 1 ]]; then
    fail "Expected one merged PR for $commit (found $match_count)"
  fi
  pr_number=$(jq -r --arg commit "$commit" --arg repo "$repo" '.[] | select(
    .merge_commit_sha == $commit and .merged_at != null and
    .base.ref == "main" and .base.repo.full_name == $repo) | .number' <<< "$pulls")
  pr_title=$(jq -r --arg commit "$commit" --arg repo "$repo" '.[] | select(
    .merge_commit_sha == $commit and .merged_at != null and
    .base.ref == "main" and .base.repo.full_name == $repo) | .title' <<< "$pulls")

  # Reconstruct label and title state at merge time so post-merge edits
  # cannot retroactively authorize a release or break retries.
  local labeled=false merged=false saw_post_merge_rename=false merge_title="" page events line kind value
  for ((page = 1; ; page++)); do
    events=$(github_get "issues/$pr_number/events?per_page=100&page=$page") || fail "Could not read events for PR #$pr_number"
    while IFS= read -r line; do
      kind=${line%%$'\t'*}
      value=${line#*$'\t'}
      case "$kind" in
        labeled)
          if [[ "$merged" != true ]]; then labeled=true; fi
          ;;
        unlabeled)
          if [[ "$merged" != true ]]; then labeled=false; fi
          ;;
        merged)
          merged=true
          ;;
        renamed)
          if [[ "$merged" == true && "$saw_post_merge_rename" != true ]]; then
            merge_title=$value
            saw_post_merge_rename=true
          fi
          ;;
      esac
    done < <(jq -r --arg commit "$commit" '.[] |
      if .event == "merged" and .commit_id == $commit then "merged\t"
      elif (.event == "labeled" or .event == "unlabeled") and .label.name == "release" then "\(.event)\t"
      elif .event == "renamed" and (.rename.from | type == "string") then "renamed\t\(.rename.from)"
      else empty end' <<< "$events")
    if [[ "$saw_post_merge_rename" == true || $(jq 'length' <<< "$events") -lt 100 ]]; then
      break
    fi
  done

  if [[ "$merged" != true ]]; then
    fail "Could not confirm the merge event for PR #$pr_number"
  fi
  if [[ "$saw_post_merge_rename" != true ]]; then
    merge_title=$pr_title
  fi

  local has_release_title
  has_release_title=$(jq -Rn --arg title "$merge_title" '$title | test("^release:"; "i")')
  if [[ "$labeled" != true && "$has_release_title" != true ]]; then
    echo "PR #$pr_number was not marked for release at merge; skipping publication."
    exit 0
  fi
  if [[ "$labeled" != true ]]; then
    fail "PR #$pr_number had release title '$merge_title' at merge without the 'release' label"
  fi

  parse_release_notes "$commit^"
  [[ "$merge_title" == "release: $version" ]] || fail "Release PR #$pr_number title at merge must be 'release: $version' (got '$merge_title')"

  .buildkite/steps/lint.sh
  go test -count=1 ./...
  go test ./.buildkite

  # Check remote tag after CI passes so retries cannot publish against a moved tag.
  local tag_commit
  tag_commit=$(tag_commit_for "$version")
  if [[ -n "$tag_commit" && "$tag_commit" != "$commit" ]]; then
    fail "Tag $version already points to $tag_commit, not $commit"
  fi

  token=$(buildkite-agent secret get GO_BUILDKITE_RELEASE_TOKEN)
  [[ -n "$token" ]] || fail "GO_BUILDKITE_RELEASE_TOKEN is empty"

  if [[ -z "$tag_commit" ]]; then
    jq -n --arg ref "refs/tags/$version" --arg sha "$commit" '{ref: $ref, sha: $sha}' |
      github_post git/refs >/dev/null
  else
    # A retry can find a tag created by an earlier attempt, with or without a release.
    local status
    status=$(github_status "releases/tags/$version")
    case "$status" in
      200)
        echo "$version is already published."
        exit 0
        ;;
      404)
        ;;
      *)
        fail "Could not look up the release for $version (HTTP $status)"
        ;;
    esac
  fi

  jq -n --arg tag "$version" --arg commit "$commit" --arg body "$notes" \
    '{tag_name: $tag, target_commitish: $commit, name: $tag, body: $body, make_latest: "legacy"}' |
    github_post releases | jq -er .html_url
}

case "${1:-}" in
  check)
    check_pr
    ;;
  publish)
    publish_release
    ;;
  *)
    fail "Usage: $0 check | publish"
    ;;
esac

#!/usr/bin/env bash
# Compare individual file blobs. Exit 1 for changes and 2 for incomplete evidence.
set -euo pipefail
cd "$(dirname "$0")"
rows=$(jq -er '
  if type == "array" and length > 0 and all(.[];
    (.repo | test("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$")) and
    (.path | test("^[A-Za-z0-9_./-]+$")) and
    (.ref | test("^[0-9a-f]{40}$")) and
    (.skills | type == "array" and length > 0 and all(.[]; test("^go-[a-z-]+$")))
  ) then .[] | [.repo,.ref,.path,(.skills | join(", "))] | @tsv
  else error("invalid source manifest") end
' source-versions.json) || exit 2

sha() {
  local value
  value=$(gh api "$1" --jq '.sha') || return 1
  [[ $value =~ ^[0-9a-f]{40}$ ]] || return 1
  printf '%s' "$value"
}

status=0
previous=
while IFS=$'\t' read -r repo ref path skills; do
  if [[ $repo != "$previous" ]]; then
    head=$(sha "repos/$repo/commits/HEAD") || head=
    previous=$repo
  fi
  endpoint="repos/$repo/contents/$path"
  if [[ -z $head ]] || ! baseline=$(sha "$endpoint?ref=$ref") || ! current=$(sha "$endpoint?ref=$head"); then
    printf -- '- UNAVAILABLE %s/%s (%s)\n' "$repo" "$path" "$skills"
    status=2
  elif [[ $baseline != "$current" ]]; then
    url="https://github.com/$repo"
    printf -- '- CHANGED [%s/%s](%s/compare/%s...%s) ([reviewed](%s/blob/%s/%s), [current](%s/blob/%s/%s)) (%s)\n' \
      "$repo" "$path" "$url" "$ref" "$head" "$url" "$ref" "$path" "$url" "$head" "$path" "$skills"
    if [[ $status == 0 ]]; then status=1; fi
  else
    printf -- '- OK %s/%s\n' "$repo" "$path"
  fi
done <<< "$rows"
exit "$status"

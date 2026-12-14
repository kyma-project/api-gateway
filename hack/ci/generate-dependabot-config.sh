#!/usr/bin/env bash

# Generates .github/dependabot.yml from templates.
# Requires: gh CLI (authenticated), jq, envsubst

set -euo pipefail
script_dir="$(dirname "$(readlink -f "$0")")"
# shellcheck source=./common.sh
source "${script_dir}/common.sh"

require_tools gh jq envsubst
require_vars MAINTAINED_RELEASE_BRANCHES_COUNT

github_dir="${script_dir}/../../.github"
header_tmpl="${github_dir}/dependabot.header.yml.tmpl"
main_tmpl="${github_dir}/dependabot.main.yml.tmpl"
release_tmpl="${github_dir}/dependabot.release.yml.tmpl"
dependabot_file="${github_dir}/dependabot.yml"

repository=$(gh repo view --json nameWithOwner -q .nameWithOwner)

release_branches_str=$(
  gh api --paginate "repos/${repository}/branches" \
    | jq -r '.[].name' \
    | grep -E '^release-[0-9]+\.[0-9]+$' \
    | sort -t'-' -k2 -V -r \
    | head -"${MAINTAINED_RELEASE_BRANCHES_COUNT}"
)
# shellcheck disable=SC2206
IFS=$'\n' read -r -d '' -a release_branches <<< "${release_branches_str}" || true

echo "Generating ${dependabot_file} for branches: ${release_branches[*]}"

{
  cat "${header_tmpl}"
  cat "${main_tmpl}"
  for branch in "${release_branches[@]}"; do
    TARGET_BRANCH="${branch}" envsubst < "${release_tmpl}"
  done
} > "${dependabot_file}"

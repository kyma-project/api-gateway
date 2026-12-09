#!/usr/bin/env bash

# Verifies GitHub App token access to the project board by querying the GitHub GraphQL API
# for the project defined by PROJECT_NUMBER in the kyma-project organisation.

set -eo pipefail
script_dir="$(dirname "$(readlink -f "$0")")"
# shellcheck source=../common.sh
source "${script_dir}/../common.sh"

require_vars GH_TOKEN ORGANIZATION PROJECT_NUMBER REPO

PROJECT_DATA=$(mktemp)
trap 'rm -f "$PROJECT_DATA"' EXIT

start_group "Query GitHub project board"
if ! gh api graphql -f query='
  query($org: String!, $number: Int!) {
    organization(login: $org) {
      projectV2(number: $number) {
        id
        title
      }
    }
  }' -f org="${ORGANIZATION}" -F number="${PROJECT_NUMBER}" > "$PROJECT_DATA"; then
  >&2 echo "FAIL: GraphQL query failed — app token may lack project read permissions"
  exit 1
fi

if [ -z "$(jq -r '.data.organization.projectV2.title // empty' "$PROJECT_DATA")" ]; then
  >&2 echo "FAIL: could not retrieve project title — app token may lack access to the project board"
  cat "$PROJECT_DATA"
  exit 1
fi
end_group

echo "PASS: GitHub App token can access the project board"

start_group "Query pull requests from ${REPO}"
if ! gh pr list --repo "${REPO}" --state open --limit 1 --json number > /dev/null; then
  >&2 echo "FAIL: app token cannot list pull requests from ${REPO}"
  exit 1
fi
end_group

echo "PASS: GitHub App token can read pull requests from ${REPO}"

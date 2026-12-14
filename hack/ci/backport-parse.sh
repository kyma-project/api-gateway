#!/usr/bin/env bash
# Parses and validates the target branch from a `/backport <branch>` comment.
#
# Input:  COMMENT_BODY env var — the full PR comment body.
# Output: on success, prints the validated target branch and exits 0.
#         on any malformed command, prints nothing to stdout and exits 1.
set -uo pipefail

read -r -a fields <<<"${COMMENT_BODY#/backport}"

if [[ "${#fields[@]}" -ne 1 ]]; then
  exit 1
fi

target="${fields[0]}"

if [[ ! "$target" =~ ^release-[0-9]+\.[0-9]+$ ]]; then
  exit 1
fi

echo "$target"

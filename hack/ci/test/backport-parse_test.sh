#!/usr/bin/env bash
# Tests the target-branch parsing/validation in hack/ci/backport-parse.sh.
set -uo pipefail
SCRIPT="$(dirname "$0")/../backport-parse.sh"
fail=0

check() {
  local desc="$1" body="$2" want_rc="$3" want_out="$4"
  local out rc
  out=$(COMMENT_BODY="$body" bash "$SCRIPT" 2>/dev/null)
  rc=$?
  if [[ "$rc" != "$want_rc" ]]; then
    echo "FAIL [$desc]: rc=$rc want=$want_rc (out=$out)"
    fail=1
    return
  fi
  if [[ -n "$want_out" && "$out" != "$want_out" ]]; then
    echo "FAIL [$desc]: out='$out' want='$want_out'"
    fail=1
    return
  fi
  echo "PASS [$desc]"
}

check "valid simple"        "/backport release-2.5"     0 "release-2.5"
check "valid multi digit"   "/backport release-2.10"    0 "release-2.10"
check "valid major two dig" "/backport release-11.0"    0 "release-11.0"
check "trailing spaces"     "/backport release-2.5   "  0 "release-2.5"
check "leading extra space" "/backport   release-2.5"   0 "release-2.5"
check "reject slash"        "/backport release/2.5"     1 ""
check "reject patch"        "/backport release-2.5.1"   1 ""
check "reject no minor"     "/backport release-2"       1 ""
check "reject plain branch" "/backport main"            1 ""
check "reject non numeric"  "/backport release-x.y"     1 ""
check "no arg"              "/backport"                 1 ""
check "no arg trailing"     "/backport "                1 ""
check "extra args"          "/backport a b"             1 ""
check "path traversal"      "/backport ../evil"         1 ""
check "injection semicolon" "/backport release-2.5;rm"  1 ""
check "injection subshell"  "/backport \$(whoami)"      1 ""

if [[ "$fail" == 0 ]]; then
  echo "ALL PASS"
fi
exit $fail

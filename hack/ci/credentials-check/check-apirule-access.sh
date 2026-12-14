#!/usr/bin/env bash

# Verifies that APIRULE_V1_TEST_SIGNATURE_BASE64 contains a valid base64-encoded inline PGP-signed message
# that can be used to enable APIRule v1 in tests. It is not a credential — the value is not secret,
# as security relies on the signing key, not the message itself.
# Uses the same gopenpgp/v3 library as the controller (supports OpenPGP v6 / RFC 9580).

set -eo pipefail
script_dir="$(dirname "$(readlink -f "$0")")"
# shellcheck source=../common.sh
source "${script_dir}/../common.sh"

require_vars APIRULE_V1_TEST_SIGNATURE_BASE64

start_group "Verify PGP signature"
go run "${script_dir}/verify-apirule-access/main.go"
end_group

echo "PASS: APIRULE_V1_TEST_SIGNATURE_BASE64 signature is valid"

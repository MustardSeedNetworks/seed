#!/usr/bin/env bash
# Fail a release build that is not compiled with the Go version go.mod demands.
#
# The release containers ship an older Go and rely on the go command's own
# toolchain switch (GOTOOLCHAIN=auto, checksum-verified through the Go module
# mirror and sumdb) to fetch the one go.mod names. That switch silently stops
# working under GOTOOLCHAIN=local or an offline runner, and the build then
# either fails late or ships a stdlib missing the security fixes. This makes the
# version an explicit gate instead of an assumption.
#
#   assert-release-go.sh              the go command in use matches go.mod
#   assert-release-go.sh PATH...      every Go binary under each PATH matches too
set -euo pipefail

want="go$(awk '$1 == "go" { print $2; exit }' go.mod)"

if [[ $# -eq 0 ]]; then
  got="$(go version | awk '{ print $3 }')"
  if [[ "$got" != "$want" ]]; then
    echo "::error::release toolchain is $got, go.mod requires $want" >&2
    exit 1
  fi
  echo "release toolchain: $got"
  exit 0
fi

checked=0
while IFS= read -r -d '' file; do
  # Archives, packages and checksums are not Go binaries; go version rejects them.
  got="$(go version "$file" 2>/dev/null | awk '{ print $2 }')" || true
  if [[ -z "$got" ]]; then
    continue
  fi
  if [[ "$got" != "$want" ]]; then
    echo "::error::$file was built with $got, go.mod requires $want" >&2
    exit 1
  fi
  checked=$((checked + 1))
done < <(find "$@" -type f -print0)

if [[ $checked -eq 0 ]]; then
  echo "::error::no Go binaries found under $*" >&2
  exit 1
fi
echo "$checked release binaries built with $want"

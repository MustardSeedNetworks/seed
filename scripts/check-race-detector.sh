#!/bin/sh
#
# Prove that the race detector still sees Seed's own code around SQLite.
#
#   ./scripts/check-race-detector.sh [go test flags]
#
# CI builds the SQLite library without race checking, because it is most of the
# cost of a race run. Pass the flags that run uses: every race made on purpose in
# internal/database/testdata/racecheck has to be reported, and the test without
# one has to pass.
set -eu

cd "$(dirname -- "$0")/.."
pkg=./internal/database/testdata/racecheck
out=$(mktemp)
trap 'rm -f "$out"' EXIT

if ! go test -race -count=1 "$@" -run '^TestControl$' "$pkg" >"$out" 2>&1; then
  cat "$out"
  echo 'the test without a race failed' >&2
  exit 1
fi

races=$(go test -race "$@" -list '^TestRace' "$pkg" | grep '^TestRace')
if [ "$(echo "$races" | wc -w)" -lt 3 ]; then
  echo "found fewer than the 3 races made on purpose: $races" >&2
  exit 1
fi
for name in $races; do
  if go test -race -count=1 "$@" -run "^$name\$" "$pkg" >"$out" 2>&1 ||
    ! grep -q 'WARNING: DATA RACE' "$out" || ! grep -q -- "--- FAIL: $name " "$out"; then
    cat "$out"
    echo "$name: the race detector did not report the race" >&2
    exit 1
  fi
  echo "caught: $name"
done

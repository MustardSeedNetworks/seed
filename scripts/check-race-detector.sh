#!/bin/sh
#
# Prove that the race detector still sees Seed's own code around SQLite.
#
#   ./scripts/check-race-detector.sh [go test flags]
#
# CI builds SQLite's engine, C translated to Go, without race checking, because it
# is most of the cost of a race run. Pass the flags that run uses. Every race made
# on purpose in internal/database/testdata/racecheck has to be reported, and the
# test without one has to pass.
#
# The engine may not contain a compiled copy of a function another package has
# too, such as a generic one: the linker keeps one copy for the whole program, so
# our code could end up with the unchecked one. The driver around the engine has
# such copies, which is why it stays checked.
set -eu

cd "$(dirname -- "$0")/.."
pkg=./internal/database/testdata/racecheck
out=$(mktemp)
trap 'rm -f "$out"' EXIT

engine=modernc.org/sqlite/lib
go tool nm "$(go list -race "$@" -export -f '{{.Export}}' "$engine")" >"$out"
if ! grep -q " T $engine\." "$out"; then
  echo "$engine: no functions found" >&2
  exit 1
fi
if grep ' T ' "$out" | grep -vE " T ($engine\.|type:\.eq\.)"; then
  echo "$engine shares the functions above with other packages, so it has to stay checked" >&2
  exit 1
fi

if ! go test -race -count=1 "$@" -run '^TestControl$' "$pkg" >"$out" 2>&1; then
  cat "$out"
  echo 'the test without a race failed' >&2
  exit 1
fi

races=$(go test -race "$@" -list '^TestRace' "$pkg" | grep '^TestRace')
if [ "$(echo "$races" | wc -w)" -lt 4 ]; then
  echo "found fewer than the 4 races made on purpose: $races" >&2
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

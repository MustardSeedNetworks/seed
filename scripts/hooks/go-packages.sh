#!/usr/bin/env bash
# Run a Go tool on the packages that hold the given files, not on ./...
# Usage: go-packages.sh <command...> -- <file...>
# pre-commit passes the changed files after the `--` the hook entry ends with.
set -euo pipefail

cmd=()
while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do
  cmd+=("$1")
  shift
done
[ "$#" -gt 0 ] && shift

# Go tools fail on a folder whose files are all for another system.
only_excluded='{{if and .IgnoredGoFiles (not (or .GoFiles .CgoFiles .TestGoFiles .XTestGoFiles .InvalidGoFiles))}}yes{{end}}'

pkgs=()
while IFS= read -r dir; do
  if [ "$(go list -e -f "$only_excluded" "./$dir")" = yes ]; then
    echo "$dir: no Go files for $(go env GOOS); CI's lint for their own system checks them"
    continue
  fi
  pkgs+=("./$dir")
done < <(for f in "$@"; do dirname "$f"; done | sort -u)

[ "${#pkgs[@]}" -eq 0 ] && exit 0
exec "${cmd[@]}" "${pkgs[@]}"

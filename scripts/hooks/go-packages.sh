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

pkgs=()
while IFS= read -r dir; do
  pkgs+=("./$dir")
done < <(for f in "$@"; do dirname "$f"; done | sort -u)

[ "${#pkgs[@]}" -eq 0 ] && exit 0
exec "${cmd[@]}" "${pkgs[@]}"

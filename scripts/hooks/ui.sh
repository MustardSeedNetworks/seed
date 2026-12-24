#!/usr/bin/env bash
# Frontend hooks, run from the repository root with repo-relative paths.
# Usage: ui.sh biome|tsc|vitest-related [file...]
# Fails, rather than skips, without ui/node_modules: a hook that passes because
# it never ran is worse than none.
set -euo pipefail

cd "$(dirname "$0")/../.."
if [ ! -d ui/node_modules ]; then
  echo "ui/node_modules is missing; run: cd ui && npm ci" >&2
  exit 1
fi

# ui/biome.json is the root Biome config, so every tool runs from ui/ with
# ui-relative paths.
check=$1
shift
files=()
for f in "$@"; do files+=("${f#ui/}"); done
cd ui
case "$check" in
biome)
  exec node_modules/.bin/biome check --no-errors-on-unmatched --files-ignore-unknown=true "${files[@]}"
  ;;
tsc)
  exec npx tsc --build --noEmit
  ;;
vitest-related)
  exec node --disable-warning=DEP0205 ./node_modules/vitest/vitest.mjs \
    related --run --passWithNoTests "${files[@]}"
  ;;
*)
  echo "unknown check: $check" >&2
  exit 2
  ;;
esac

#!/usr/bin/env bash
# run-storybook-gated.sh — run the Storybook interaction/a11y suite, then hold
# its console output to the contract in check-storybook-console.sh.
#
# This lives in a script rather than inline in package.json because npm runs
# scripts with `sh`, which is dash on Ubuntu and has no `set -o pipefail`. The
# inline version worked on macOS, where /bin/sh is bash, and failed in CI with
# `sh: 1: set: Illegal option -o pipefail`.
#
# Arguments are passed through to vitest, so a developer can narrow the run.

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
log="${STORYBOOK_RUN_LOG:-$(mktemp -t storybook-run.XXXXXX)}"

cd "$repo_root/ui"

# The runner's own failure takes precedence: a suite that fell over says more
# than whatever it managed to log before doing so.
rerun_list=$(mktemp -t storybook-rerun.XXXXXX)
trap 'rm -f "$rerun_list"' EXIT
status=0
STORYBOOK_RERUN_LIST="$rerun_list" npm run test:storybook:run -- "$@" 2>&1 | tee "$log" || status=$?

# WORKAROUND for vitest-dev/vitest#11243: Vitest can wait forever for a test
# page to load. The stall watchdog (ui/src/test/stallWatchdog.ts) lists the
# files whose page never ran any of our code, and only when nothing else failed
# or was left half done. Those run once more, without a list, so a second stall
# fails. Remove this block once Vitest bounds the wait (D-SEED-233).
if [ "$status" -ne 0 ] && [ -s "$rerun_list" ]; then
  files=()
  while IFS= read -r file; do
    files+=("${file#"$repo_root/ui/"}")
  done <"$rerun_list"
  note="Storybook stall: rerunning once, because the test page never loaded (vitest-dev/vitest#11243): ${files[*]}"
  echo "::warning title=Storybook stall::$note"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    echo "$note" >>"$GITHUB_STEP_SUMMARY"
  fi
  status=0
  npm run test:storybook:run -- "${files[@]}" 2>&1 | tee -a "$log" || status=$?
fi

if [ "$status" -ne 0 ]; then
  exit "$status"
fi

"$repo_root/scripts/check-storybook-console.sh" "$log"

#!/bin/sh
#
# Run the seed under test with every folder it finds by itself inside RUN_DIR.
# The browser suites start seed only through this script.
#
#   scripts/e2e-seed.sh RUN_DIR SEED-ARGUMENT...
#
# HOME decides where an ordinary account's license lives. The developer's own one
# would unlock pages that a suite expects to be locked (seed#2688).
#
# INVOCATION_ID and NOTIFY_SOCKET are dropped because Seed reads them as "running
# as a systemd service" and moves its data directory to /var/lib/seed. GitHub's
# runner runs under systemd and leaks INVOCATION_ID to its children.
set -eu

if [ "$#" -lt 2 ]; then
  printf 'usage: %s RUN_DIR SEED-ARGUMENT...\n' "$0" >&2
  exit 2
fi
run_dir=$(CDPATH='' cd -- "$1" && pwd)
shift
repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)

"$repo_dir/scripts/e2e-check-no-install.sh"
cd "$run_dir"
exec env -u INVOCATION_ID -u NOTIFY_SOCKET -u SEED_CONFIG_PATH \
  HOME="$run_dir" XDG_CONFIG_HOME="$run_dir/.config" XDG_DATA_HOME="$run_dir/data" \
  XDG_STATE_HOME="$run_dir/state" XDG_CACHE_HOME="$run_dir/cache" "$repo_dir/seed" "$@"

#!/bin/sh
set -eu

repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
"$repo_dir/scripts/e2e-check-no-install.sh"
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/seed-e2e.XXXXXX")
server_log=${E2E_SERVER_LOG:-$run_dir/server.log}
server_pid=
exit_status=0

# Kill the whole process group the server leads, not just the server.
#
# seed#2420: the daemon forks system helpers (networksetup, ifconfig,
# system_profiler on darwin) while serving, and a child stuck before execve
# carries the parent's argv — so `pgrep -f 'seed --config'` counts it as another
# daemon. Killing only $server_pid leaves those children reparented to init,
# spinning; one bad afternoon left 2 056 of them and a load average of 971.
#
# The server starts in its own session, so it leads a process group with
# pgid == $server_pid and `kill -TERM -$server_pid` reaches it and everything it
# forked. TERM first, then KILL for anything that ignored it. No `--` before the
# negative pid: dash's kill rejects it as "Illegal number: -" (seed#2826).
kill_group() {
  kill -TERM "-$1" 2>/dev/null || return 0
  # Give the group a moment to go down cleanly before insisting.
  sleep 1
  kill -KILL "-$1" 2>/dev/null || true
}

cleanup() {
  exit_status=$?
  if [ -n "$server_pid" ] && kill -0 "$server_pid" 2>/dev/null; then
    kill_group "$server_pid"
    wait "$server_pid" 2>/dev/null || true
  fi
  if [ "$exit_status" -ne 0 ] && [ -f "$server_log" ]; then
    printf '\nSeed E2E server log:\n' >&2
    tail -200 "$server_log" >&2
  fi
  rm -rf "$run_dir"
  trap - EXIT HUP INT TERM
  exit "$exit_status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_dir"

if [ "${E2E_SKIP_BUILD:-0}" != 1 ]; then
  make --no-print-directory build-frontend-quiet
  make --no-print-directory build-backend-quiet
fi

if [ ! -x ./seed ]; then
  printf '%s\n' 'seed binary is missing; run without E2E_SKIP_BUILD or build it first' >&2
  exit 1
fi

# Pre-flight orphan report (seed#2420). Deliberately a warning, not a refusal:
# CI runs four shards at once and a developer may legitimately have a sibling
# session's daemon up, so refusing here would break both. It is also why the
# remedy printed below is scoped to a run directory rather than
# `pkill -f 'seed --config'` — a blanket pkill has already killed another
# session's server mid-investigation.
stray=$(pgrep -f 'seed --config' 2>/dev/null | wc -l | tr -d ' ')
if [ "${stray:-0}" -gt 0 ]; then
  printf 'note: %s process(es) already match "seed --config".\n' "$stray" >&2
  printf '      Some may be another session. To clear only a known run:\n' >&2
  printf '        pkill -f "seed --config /tmp/seed-e2e.<id>/config.json"\n' >&2
fi

# Below the ports that the system gives to outgoing connections, which could take one before
# Seed does. ui/e2e/helpers/own-daemon.ts has its ports above these. Seed tries the nine ports
# after its own when that is taken, and its log says where it listens.
port=$(python3 -c 'import random; print(random.randrange(10000, 20000, 10))')

# A new session, so the daemon leads its own process group and cleanup can reap
# its children as well as itself. Not `set -m`: dash turns job control off
# without a tty, which left CI and ssh runs with no group to kill (seed#2826).
# Not setsid(1) either: macOS has none, and python3 is already required above.
python3 -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
  "$repo_dir/scripts/e2e-daemon.sh" "$run_dir" "$port" >"$server_log" 2>&1 &
server_pid=$!

base_url=
attempt=0
while [ "$attempt" -lt 120 ]; do
  listening=$(sed -n 's/.*"Starting HTTPS server" addr=[^ ]*:\([0-9]*\) .*/\1/p' "$server_log")
  if [ -n "$listening" ] && curl -skf "https://127.0.0.1:$listening/__version" >/dev/null 2>&1; then
    base_url="https://127.0.0.1:$listening"
    break
  fi
  if ! kill -0 "$server_pid" 2>/dev/null; then
    wait "$server_pid" || true
    printf '%s\n' 'Seed exited before becoming ready' >&2
    exit 1
  fi
  attempt=$((attempt + 1))
  sleep 0.25
done

if [ -z "$base_url" ]; then
	printf '%s\n' 'Seed did not become ready within 30 seconds' >&2
	exit 1
fi

plain_url="http://${base_url#https://}"
plain_reply=$(curl -s --max-time 2 -o /dev/null -w '%{http_code} %{size_download} %{redirect_url}' "$plain_url/__version" || true)
if [ "$plain_reply" != "308 0 $base_url/__version" ]; then
	printf '%s\n' "Plaintext HTTP at $plain_url did not get only a 308 to https: $plain_reply" >&2
	exit 1
fi

cd "$repo_dir/ui"
E2E_BASE_URL="$base_url" \
PLAYWRIGHT_IGNORE_HTTPS_ERRORS=true \
  node --disable-warning=DEP0205 ./node_modules/playwright/cli.js test "$@"

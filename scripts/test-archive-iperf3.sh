#!/usr/bin/env bash
# test-archive-iperf3.sh ARCHIVE: unpack a finished Linux archive, start the Seed
# in it, and have it start its iperf3 server. The program that then runs must be
# the one beside Seed, so the host may have no iperf3 of its own in PATH.
#
# `seed install` copies only Seed itself; this shows nothing about that.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 ARCHIVE" >&2
  exit 2
fi
if own=$(command -v iperf3); then
  echo "this host has an iperf3 of its own: $own" >&2
  exit 2
fi

archive=$(realpath "$1")
work=$(mktemp -d)
seed_pid=
finish() {
  status=$?
  if [ -n "$seed_pid" ]; then
    kill "$seed_pid" 2>/dev/null || true
    wait "$seed_pid" 2>/dev/null || true
  fi
  if [ "$status" -ne 0 ] && [ -f "$work/seed.out" ]; then
    tail -n 40 "$work/seed.out" >&2
  fi
  rm -rf "$work"
}
trap finish EXIT

mkdir "$work/seed" "$work/run"
tar -xzf "$archive" -C "$work/seed"
test -s "$work/seed/iperf3.LICENSE"

port=18443
url="https://127.0.0.1:$port"
printf '{"version":2,"server":{"port":%d},"interface":{"chosen":{"name":"lo"},"fallbacks":[]},"database":{"path":"%s/seed.db"}}\n' \
  "$port" "$work/run" >"$work/run/config.json"
"$(dirname "$0")/e2e-approve-interfaces.sh" "$work/run"
(
  cd "$work/run"
  exec env -u INVOCATION_ID -u NOTIFY_SOCKET HOME="$work/run" "$work/seed/seed" --config "$work/run/config.json" \
    --cert-dir "$work/run/certs" --data-dir "$work/run/data" --interface-policy-file "$work/run/interfaces"
) >"$work/seed.out" 2>&1 &
seed_pid=$!

for _ in $(seq 120); do
  curl -skf "$url/__version" >/dev/null && break
  kill -0 "$seed_pid" 2>/dev/null || { echo "Seed ended before it answered" >&2; exit 1; }
  sleep 0.5
done

# value KEY: the string of a key in the JSON on standard input.
value() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p"; }

send() {
  local path=$1
  shift
  curl -sk --fail-with-body -b "$work/cookies" -c "$work/cookies" -H 'Content-Type: application/json' "$@" "$url/api/v1$path"
}

password=$(head -c 24 /dev/urandom | base64 | tr -d '+/=\n')aA1!
code_file=$(send /setup/status | value file)
printf '{"code":"%s","username":"admin","password":"%s","updates":"off"}' "$(tr -d '\n' <"$code_file")" "$password" |
  send /setup/complete --data @- >/dev/null
printf '{"username":"admin","password":"%s"}' "$password" | send /auth/login --data @- >/dev/null
csrf=$(send /auth/csrf | value token)

answer=$(send /iperf/server -H "X-CSRF-Token: $csrf" --data '{"action":"start","port":15201}')
pid=$(sed -n 's/.*"pid": *\([0-9]*\).*/\1/p' <<<"$answer")
if ! program=$(readlink "/proc/${pid:-none}/exe"); then
  echo "Seed started no iperf3: $answer" >&2
  exit 1
fi
if [ "$program" != "$work/seed/iperf3" ]; then
  echo "Seed runs $program, not the iperf3 in its archive" >&2
  exit 1
fi
echo "Seed runs the iperf3 in its archive: $("$program" --version | head -n 1)"

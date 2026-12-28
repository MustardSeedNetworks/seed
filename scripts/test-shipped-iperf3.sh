#!/usr/bin/env bash
# test-shipped-iperf3.sh PACKAGE: unpack a finished .tar.gz, .deb, .rpm or .pkg for
# this system, start the Seed in it, and have it start its iperf3 server. The program
# that then runs must be the one the package brought, and no other one on the computer.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 PACKAGE" >&2
  exit 2
fi

if [ ! -f "$1" ]; then
  echo "there is no $1; $(dirname "$1") holds:" >&2
  ls "$(dirname "$1")" >&2
  exit 2
fi
package=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
work=$(cd "$(mktemp -d)" && pwd -P)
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

mkdir "$work/files" "$work/run" "$work/path"
seed=$work/files/seed
iperf3=$work/files/iperf3
case "$package" in
  *.tar.gz) tar -xzf "$package" -C "$work/files" ;;
  *.deb | *.rpm)
    if [[ "$package" = *.deb ]]; then
      dpkg-deb -x "$package" "$work/files"
    else
      bsdtar -xf "$package" -C "$work/files"
    fi
    seed=$work/files/usr/bin/seed
    iperf3=$work/files/usr/lib/seed/iperf3
    ;;
  *.pkg)
    pkgutil --expand-full "$package" "$work/files/pkg"
    seed=$(find "$work/files/pkg" -type f -path '*/usr/local/seed/seed')
    iperf3=$(dirname "$seed")/iperf3
    ;;
  *)
    echo "$package is no .tar.gz, .deb, .rpm or .pkg" >&2
    exit 2
    ;;
esac
test -x "$seed"
test -s "$iperf3.LICENSE"
# Iperf3s that are not Seed's: in PATH, where the distribution installs its own, and in
# a folder beside the unpacked archive that anybody could have made.
mkdir -p "$work/lib/seed"
others=("$work/path/iperf3" "$work/lib/seed/iperf3")
[ "$iperf3" = "$(dirname "$seed")/iperf3" ] || others+=("$(dirname "$seed")/iperf3")
for other in "${others[@]}"; do
  printf '#!/bin/sh\necho "iperf 99.0"\n' >"$other"
  chmod +x "$other"
done

port=18443
loopback=lo
[ "$(uname)" = Linux ] || loopback=lo0
url="https://127.0.0.1:$port"
printf '{"version":2,"server":{"port":%d},"interface":{"chosen":{"name":"%s"},"fallbacks":[]},"database":{"path":"%s/seed.db"}}\n' \
  "$port" "$loopback" "$work/run" >"$work/run/config.json"
"$(dirname "$0")/e2e-approve-interfaces.sh" "$work/run"
(
  cd "$work/run"
  exec env -u INVOCATION_ID -u NOTIFY_SOCKET HOME="$work/run" PATH="$work/path:$PATH" "$seed" --config "$work/run/config.json" \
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
if [ "$(uname)" = Linux ]; then
  program=$(readlink "/proc/${pid:-none}/exe") || program=
else
  program=$(ps -o comm= -p "${pid:-0}") || program=
fi
if [ -z "$program" ]; then
  echo "Seed started no iperf3: $answer" >&2
  exit 1
fi
if [ "$program" != "$iperf3" ]; then
  echo "Seed runs $program, not the iperf3 in $(basename "$package")" >&2
  exit 1
fi
echo "Seed runs the iperf3 in $(basename "$package"): $("$program" --version | head -n 1)"

kill "$seed_pid"
wait "$seed_pid" || true
if kill -0 "$pid" 2>/dev/null; then
  echo "iperf3 (process $pid) still runs after its Seed has stopped" >&2
  exit 1
fi
echo "It ends with its Seed"

#!/bin/sh
#
# First-run discovery against a NIAC scenario over a virtual link (seed#2674).
#
#   scripts/e2e-niac-link.sh [TEMPLATE [SEED_ADDRESS/PREFIX]]
#
# Defaults: the `basic-network` template (NIAC's starter, on 192.168.1.0/24) and
# 192.168.1.250/24 for seed. Linux only; needs `niac` and `jq` on PATH, sudo for the
# network namespace, the veth pair and the two daemons, and the UI's
# node_modules for Playwright.
#
# NIAC runs alone in a network namespace on one end of a veth pair. Seed runs
# on the other end with a config that names only its interface, port and file
# paths: every discovery setting is the compiled-in default, which is the
# thing under test. ui/e2e/first-run-niac-link.spec.ts then asserts that
# Network and Security list every scenario device within 90 s of seed
# starting, and this script asserts the service log names the default
# discovery methods. When the scenario has SNMP agents,
# ui/e2e/niac-link-promotion.spec.ts runs next against the same daemon: it
# saves the scenario's community and requires the agents to become polled
# polling targets and topology nodes (seed#2692).
# ui/e2e/credential-picker.spec.ts then adds a device through the credential
# picker, polls it, and sees the vault refuse to delete a credential in use.
set -eu

template=${1:-basic-network}
seed_cidr=${2:-192.168.1.250/24}
repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)

if [ "$(uname -s)" != Linux ]; then
  printf '%s\n' 'e2e-niac-link needs Linux network namespaces' >&2
  exit 2
fi
command -v niac >/dev/null || {
  printf '%s\n' 'niac is not on PATH; install a NIAC release first' >&2
  exit 2
}

run_dir=$(mktemp -d "${TMPDIR:-/tmp}/seed-niac-link.XXXXXX")
# The daemons run as root, and securedir (roots) refuses a certificate
# directory with an ancestor another account owns, so their working and
# certificate directories live in a root-owned tree, not under run_dir.
root_dir=$(sudo mktemp -d "${TMPDIR:-/tmp}/seed-niac-link-root.XXXXXX")
netns=seed-e2e-$$
seed_link=sdl$$
niac_link=nil$$
niac_pid=
seed_pid=
exit_status=0

# Each daemon starts under setsid, so it leads its own process group and
# cleanup can reach everything it forked (seed#2420). Not `set -m`: dash
# turns job control off when there is no terminal, which is every CI runner
# and every ssh session, and the daemons then share this script's group.
kill_group() {
  sudo kill -TERM -- "-$1" 2>/dev/null || return 0
  sleep 1
  sudo kill -KILL -- "-$1" 2>/dev/null || true
}

cleanup() {
  exit_status=$?
  printf '\nwhat Seed holds, exit %s, CI=%s:\n' "$exit_status" "${CI:-}"
  sudo find "$root_dir/data" -name '*.db' | while read -r db; do
    printf '%s\n' "$db"
    sudo sqlite3 -header "$db" "SELECT name, ip_address, enabled, snmp_version, credentials_id IS NOT NULL AS has_credential, last_status, last_error, last_polled_at, created_at FROM polling_targets ORDER BY created_at" || true
    sudo sqlite3 "$db" .tables || true
  done
  printf '\nrequests that change something, and what discovery says of SNMP:\n'
  sudo grep -E 'method=(POST|PUT|PATCH|DELETE)|level=(WARN|ERROR)|[Pp]romot|SNMP|snmp' "$root_dir/seed.log" | head -80 || true
  printf '\n'
  for pid in $seed_pid $niac_pid; do
    kill_group "$pid"
  done
  for pid in $seed_pid $niac_pid; do
    wait "$pid" 2>/dev/null || true
  done
  sudo ip netns del "$netns" 2>/dev/null || true
  sudo ip link del "$seed_link" 2>/dev/null || true
  if [ "$exit_status" -ne 0 ]; then
    for log in niac.log seed.log; do
      printf '\n%s (last 60 lines):\n' "$log" >&2
      sudo tail -60 "$run_dir/$log" >&2 || true
    done
  fi
  sudo rm -rf "$run_dir" "$root_dir"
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
[ -x ./seed ] || {
  printf '%s\n' 'seed binary is missing; run without E2E_SKIP_BUILD or build it first' >&2
  exit 1
}

niac scenario use "$template" "$run_dir/scenario.yaml" >/dev/null

# The addresses the specs expect: each device's first address inside seed's
# subnet. A device with none there (a second interface on another network)
# is not on this link and is not expected. Three lines: every such address,
# the subset whose device runs an SNMP agent, and that agent's community.
# One credential has to match every agent, so a second community is an error.
scenario=$(python3 - "$run_dir/scenario.yaml" "$seed_cidr" <<'EOF'
import ipaddress
import re
import sys

path, seed_cidr = sys.argv[1], sys.argv[2]
subnet = ipaddress.ip_interface(seed_cidr).network
devices = []
for line in open(path, encoding="utf-8"):
    if re.match(r"^  - name:", line):
        devices.append({"addresses": [], "community": None})
    if not devices:
        continue
    match = re.match(r'^\s+- "?(\d+\.\d+\.\d+\.\d+)"?\s*$', line)
    if match:
        devices[-1]["addresses"].append(match.group(1))
    match = re.match(r'^\s+community:\s*"?([^"\s]+)"?\s*$', line)
    if match:
        devices[-1]["community"] = match.group(1)
found, agents, communities = [], [], set()
for device in devices:
    local = [a for a in device["addresses"] if ipaddress.ip_address(a) in subnet]
    if not local:
        continue
    found.append(local[0])
    if device["community"]:
        agents.append(local[0])
        communities.add(device["community"])
if not found:
    sys.exit(f"no device in {path} has an address in {subnet}")
if len(communities) > 1:
    sys.exit(f"{path} uses more than one SNMP community: {sorted(communities)}")
print(",".join(found))
print(",".join(agents))
print(next(iter(communities), ""))
EOF
)
expected_ips=$(printf '%s\n' "$scenario" | sed -n 1p)
snmp_ips=$(printf '%s\n' "$scenario" | sed -n 2p)
snmp_community=$(printf '%s\n' "$scenario" | sed -n 3p)

sudo ip netns add "$netns"
sudo ip link add "$seed_link" type veth peer name "$niac_link"
sudo ip link set "$niac_link" netns "$netns"
sudo ip netns exec "$netns" ip link set lo up
sudo ip netns exec "$netns" ip link set "$niac_link" up
sudo ip addr add "$seed_cidr" dev "$seed_link"
sudo ip link set "$seed_link" up

setsid sudo ip netns exec "$netns" niac daemon --once "$niac_link" "$run_dir/scenario.yaml" \
  --attachment-policy "$niac_link=direct" --storage disabled --cert-dir "$root_dir/niac-certs" >"$run_dir/niac.log" 2>&1 &
niac_pid=$!

attempt=0
until grep -q 'Simulation started' "$run_dir/niac.log" 2>/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -gt 60 ] || ! kill -0 "$niac_pid" 2>/dev/null; then
    printf '%s\n' 'NIAC did not start its simulation within 30 seconds' >&2
    exit 1
  fi
  sleep 0.5
done

port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')
printf '%s\n' \
  "{\"server\":{\"port\":$port},\"interface\":{\"chosen\":{\"name\":\"$seed_link\"},\"fallbacks\":[],\"startup_retries\":0,\"startup_retry_wait\":0},\"database\":{\"path\":\"$run_dir/seed.db\"},\"logging\":{\"file\":\"$run_dir/seed.log\"}}" \
  >"$run_dir/config.json"

# Root for the raw sockets the sweep uses; HOME repointed so the host's own
# licence file cannot change the tier under test (seed#2688). HOME is the
# root-owned directory: the licence store refuses a directory with an ancestor
# another account owns (roots v0.67.0 securedir), and a root daemon's licence
# under this user's run directory is one. Started from that directory too,
# because seed writes its certs/ and data/ relative to the working directory,
# and as root they would land in the checkout.
#
# The tier under test is a Pro trial started in that HOME. Polling and the
# topology reconcilers are Starter engines, registered only when the daemon
# starts, so a Free daemon would promote the agents into targets nothing
# polls. The first-run spec does not depend on the tier.
sudo env HOME="$root_dir" sh -c 'cd "$1" && shift && exec "$@"' sh "$root_dir" \
  "$repo_dir/seed" license trial >/dev/null
started_at=$(python3 -c 'import time; print(int(time.time() * 1000))')
# Seed approves no interface on its own (D-SEED-128): approve only the veth
# end it scans, in a root-owned file the root daemon trusts.
printf '%s\n' "$seed_link" | sudo tee "$root_dir/interfaces" >/dev/null
(
  exec setsid sudo env HOME="$root_dir" SEED_LOGIN_MAX_ATTEMPTS=200 \
    sh -c 'cd "$1" && shift && exec "$@"' sh "$root_dir" \
    "$repo_dir/seed" --config "$run_dir/config.json" --data-dir "$root_dir/data" \
    --interface-policy-file "$root_dir/interfaces" >"$run_dir/seed.out" 2>&1
) &
seed_pid=$!

base_url=
attempt=0
while [ "$attempt" -lt 120 ]; do
  offset=0
  while [ "$offset" -le 9 ]; do
    if curl -skf "https://127.0.0.1:$((port + offset))/__version" >/dev/null 2>&1; then
      base_url="https://127.0.0.1:$((port + offset))"
      break 2
    fi
    offset=$((offset + 1))
  done
  kill -0 "$seed_pid" 2>/dev/null || {
    printf '%s\n' 'Seed exited before becoming ready' >&2
    exit 1
  }
  attempt=$((attempt + 1))
  sleep 0.25
done
[ -n "$base_url" ] || {
  printf '%s\n' 'Seed did not become ready within 30 seconds' >&2
  exit 1
}

# Seed as root keeps its setup token in its root-owned data directory, mode 0600,
# which the unprivileged browser run cannot read. Hand it over the way an
# operator would: read it as root.
setup_token_file=$(curl -skf "$base_url/api/v1/setup/status" |
  jq -er .setupCodeStep.file)
sudo install -m 0600 -o "$(id -u)" -g "$(id -g)" "$setup_token_file" "$run_dir/setup-token"

cd "$repo_dir/ui"
SEED_E2E_SETUP_TOKEN_FILE="$run_dir/setup-token" \
SEED_E2E_NIAC_LINK=1 \
SEED_E2E_STARTED_AT="$started_at" \
SEED_E2E_EXPECTED_IPS="$expected_ips" \
E2E_BASE_URL="$base_url" \
PLAYWRIGHT_IGNORE_HTTPS_ERRORS=true \
  node --disable-warning=DEP0205 ./node_modules/playwright/cli.js test \
  e2e/first-run-niac-link.spec.ts --project=chromium

methods=$(sudo grep -m1 'Starting discovery service' "$run_dir/seed.log" || true)
for method in lldp cdp arp icmp; do
  case $methods in
    *"$method"*) ;;
    *)
      printf 'the service log does not list the default method %s:\n  %s\n' "$method" "$methods" >&2
      exit 1
      ;;
  esac
done
printf 'service log: %s\n' "$methods"

if [ -z "$snmp_ips" ]; then
  printf '%s\n' "$template has no SNMP agent on this link; promotion not exercised"
  exit 0
fi

# A second Playwright run, so the first spec's 90 s clock, measured from
# daemon start, never includes this one's wait for two rescans.
SEED_E2E_NIAC_LINK=1 \
SEED_E2E_LINK="$seed_link" \
SEED_E2E_SNMP_IPS="$snmp_ips" \
SEED_E2E_SNMP_COMMUNITY="$snmp_community" \
E2E_BASE_URL="$base_url" \
PLAYWRIGHT_IGNORE_HTTPS_ERRORS=true \
  node --disable-warning=DEP0205 ./node_modules/playwright/cli.js test \
  e2e/niac-link-promotion.spec.ts --project=chromium

# Its own run, after promotion: Playwright orders files by name, and a device
# this spec adds on an agent's address would stand in for the one promotion
# must create.
SEED_E2E_NIAC_LINK=1 \
SEED_E2E_SNMP_IPS="$snmp_ips" \
SEED_E2E_SNMP_COMMUNITY="$snmp_community" \
E2E_BASE_URL="$base_url" \
PLAYWRIGHT_IGNORE_HTTPS_ERRORS=true \
  node --disable-warning=DEP0205 ./node_modules/playwright/cli.js test \
  e2e/credential-picker.spec.ts --project=chromium

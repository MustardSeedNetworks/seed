#!/bin/sh
#
# Run the seed daemon the E2E suite and the phone-width gate test against:
# a fresh config in RUN_DIR with discovery, health checks and every active
# probe off, listening on PORT. Stays in the foreground (it execs seed), so a
# caller backgrounds it and owns its lifetime.
#
#   scripts/e2e-daemon.sh RUN_DIR PORT
#
# scripts/run-e2e.sh starts it on a free port and reaps it. The phone-width
# job in ci.yml starts it on a fixed one, since the gate's base-url is a
# workflow input.
# ui/e2e/helpers/own-daemon.ts starts it on a Pro trial for the specs that need
# one, with SEED_E2E_SNMP_PORT naming the unprivileged port its SNMP agent is on.
set -eu

if [ "$#" -ne 2 ]; then
  printf 'usage: %s RUN_DIR PORT\n' "$0" >&2
  exit 2
fi
run_dir=$1
port=$2
repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)

case $(uname -s) in
  Darwin) loopback=lo0 ;;
  *) loopback=lo ;;
esac
mkdir -p "$run_dir"
# A daemon restarted on the same RUN_DIR keeps the config it was set up with.
[ -f "$run_dir/config.json" ] || printf '%s\n' \
  "{\"server\":{\"port\":$port},\"interface\":{\"chosen\":{\"name\":\"$loopback\"},\"fallbacks\":[],\"startup_retries\":0,\"startup_retry_wait\":0},\"networkDiscovery\":{\"enabled\":false,\"options\":{\"passiveProtocols\":{\"lldp\":false,\"cdp\":false,\"edp\":false,\"ndp\":false},\"arpScan\":false,\"icmpScan\":false,\"portScan\":{\"enabled\":false},\"traceroute\":false,\"snmpQuery\":false},\"ipv6_enabled\":false},\"healthChecks\":{\"ping_targets\":[],\"tcp_ports\":[],\"udp_ports\":[],\"http_endpoints\":[],\"rtsp_endpoints\":[],\"dicom_endpoints\":[],\"hl7_endpoints\":[],\"fhir_endpoints\":[],\"sql_endpoints\":[],\"fileshare_endpoints\":[],\"ldap_endpoints\":[],\"lti_endpoints\":[],\"opcua_endpoints\":[],\"modbus_endpoints\":[],\"run_performance\":false,\"run_speedtest\":false,\"run_iperf\":false,\"run_discovery\":false},\"iperf\":{\"enable_server\":false,\"auto_run_on_link\":false},\"fabOptions\":{\"run_health_checks\":false,\"run_network_discovery\":false,\"run_speedtest\":false,\"run_iperf\":false,\"run_performance\":false,\"auto_scan_on_link\":false},\"snmp\":{\"port\":${SEED_E2E_SNMP_PORT:-161}},\"database\":{\"path\":\"$run_dir/seed.db\"},\"logging\":{\"file\":\"$run_dir/seed.log\"}}" \
  >"$run_dir/config.json"

# HOME is repointed at the run directory so the daemon cannot read the
# developer's own ~/.config/seed/.license (seed#2688). The licence manager
# resolves its state from os.UserHomeDir() and has no other override, so a
# machine that has ever run `seed license trial` was serving the suite an
# activated Pro licence — every RequireFeature page unlocked and the free-tier
# gate assertions in license-feature-gate.spec.ts passed or failed by accident of the
# host. CI was green only because its runners have no licence file.
#
# INVOCATION_ID and NOTIFY_SOCKET are dropped because paths.ModeAuto reads
# them as "running as a systemd service" and moves the data directory to
# /var/lib/seed. GitHub's runner and the dev-srv drivers both run under
# systemd and leak INVOCATION_ID to their children, so the daemon could not
# write its first-run setup token and setup never completed.
#
# --trusted-proxies loopback lets each Playwright worker present its own
# client address in X-Forwarded-For (ui/playwright.config.ts): the per-client
# password-hash cap is per address, and four workers on one address tripped it
# (seed#4004). Only the suite's daemon trusts the header.
#
# --cert-dir keeps the daemon's certificate in the run directory. Without it a
# machine with the seed service installed has the daemon use the service's
# root-owned certificate directory, which a developer's account cannot read
# (seed#4005); CI runners have no service installed and never noticed.
#
# --data-dir keeps the daemon's setup code, captures and TFTP files in the
# run directory. A machine with the seed service installed has /etc/seed, and
# paths.ModeAuto then resolves the service's /var/lib/seed, which a
# developer's account cannot write: the daemon wrote no setup code and setup
# never completed (seed#4258).
#
# --interface-policy-file gives the daemon an approvals file of its own that
# approves every host interface (D-SEED-128), so the suites can run captures,
# AutoTest and the other gated actions.
"$repo_dir/scripts/e2e-approve-interfaces.sh" "$run_dir"
cd "$run_dir"
exec env -u INVOCATION_ID -u NOTIFY_SOCKET HOME="$run_dir" XDG_DATA_HOME="$run_dir/data" \
  SEED_LOGIN_MAX_ATTEMPTS="${SEED_LOGIN_MAX_ATTEMPTS:-200}" "$repo_dir/seed" --config "$run_dir/config.json" \
  --trusted-proxies 127.0.0.1,::1 --cert-dir "$run_dir/certs" --data-dir "$run_dir/data" \
  --interface-policy-file "$run_dir/interfaces"

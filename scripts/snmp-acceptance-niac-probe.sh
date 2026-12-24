# shellcheck shell=sh
#
# The probe-fault leg of scripts/snmp-acceptance-niac.sh, which sources this
# after the resource-pressure leg and supplies start_niac, stop_pack, run_dir,
# repo_dir, poll_ns, poll_link and failed.
#
# Owner decision 2026-12-09: NIAC's probe-type faults are test results, not
# alerts. The scenario is the harness's own
# (internal/diagnostics/autotest/testdata/niac-probe-faults.yaml): a resolver
# and a gateway that leases addresses and serves a connectivity check. One
# timeline per fault, each in its own 45-second window: a baseline poll, the
# fault ten seconds later for 25 seconds, and a poll once it clears.
# TestNIACProbeDHCPFault takes dhcp_no_offer on a macvlan of the poller's link
# that carries no address, as root: it runs the host's DHCP client, inside a
# mount namespace whose /run and lease directories are its own, so it neither
# reads the runner's leases nor leaves its own. Debian keeps dhclient leases in
# /var/lib/dhcp, Fedora in /var/lib/dhclient, dhcpcd in /var/lib/dhcpcd; each
# one the host has is masked. A mask keeps the directory's SELinux label
# (rootcontext): an unlabeled tmpfs is user_tmp_t, where Fedora's confined
# dhclient may not write. TestNIACProbeFaults takes the
# DNS, captive-portal and latency faults as the invoking user; the poller's
# namespace allows it the unprivileged ICMP socket a host allows by default.

: "${run_dir:?}" "${repo_dir:?}" "${poll_ns:?}" "${poll_link:?}"

printf '\n== probe faults\n'
leg_started=$(date +%s)
go test -c -tags niacacceptance -o "$run_dir/probe.test" ./internal/diagnostics/autotest
dhcp_iface=sdh$$
python3 - "$repo_dir/internal/diagnostics/autotest/testdata/niac-probe-faults.yaml" "$run_dir" "$dhcp_iface" <<'EOF'
import ipaddress
import json
import sys

import yaml

scenario_path, run_dir, dhcp_iface = sys.argv[1:]
scenario = yaml.safe_load(open(scenario_path, encoding="utf-8"))
(attachment,) = scenario["attachments"]
(subnet,) = [n["subnet"] for n in scenario["networks"] if n["name"] == attachment["connect"]]
access = ipaddress.ip_network(subnet)
used = {
    ipaddress.ip_interface(i["address"]).ip
    for d in scenario["devices"] for i in d.get("interfaces") or [] if i.get("address")
}
poller = next(a for a in reversed(list(access.hosts())) if a not in used)


def serving(key):
    (device,) = [d for d in scenario["devices"] if d.get(key)]
    return device


resolver, leasing, web = serving("dns"), serving("dhcp"), serving("http")
(check,) = [e for e in web["http"]["endpoints"] if e.get("status_code") == 204]
web_address = ipaddress.ip_interface(web["interfaces"][0]["address"]).ip
faults = [
    ("dhcp_no_offer", leasing["name"], 1),
    ("dns_nxdomain", resolver["name"], 1),
    ("dns_timeout", resolver["name"], 1),
    ("captive_portal", web["name"], 1),
    # Past seed's 200 ms critical gateway latency, inside its 2 s echo timeout.
    ("latency", leasing["name"], 500),
]
slot_seconds, lead, fault_seconds, first = 45, 10, 25, 5
slots, timelines = [], []
for i, (fault, device, value) in enumerate(faults):
    start = first + i * slot_seconds
    slots.append({"fault": fault, "startSec": start, "faultSec": start + lead,
                  "clearSec": start + lead + fault_seconds})
    timelines.append({
        "name": f"seed-probe-{fault}",
        "start_offset_ms": (start + lead) * 1000,
        "repeat_count": 1,
        "phases": [{
            "name": fault,
            "duration_ms": fault_seconds * 1000,
            "reset": True,
            "faults": [{"device": device, "type": fault, "value": value}],
        }],
    })
scenario["behavior_timelines"] = timelines
with open(f"{run_dir}/probe-faults.yaml", "w", encoding="utf-8") as config:
    config.write(yaml.safe_dump(scenario, sort_keys=False))
json.dump({
    "scenario": "probe-faults",
    "dhcpInterface": dhcp_iface,
    "dnsServer": str(ipaddress.ip_interface(resolver["interfaces"][0]["address"]).ip),
    "hostname": resolver["dns"]["forward_records"][0]["name"],
    "httpUrl": f"http://{web_address}{check['path']}",
    "gateway": leasing["dhcp"]["router"],
    "slots": slots,
}, open(f"{run_dir}/probe-faults.targets.json", "w", encoding="utf-8"))
with open(f"{run_dir}/probe-faults.wiring", "w", encoding="utf-8") as wiring:
    for value in (attachment["name"], f"{poller}/{access.prefixlen}"):
        wiring.write(f"{value}\n")
EOF
{
  read -r attachment
  read -r poller_cidr
} <"$run_dir/probe-faults.wiring"
start_niac "$run_dir/probe-faults.yaml" "$attachment" 200 "$poller_cidr"
started=$(date +%s)
sudo ip netns exec "$poll_ns" sysctl -qw net.ipv4.ping_group_range='0 2147483647'
sudo ip netns exec "$poll_ns" ip link add "$dhcp_iface" link "$poll_link" type macvlan mode bridge
sudo ip netns exec "$poll_ns" sysctl -qw "net.ipv6.conf.$dhcp_iface.disable_ipv6=1"
sudo ip netns exec "$poll_ns" ip link set "$dhcp_iface" up

# run_probe_test TEST LOG PRIVILEGED runs one test of the probe binary in the
# poller's namespace, as root in a mount namespace of its own when PRIVILEGED
# is yes, else as the invoking user. Like run_test, it succeeds only on that
# test's PASS line.
run_probe_test() {
  probe_test=$1
  probe_log=$2
  privileged=$3
  set -- env SEED_NIAC_PROBE_TARGETS="$run_dir/probe-faults.targets.json" SEED_NIAC_PROBE_STARTED="$started" \
    "$run_dir/probe.test" -test.run "^$probe_test\$" -test.v -test.count=1
  # The log is the invoking user's, so the redirect is outside sudo on purpose.
  {
    if [ "$privileged" = yes ]; then
      sudo ip netns exec "$poll_ns" sh -c \
        'for d in /run /var/lib/dhcp /var/lib/dhclient /var/lib/dhcpcd; do
           [ -d "$d" ] || continue
           label=$(stat -c %C "$d") && [ "$label" != "?" ] || label=
           mount -t tmpfs ${label:+-o "rootcontext=$label"} seed-probe "$d" || exit
         done &&
         exec "$@"' sh "$@"
    else
      sudo ip netns exec "$poll_ns" sudo -u "$(id -un)" "$@"
    fi
  } >"$probe_log" 2>&1 && grep -q "^--- PASS: $probe_test " "$probe_log"
}

result=PASS
run_probe_test TestNIACProbeDHCPFault "$run_dir/probe-faults-dhcp.acceptance.log" yes || result=FAIL
run_probe_test TestNIACProbeFaults "$run_dir/probe-faults.acceptance.log" no || result=FAIL
if [ "$result" = FAIL ]; then
  failed="$failed probe-faults"
fi
summarize "$result" 'baseline|faulted|cleared|poll done|findings|host DHCP client' \
  "$run_dir/probe-faults-dhcp.acceptance.log" "$run_dir/probe-faults.acceptance.log"
printf 'probe-faults: %s in %ss\n' "$result" "$(($(date +%s) - leg_started))"
stop_pack

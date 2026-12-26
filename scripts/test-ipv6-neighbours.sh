#!/usr/bin/env bash
# Tests how Seed finds out which IPv6 neighbours are there, against the Linux kernel: in a
# network namespace of its own, with a second one as the other computer. Needs no root
# where users may create namespaces; elsewhere it uses sudo.
set -euo pipefail
cd "$(dirname "$0")/.."

test_binary=$(mktemp)
trap 'rm -f "$test_binary"' EXIT
go test -c -o "$test_binary" ./internal/discovery/enumerate

# "ip netns" keeps its names in /run/netns, so /run is a private one here.
# shellcheck disable=SC2016 # expanded by the inner shell
inside='mount -t tmpfs tmpfs /run && ip link set lo up && SEED_NETNS=1 "$0" -test.run TestIPv6NeighboursOnLinux -test.v'
if unshare --user --map-root-user --net --mount true 2>/dev/null; then
  unshare --user --map-root-user --net --mount sh -c "$inside" "$test_binary"
else
  sudo unshare --net --mount sh -c "$inside" "$test_binary"
fi

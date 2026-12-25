#!/bin/bash
# Windows -> this machine (hop 1) -> r2 (hop 2) -> r3 (hop 3, does not answer) -> target (hop 4)
set -eu
sysctl -qw net.ipv4.ip_forward=1 net.ipv4.icmp_ratelimit=0
link() { # left-namespace right-namespace network
	ip link add "$1-$2" type veth peer name "$2-$1"
	ip link set "$2-$1" netns "$2"
	[ "$1" = self ] || ip link set "$1-$2" netns "$1"
	run() { if [ "$1" = self ]; then shift; "$@"; else local n=$1; shift; ip netns exec "$n" "$@"; fi; }
	run "$1" ip addr add "$3.1/24" dev "$1-$2"; run "$1" ip link set "$1-$2" up
	run "$2" ip addr add "$3.2/24" dev "$2-$1"; run "$2" ip link set "$2-$1" up
	run "$2" ip link set lo up
	run "$2" ip route add default via "$3.1"
	run "$2" sysctl -qw net.ipv4.ip_forward=1 net.ipv4.icmp_ratelimit=0
}
for n in r2 r3 target; do ip netns add $n; done
link self r2 10.201.1
link r2 r3 10.201.2
link r3 target 10.201.3
ip route add 10.201.0.0/16 via 10.201.1.2
ip netns exec r2 ip route add 10.201.3.0/24 via 10.201.2.2
ip netns exec r2 ip route add unreachable 10.201.9.0/24
ip netns exec r3 iptables -A OUTPUT -p icmp --icmp-type time-exceeded -j DROP
iptables -P FORWARD ACCEPT || true
ip netns exec target python3 -m http.server 8080 --bind 0.0.0.0 >/dev/null 2>&1 &
ip netns exec target python3 -m http.server 8090 --bind 0.0.0.0 >/dev/null 2>&1 &
ip netns exec target iptables -A INPUT -p tcp --dport 8090 --syn -m statistic --mode nth --every 2 --packet 0 -j DROP
sleep 1
ping -c1 -W2 10.201.3.2
echo "ready $(ip -4 -o addr show eth0)"
sleep 3000

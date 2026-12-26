#!/usr/bin/env bash
# A virtual machine with a second network card and Seed's package in it.
#   address: a fixed address is tried, given back, kept, over a restart, taken back,
#            and Seed is uninstalled.
#   update:  the last release is installed and used, then the package goes over it.
# usage: proof/host.sh deb|rpm address|update PACKAGE LAST_PACKAGE
# PACKAGES_COMMIT is the commit that PACKAGE was built from.
# The disks and the boot are those of roots' test-update-kill.sh.
set -euo pipefail
kind=$1 case=$2 package=$3 last=$4 engine=${ENGINE:-podman}
cd "$(dirname "$0")/.."
hosts=ghcr.io/mustardseednetworks/ci-linux
case $kind in
deb) disk=$hosts:update-host-ubuntu-disk-10f30fba71def2dc614d498314e2373cf5a24608@sha256:a69b49801307df3ced21585150623f0e56e9183d2078ac48fdfd973db04f4ea7 ;;
rpm) disk=$hosts:update-host-fedora-disk-10f30fba71def2dc614d498314e2373cf5a24608@sha256:01982e7a4561586d1597489b34294d995fb4c77eb80b0b2d7342298005d8ea9a ;;
*) exit 2 ;;
esac
work=$(mktemp -d)
stop() { [ ! -s "$work/qemu.pid" ] || kill -KILL "$(cat "$work/qemu.pid")" 2>/dev/null || true; }
finish() {
  code=$?
  # Every wrong check with its step, once more at the end.
  if grep -q '^WRONG' "$work/log" 2>/dev/null; then
    code=1
    awk '/^== /{step=substr($0,4)} /^WRONG/{print "LIST " step ": " substr($0,7,400)}' "$work/log"
  fi
  [ "$code" = 0 ] && echo "every case ok ($kind, $case)" || echo "NOT ok ($kind, $case)"
  stop
  rm -rf "$work"
  exit "$code"
}
trap finish EXIT
from=$($engine create "$disk" none)
$engine cp "$from:/disk.qcow2" - | tar -C "$work" -xf -
$engine rm "$from" >/dev/null
ssh-keygen -q -t ed25519 -N '' -f "$work/key"
printf '#cloud-config\ndisable_root: false\nssh_pwauth: false\nusers:\n  - name: root\n    ssh_authorized_keys: ["%s"]\n' "$(cat "$work/key.pub")" >"$work/user-data"
printf 'instance-id: seed\nlocal-hostname: seed-accept\n' >"$work/meta-data"
cloud-localds "$work/seed.img" "$work/user-data" "$work/meta-data"
qemu-img resize -q "$work/disk.qcow2" 8G
# The second card has a DHCP server that always gives 10.77.0.100, and no way out.
qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m 3072 -display none -daemonize -pidfile "$work/qemu.pid" \
  -monitor "unix:$work/monitor,server=on,wait=off" \
  -drive "file=$work/disk.qcow2,if=virtio" -drive "file=$work/seed.img,if=virtio,format=raw" \
  -nic user,model=virtio,hostfwd=tcp:127.0.0.1:2222-:22,hostfwd=tcp:127.0.0.1:8443-:8443 \
  -nic user,model=virtio,mac=52:54:00:77:00:01,net=10.77.0.0/24,dhcpstart=10.77.0.100,restrict=on
opts=(-q -i "$work/key" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=3 -o ServerAliveInterval=5 -o ServerAliveCountMax=3)
run() { ssh "${opts[@]}" -p 2222 root@127.0.0.1 "$@"; }
wait_up() {
  for _ in $(seq 180); do
    state=$(run systemctl is-system-running 2>/dev/null || true)
    [[ $state == running || $state == degraded ]] && return 0
    sleep 1
  done
  say "WRONG the machine did not come up"; return 1
}
say() { echo "$1" | tee -a "$work/log"; }
restart() {
  say "== restart"
  before=$(run cat /proc/sys/kernel/random/boot_id)
  run systemctl reboot || true
  for _ in $(seq 120); do
    now=$(run cat /proc/sys/kernel/random/boot_id 2>/dev/null || true)
    [ -z "$now" ] || [ "$now" = "$before" ] || break
    sleep 1
  done
  [ -n "$now" ] && [ "$now" != "$before" ] || { say "WRONG the machine did not restart"; return 1; }
  wait_up
}
wait_up
if [ "$case" = sleep ]; then
  clocks='import time; print(round(time.clock_gettime(time.CLOCK_BOOTTIME)-time.monotonic(),1))'
  run 'cat /sys/power/state /sys/power/mem_sleep; ls -l /dev/rtc*'
  for mode in mem freeze; do
    for wake in rtc host; do
      say "== $mode, woken by $wake: asleep so far $(run python3 -c "'$clocks'") s"
      seconds=10; [ $wake = rtc ] || seconds=600
      run "systemd-run --collect rtcwake -m $mode -s $seconds" || true
      sleep 14
      [ $wake = rtc ] || python3 -c 'import socket,sys,time; s=socket.socket(socket.AF_UNIX); s.connect(sys.argv[1]); s.sendall(b"info status\nsystem_wakeup\n"); time.sleep(1); print(s.recv(4096))' "$work/monitor"
      sleep 5
      say "afterwards: $(run python3 -c "'$clocks'" || echo unreachable) s"
      run true || { echo 'info status' ; python3 -c 'import socket,sys,time; s=socket.socket(socket.AF_UNIX); s.connect(sys.argv[1]); s.sendall(b"info status\nsystem_wakeup\nsendkey ret\n"); time.sleep(1); print(s.recv(4096))' "$work/monitor"; sleep 5; run uptime || exit 1; }
    done
  done
  exit 0
fi
password=$(openssl rand -hex 16)
[ -z "${GITHUB_ACTIONS:-}" ] || echo "::add-mask::$password"
run 'umask 077; cat >/root/password' <<<"$password"
run mkdir /root/new /root/last
run 'cat >/root/commit' <<<"$PACKAGES_COMMIT"
scp "${opts[@]}" -P 2222 "$package" root@127.0.0.1:/root/new/
scp "${opts[@]}" -P 2222 "$last" root@127.0.0.1:/root/last/
scp "${opts[@]}" -P 2222 proof/guest.py root@127.0.0.1:/root/
# A wrong check doesn't end the run; a machine that can't be used does.
guest() {
  say "== $1"
  code=0
  run python3 /root/guest.py "$1" 2>&1 | tee -a "$work/log" || code=${PIPESTATUS[0]}
  [ "$code" != 0 ] || return 0
  run journalctl -b --no-pager -o short-monotonic -u "'seed*'" -u systemd-networkd -u NetworkManager | grep -v -i 'setup' | tail -80 | sed 's/^/  | /' || true
  [ "$code" = 3 ] || { say "WRONG the run stops here ($code)"; exit 1; }
}
if [ "$case" = update ]; then
  guest install-last
  restart
  guest restart-last
  guest update
  say "== the page"
  PASSWORD=$password node proof/page.mjs 2>&1 | tee -a "$work/log" || say "WRONG the page after the update"
  restart
  guest after-update
  exit 0
fi
guest install
guest trial
guest keep
restart
guest after-restart
guest back
guest cut-trial
restart
guest after-cut-trial
guest keep-again
guest uninstall
restart
guest after-uninstall
if [ "$kind" = deb ]; then guest purge; else echo "skipped: purge, which .rpm packages don't have"; fi

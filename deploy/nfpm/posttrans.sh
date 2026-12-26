#!/bin/sh
set -e

# RPM only. %posttrans runs once the whole transaction is done, after the old
# package's %preun and %postun, so nothing can stop seed after this starts it.
# postinstall.sh leaves the service to this script on RPM (#2861).
if command -v systemctl >/dev/null 2>&1; then
    [ ! -d /run/systemd/system ] || systemctl daemon-reload || true
    SERVICE=seed
    # shellcheck source=deploy/nfpm/service-units.sh
    . /usr/share/seed/service-units.sh
    # Idle until updates are turned on; see postinstall.sh.
    keep_unit seed-update.timer enable --now || true
    keep_unit seed-update.path reenable || true
    keep_unit seed-update-boot.timer enable || true
    # The root helper that records interface approvals for the seed account
    # (ADR 0036): socket-activated, so nothing runs until one is asked for.
    keep_unit seed-interface-approve.socket enable --now || true
    # The one that sets interface addresses, and its check at each start. A new
    # check runs now too: it starts the regular one again if an address is kept.
    # An upgrade does not stop the regular one.
    keep_unit seed-interface-address.socket enable --now || true
    keep_unit seed-interface-check.service enable --now || true
    keep_unit seed.service enable || true
    # Such as in a system image that is being built: the units are enabled for its first
    # boot, and there is nothing to start.
    if [ ! -d /run/systemd/system ]; then
        rm -f "$NOTE"
        if systemctl is-enabled --quiet seed.service 2>/dev/null; then
            echo "systemd is not running here, so Seed was not started. It starts at the next boot."
            echo "Then \`sudo seed setup link\` prints the link that finishes setup."
        fi
        exit 0
    fi
    state=$(service_state)
    if [ "$state" = start ] && systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl stop seed.service || true
    fi
    # See postinstall.sh: the service recreates its setup-code directory.
    [ "$state" = masked ] || /usr/bin/seed setup reset >/dev/null || true
    [ "$state" != start ] || systemctl start seed.service || true
    restart_timer seed-update-boot.timer
    rm -f "$NOTE"
    if [ "$state" != start ]; then
        say_state "$state"
        exit 0
    fi

    # `systemctl start` returns before the service can refuse to run, so watch it for a
    # moment before saying that it is there.
    running=yes
    i=0
    while [ "$i" -lt 5 ]; do
        if ! systemctl is-active --quiet seed.service 2>/dev/null; then
            running=no
            break
        fi
        i=$((i + 1))
        sleep 1
    done
    if [ "$running" = no ]; then
        echo "Seed is installed, but its service is not running. The end of its log:"
        journalctl --unit=seed.service --lines=4 --output=cat --no-pager 2>/dev/null || true
        exit 0
    fi
fi

# The first-run link, as postinstall.sh prints it on Debian.
status=0
link=$(/usr/bin/seed setup link --wait 30s 2>/dev/null) || status=$?
case "$status" in
    0)
        echo "Finish setup in your browser (the link works once, for 15 minutes):"
        echo "  $link"
        echo "From another computer, use this host's name or address in place of localhost."
        ;;
    3) echo "Sign in at https://localhost:8443" ;;
    *)
        echo "Web interface: https://localhost:8443"
        echo "The setup page explains how to finish setup once the seed service is running."
        ;;
esac

exit 0

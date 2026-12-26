#!/bin/sh
set -e

# RPM only. %posttrans runs once the whole transaction is done, after the old
# package's %preun and %postun, so nothing can stop seed after this starts it.
# postinstall.sh leaves the service to this script on RPM (#2861).
if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    # Idle until updates are turned on; see postinstall.sh.
    systemctl enable --now seed-update.timer >/dev/null 2>&1 || true
    systemctl reenable seed-update.path >/dev/null 2>&1 || true
    systemctl enable seed-update-boot.timer >/dev/null 2>&1 || true
    # The root helper that records interface approvals for the seed account
    # (ADR 0036): socket-activated, so nothing runs until one is asked for.
    systemctl enable --now seed-interface-approve.socket >/dev/null 2>&1 || true
    # The one that sets interface addresses, and its check at each start. The
    # check runs now too: it starts the regular one again if an address is kept.
    systemctl enable --now seed-interface-address.socket seed-interface-check.service >/dev/null 2>&1 || true
    systemctl enable seed.service >/dev/null 2>&1 || true
    if systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl stop seed.service || true
    fi
    # See postinstall.sh: the service recreates its setup-code directory.
    /usr/bin/seed setup reset >/dev/null || true
    systemctl start seed.service || true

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

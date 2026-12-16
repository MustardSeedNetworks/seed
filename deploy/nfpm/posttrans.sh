#!/bin/sh
set -e

# RPM only. %posttrans runs once the whole transaction is done, after the old
# package's %preun and %postun, so nothing can stop seed after this starts it.
# postinstall.sh leaves the service to this script on RPM (#2861).
if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    # Idle until updates are turned on; see postinstall.sh.
    systemctl enable --now seed-update.path seed-update.timer >/dev/null 2>&1 || true
    # The root helper that records interface approvals for the seed account
    # (ADR 0036): socket-activated, so nothing runs until one is asked for.
    systemctl enable --now seed-interface-approve.socket >/dev/null 2>&1 || true
    systemctl enable seed.service >/dev/null 2>&1 || true
    if systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl restart seed.service || true
    else
        systemctl start seed.service || true
    fi
fi

exit 0

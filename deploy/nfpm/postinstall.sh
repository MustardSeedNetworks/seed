#!/bin/sh
set -e

# dpkg calls this when preremove.sh refused the removal. Nothing was stopped,
# and starting the service again would run it on a half-finished update.
if [ "${1:-}" = abort-remove ]; then
    exit 0
fi

# The .deb asks whether to turn updates on (debconf-config.sh, ADR-0037).
# Read the answer before anything prints: confmodule owns stdout until
# db_stop. RPM has no debconf and passes a number, not "configure".
automatic_updates=""
if [ "${1:-}" = configure ] && [ -f /usr/share/debconf/confmodule ]; then
    . /usr/share/debconf/confmodule
    if db_get seed/automatic-updates; then
        automatic_updates="$RET"
    fi
    db_stop
fi

BINARY=/usr/bin/seed

if command -v setcap >/dev/null 2>&1; then
    setcap 'cap_net_raw,cap_net_admin,cap_net_bind_service=+ep' "$BINARY" || \
        echo "warning: could not set capabilities on $BINARY"
else
    echo "warning: setcap not found; install libcap/libcap2-bin for non-root diagnostics"
fi

PORT=8443

# The active firewall, if any, for the note that the port is not open.
active_firewall() {
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        echo "ufw"
    elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        echo "firewalld"
    fi
}

# RPM passes a count of installed versions and starts seed from posttrans.sh
# instead: %post runs before the old package's %preun, and the %preun of every
# release before #2861 stops and disables the service. dpkg passes a word.
case "${1:-}" in
    [0-9]*) start_service=no ;;
    *) start_service=yes ;;
esac

# Turn updates on only for a "yes" and only when no choice is saved yet, so an
# upgrade never overrides what an operator set in Settings or with the verb.
# The seed account owns /var/lib/seed/data, so root never writes there from
# the shell: `seed update` writes through roots' rooted, no-follow write.
# A link where the data directory should be is refused here as well.
if [ "$automatic_updates" = true ] && [ ! -L /var/lib/seed/data ] &&
    [ ! -L /var/lib/seed/data/update.json ] && [ ! -e /var/lib/seed/data/update.json ]; then
    "$BINARY" update --mode automatic --workdir /var/lib/seed || \
        echo "warning: could not turn on automatic updates; turn them on in the web UI under Settings."
fi

if [ "$start_service" = yes ] && command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    # The update triggers do nothing until updates are turned on. Never start
    # or stop seed-update.service here: when an update installs this package,
    # this script runs inside it.
    systemctl enable --now seed-update.timer >/dev/null 2>&1 || true
    # The service starts this one. enable only adds links; reenable makes them match
    # the [Install] section of the unit installed now.
    systemctl reenable seed-update.path >/dev/null 2>&1 || true
    # Enabled, not started: its time since the boot has passed, so it would run
    # at once, in the middle of this installation.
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
    # The service creates its setup-code directory afresh, under its own
    # account, when it starts: this repairs one an earlier manual run left
    # with the wrong owner.
    "$BINARY" setup reset >/dev/null || true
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
fi

cat <<'EOF'

==========================================
  Seed installed successfully
==========================================

EOF

# RPM prints the first-run link from posttrans.sh, once it has started seed.
# The link carries the one-time setup code, which only root and the seed
# account can read, so the operator never has to. Once the admin exists there
# is nothing to set up: point at the sign-in page instead.
if [ "$start_service" = yes ] && [ "${running:-}" = no ]; then
    echo "Seed is installed, but its service is not running. The end of its log:"
    journalctl --unit=seed.service --lines=4 --output=cat --no-pager 2>/dev/null || true
elif [ "$start_service" = yes ]; then
    status=0
    link=$("$BINARY" setup link --wait 30s 2>/dev/null) || status=$?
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
fi

cat <<'EOF'

Browser warns the connection is not private? In the web UI use
"Trust Seed's certificate" under the sign-in form (or Settings > General >
Trust this certificate) on the computer you browse from, and install the
download there.

Logs: journalctl -u seed -f

Seed does not check for updates unless you turn it on in the web UI under
Settings.

EOF

firewall=$(active_firewall)
if [ -n "$firewall" ]; then
    echo "$firewall is active and TCP ${PORT} is NOT open to the network. To reach the"
    echo "web interface from another computer, allow TCP ${PORT} in $firewall."
    echo ""
fi

exit 0

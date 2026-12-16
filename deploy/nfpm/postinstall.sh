#!/bin/sh
set -e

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

open_firewall() {
    opened=""
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        if ufw allow ${PORT}/tcp comment 'Seed WebUI HTTPS' >/dev/null 2>&1; then
            opened="ufw"
        fi
    fi
    if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        firewall-cmd --permanent --add-port=${PORT}/tcp >/dev/null 2>&1 || true
        firewall-cmd --reload >/dev/null 2>&1 || true
        opened="${opened:+$opened, }firewalld"
    fi
    if [ -n "$opened" ]; then
        echo "Opened TCP ${PORT} on: $opened (SEED_OPEN_FIREWALL set)"
    fi
}

firewall_hint() {
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
        echo "  sudo ufw allow ${PORT}/tcp"
    elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
        echo "  sudo firewall-cmd --permanent --add-port=${PORT}/tcp && sudo firewall-cmd --reload"
    fi
}

# Network exposure is the operator's choice. We do NOT open the firewall by
# default; set SEED_OPEN_FIREWALL=1 to opt in (e.g. automated provisioning).
case "${SEED_OPEN_FIREWALL:-0}" in
    1 | true | yes | TRUE | YES) open_firewall ;;
esac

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
# the shell: `seed update` writes through foundation's rooted, no-follow write.
# A link where the data directory should be is refused here as well.
if [ "$automatic_updates" = true ] && [ ! -L /var/lib/seed/data ] &&
    [ ! -L /var/lib/seed/data/update.json ] && [ ! -e /var/lib/seed/data/update.json ]; then
    "$BINARY" update --check on --automatic on --workdir /var/lib/seed || \
        echo "warning: could not turn on automatic updates; run: sudo seed update --check on --automatic on"
fi

if [ "$start_service" = yes ] && command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    # The update triggers do nothing until updates are turned on. Never start
    # or stop seed-update.service here: when an update installs this package,
    # this script runs inside it.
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

cat <<'EOF'

==========================================
  Seed installed successfully
==========================================

Web interface: https://localhost:8443

Commands:
  View logs:  journalctl -u seed -f
  Restart:    sudo systemctl restart seed
  Status:     sudo systemctl status seed
  Stop:       sudo systemctl stop seed

Browser warns the connection is not private? In the web UI use
"Trust Seed's certificate" under the sign-in form (or Settings > General >
Trust this certificate) on the computer you browse from, and install the
download there.

Seed does not check for updates unless you turn it on, in Settings or with:
  sudo seed update --check on --automatic on

EOF

# When we did not open the firewall, tell the operator how (only if one is active).
case "${SEED_OPEN_FIREWALL:-0}" in
    1 | true | yes | TRUE | YES) : ;;
    *)
        hint=$(firewall_hint)
        if [ -n "$hint" ]; then
            echo "An active firewall was detected; TCP ${PORT} is NOT open to the network."
            echo "To allow remote access to the web interface, run:"
            echo "$hint"
            echo "(or re-install with SEED_OPEN_FIREWALL=1 to open it automatically)"
            echo ""
        fi
        ;;
esac

exit 0

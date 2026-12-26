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
    [ ! -d /run/systemd/system ] || systemctl daemon-reload || true
    SERVICE=seed
    # shellcheck source=deploy/nfpm/service-units.sh
    . /usr/share/seed/service-units.sh
    # Missing on dpkg only, if it finishes an upgrade after a restart.
    [ -z "${2:-}" ] || note_again seed.service seed-update.timer seed-update.path seed-update-boot.timer \
        seed-interface-approve.socket seed-interface-address.socket seed-interface-check.service
    # The update triggers do nothing until updates are turned on. Never start
    # or stop seed-update.service here: when an update installs this package,
    # this script runs inside it.
    keep_unit seed-update.timer enable --now || true
    # The service starts this one. enable only adds links; reenable makes them match
    # the [Install] section of the unit installed now.
    keep_unit seed-update.path reenable || true
    # Finishes an update that was cut off. It runs at once when it is started, so
    # that comes last.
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
    state=$(service_state)
    # Such as in a system image that is being built: the units are enabled for its first
    # boot, and there is nothing to start.
    [ -d /run/systemd/system ] || state=image
    if [ "$state" = start ] && systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl stop seed.service || true
    fi
    # The service creates its setup-code directory afresh, under its own
    # account, when it starts: this repairs one an earlier manual run left
    # with the wrong owner.
    [ "$state" = masked ] || [ "$state" = image ] || "$BINARY" setup reset >/dev/null || true
    [ "$state" != start ] || systemctl start seed.service || true
    restart_timer seed-update-boot.timer

    # `systemctl start` returns before the service can refuse to run, so watch it for a
    # moment before saying that it is there.
    running=yes
    [ "$state" = start ] || running="$state"
    i=0
    while [ "$running" = yes ] && [ "$i" -lt 5 ]; do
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
elif [ "$start_service" = yes ] && [ "${running:-}" = image ]; then
    if systemctl is-enabled --quiet seed.service 2>/dev/null; then
        echo "systemd is not running here, so Seed was not started. It starts at the next boot."
        echo "Then \`sudo seed setup link\` prints the link that finishes setup."
    fi
elif [ "$start_service" = yes ] && [ "${running:-yes}" != yes ]; then
    say_state "$running"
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

[ "$start_service" = no ] || rm -f /run/seed.before-install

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

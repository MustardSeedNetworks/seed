#!/bin/sh
set -e

if ! getent group seed >/dev/null 2>&1; then
    groupadd --system seed
fi

if ! getent passwd seed >/dev/null 2>&1; then
    useradd --system \
        --gid seed \
        --home-dir /var/lib/seed \
        --no-create-home \
        --shell /usr/sbin/nologin \
        --comment "Seed Network Diagnostic Tool" \
        seed
fi

# Notes how the operator has the units, for service-units.sh once the new files are
# there. A note that is left is from an installation that was cut off, and still counts.
# dpkg passes a word, rpm the number of versions that there will be.
NOTE=/run/seed.before-install
case "${1:-}" in
    1 | install) : >"$NOTE" ;;
    *)
        if [ ! -e "$NOTE" ]; then
            for unit in seed.service seed-update.timer seed-update.path seed-update-boot.timer \
                seed-interface-approve.socket seed-interface-address.socket seed-interface-check.service; do
                [ -e "/usr/lib/systemd/system/$unit" ] || continue
                enabled=$(systemctl is-enabled "$unit" 2>/dev/null) || true
                active=$(systemctl is-active "$unit" 2>/dev/null) || true
                echo "$unit ${enabled:-unknown} ${active:-unknown}"
            done >"$NOTE"
        fi
        ;;
esac

exit 0

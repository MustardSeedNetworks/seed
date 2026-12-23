#!/bin/sh
set -e

# Stop the service only when the package is actually going away.
#
# RPM runs the OLD package's %preun *after* the NEW package's %post, so an
# unconditional stop here undid the upgrade: postinstall had just enabled and
# restarted seed, this stopped and disabled it, and the upgrade finished with
# the service down (#2861). dpkg runs prerm before the new postinst, which is
# why only the .rpm broke.
#
# RPM passes the number of versions that will remain (0 on removal, 1 or more
# during an upgrade); dpkg passes a word. postremove.sh keys off the same
# convention. niac-go#2085 and stem#1448 fixed the identical script.
case "${1:-}" in
    0 | remove | purge) ;;
    *) exit 0 ;;
esac

# Only the installed program can finish an update that was cut off, and without
# that the data may be no use to a later install. So this comes first, while
# everything still runs. The program says how to finish it, and how to remove
# Seed all the same. It exits 3 only for that: one that cannot answer could not
# finish the update either, so the removal goes ahead.
if [ -x /usr/bin/seed ]; then
    # No update may start between the answer and the removal.
    waiting=
    for unit in seed-update.timer seed-update.path seed-update-boot.timer; do
        if systemctl is-active --quiet "$unit" 2>/dev/null; then
            waiting="$waiting $unit"
            systemctl stop "$unit" || true
        fi
    done
    unfinished=0
    /usr/bin/seed update --unfinished --workdir /var/lib/seed || unfinished=$?
    if [ "$unfinished" -eq 3 ]; then
        for unit in $waiting; do
            systemctl start "$unit" || true
        done
        echo "Seed was not removed." >&2
        exit 1
    fi
fi

# Remove the trust `sudo seed install-ca` may have added, while the binary and
# its certificate are still installed. Not trusted is not an error.
if [ -x /usr/bin/seed ] && [ -f /var/lib/seed/certs/server.crt ]; then
    /usr/bin/seed install-ca --uninstall >/dev/null 2>&1 || true
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl disable --now seed-update.path seed-update.timer seed-update-boot.timer >/dev/null 2>&1 || true
    systemctl disable --now seed-interface-approve.socket >/dev/null 2>&1 || true
    if systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl stop seed.service || true
    fi
    if systemctl is-enabled --quiet seed.service 2>/dev/null; then
        systemctl disable seed.service || true
    fi
fi

exit 0

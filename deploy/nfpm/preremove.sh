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
# Seed all the same. It exits 3 when an update or a rollback is unfinished and 4
# when it cannot tell. With any other status it does not work, and could not
# finish an update either, so the removal goes ahead.
if [ -x /usr/bin/seed ]; then
    # The checks stop here so that no update starts between the answer and the
    # removal. Until that goes ahead, every way out of here starts them again.
    stopped=
    start_again() {
        for unit in $stopped; do
            systemctl start "$unit" ||
                echo "warning: could not start $unit again; run: sudo systemctl start $unit" >&2
        done
    }
    trap start_again EXIT
    trap 'exit 1' HUP INT TERM
    for unit in seed-update.timer seed-update.path seed-update-boot.timer; do
        if systemctl is-active --quiet "$unit" 2>/dev/null; then
            stopped="$stopped $unit"
            systemctl stop "$unit" || true
        fi
    done
    unfinished=0
    HOME=/var/lib/seed /usr/bin/seed update --unfinished --workdir /var/lib/seed || unfinished=$?
    case $unfinished in
    0) ;;
    3 | 4)
        echo "Seed was not removed." >&2
        if [ "$unfinished" -eq 4 ]; then
            echo "If what it says above does not help, this removes Seed without asking: sudo chmod a-x /usr/bin/seed, then remove it again. To keep Seed after all, run: sudo chmod a+x /usr/bin/seed" >&2
        fi
        exit 1
        ;;
    *)
        echo "warning: Seed could not be asked about an unfinished update (status $unfinished), so it could not finish one either. Removing it all the same." >&2
        ;;
    esac
    trap - EXIT HUP INT TERM
fi

# Addresses that Seed set go with it: nothing would take them away later. The
# program says what comes back, before it does it. Nothing may set a new one now.
if [ -x /usr/bin/seed ]; then
    systemctl stop seed-interface-address.socket seed.service 'seed-interface-address@*.service' >/dev/null 2>&1 || true
    /usr/bin/seed interface reset --all ||
        echo "warning: not every interface that Seed changed is as it was before; see above" >&2
fi

# Remove the trust `sudo seed install-ca` may have added, while the binary that
# knows how is still installed. Not trusted is not an error, and a failure does
# not stop the removal, but whatever it says is shown: it names certificates that
# stay trusted.
if [ -x /usr/bin/seed ]; then
    /usr/bin/seed install-ca --uninstall ||
        echo "warning: could not remove Seed's certificate from the trust store (reason above); the removal goes on" >&2
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl disable --now seed-update.path seed-update.timer seed-update-boot.timer >/dev/null 2>&1 || true
    systemctl disable --now seed-interface-approve.socket >/dev/null 2>&1 || true
    systemctl disable --now seed-interface-address.socket seed-interface-check.service >/dev/null 2>&1 || true
    systemctl stop seed-interface-check.path seed-interface-check.timer 'seed-interface-revert@*.service' >/dev/null 2>&1 || true
    if systemctl is-active --quiet seed.service 2>/dev/null; then
        systemctl stop seed.service || true
    fi
    if systemctl is-enabled --quiet seed.service 2>/dev/null; then
        systemctl disable seed.service || true
    fi
fi

# The helper's own folder goes too. A .back note there is of an interface that is not as
# it was before: then all of it stays, and Seed installed again before a restart finishes
# that.
helper=/run/seed-interface
if [ -d "$helper" ] && [ ! -L "$helper" ] && [ -z "$(find "$helper" -name '*.back')" ]; then
    rm -f "$helper"/lock "$helper"/*.system && rmdir "$helper" || true
fi

exit 0

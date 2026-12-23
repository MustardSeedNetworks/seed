#!/bin/sh
set -e

is_purge=0
is_final_remove=0
case "$1" in
    purge)
        is_purge=1
        ;;
    # rpm has no purge, so its removal keeps the data, as dpkg's remove does.
    remove|0)
        is_final_remove=1
        ;;
esac

# Forget the install-time update answer (debconf-config.sh). Before anything
# prints: confmodule owns stdout until db_stop.
if [ "$1" = purge ] && [ -e /usr/share/debconf/confmodule ]; then
    . /usr/share/debconf/confmodule
    db_purge
    db_stop
fi

if [ "$is_purge" -eq 1 ]; then
    if getent passwd seed >/dev/null 2>&1; then
        userdel seed >/dev/null 2>&1 || true
    fi
    if getent group seed >/dev/null 2>&1; then
        groupdel seed >/dev/null 2>&1 || true
    fi

    rm -rf /etc/seed /etc/seed-policy /var/lib/seed /var/log/seed
    # What the updater keeps beside the data, copies of it included.
    rm -rf /var/lib/.seed-rollback /var/lib/.seed-update-* /var/lib/.seed-taken-* /var/lib/.seed-moving /var/lib/.seed-updating
elif [ "$is_final_remove" -eq 1 ]; then
    echo "Seed removed. Its data is kept in /var/lib/seed, its settings in /etc/seed and its logs in /var/log/seed."
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
fi

exit 0

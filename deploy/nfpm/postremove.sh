#!/bin/sh
set -e

# dpkg takes back an upgrade that failed after preinstall.sh. The next one notes afresh
# how the operator has the units.
if [ "$1" = abort-upgrade ]; then
    rm -f /run/seed.before-install
fi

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
    # What the updater keeps beside the data, copies of it included: only its exact
    # names, only root's own and no links, and nothing that is, or has in it, another
    # file system or a bind mount. Where the mounts cannot be read, nothing is deleted.
    updater_files() {
        LC_ALL=C find /var/lib -regextype posix-extended -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.seed-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10}|replaced-data(\.new)?)|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.(seed-taken-[0-9a-f]{16}|\.seed-taken-[0-9a-f]{16}\.tmp-[A-Z2-7]{26})' \) "$@"
    }
    updater_files -exec grep -q / /proc/self/mountinfo \; \
        ! -exec grep -q ' {}[/ ]' /proc/self/mountinfo \; \
        -exec rm -rf --one-file-system --preserve-root=all {} + || true
    left=$(updater_files -print) || true
    if [ -n "$left" ]; then
        echo "warning: could not delete all the updater kept; look at these and delete them yourself:" >&2
        echo "$left" >&2
    fi
elif [ "$is_final_remove" -eq 1 ]; then
    echo "Seed removed. Its data is kept in /var/lib/seed, its settings in /etc/seed and its logs in /var/log/seed."
fi

if command -v systemctl >/dev/null 2>&1; then
    [ ! -d /run/systemd/system ] || systemctl daemon-reload || true
fi

exit 0

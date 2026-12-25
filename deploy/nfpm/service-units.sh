# shellcheck shell=sh
#
# Keeps systemd's units over an upgrade as the operator has them. The package's
# postinstall or posttrans script sources this, with SERVICE set to the unit's name
# without ".service". Seed, Stem, NIAC and Trellis have the same file: change all four.
#
# preinstall.sh has noted how each unit was, one "UNIT ENABLED ACTIVE" a line in
# systemctl's own words. A unit without a line is new, and so is every one on a first
# install.
NOTE="/run/$SERVICE.before-install"

noted() {
    if [ -e "$NOTE" ]; then
        sed -n "s/^$1 //p" "$NOTE"
    fi
}

# note_again UNIT...: dpkg can finish an upgrade after a restart, when the note is gone.
# Then the units are as they are now.
note_again() {
    [ ! -e "$NOTE" ] || return 0
    for unit in "$@"; do
        enabled=$(systemctl is-enabled "$unit" 2>/dev/null) || true
        active=$(systemctl is-active "$unit" 2>/dev/null) || true
        echo "$unit ${enabled:-unknown} ${active:-unknown}"
    done >"$NOTE"
}

# keep_unit UNIT VERB...: gives a new unit these words of systemctl. One that was enabled
# is enabled again, for what its new file says, and because the removal script of an older
# package may have turned it off since. Any other is left as it is.
keep_unit() {
    unit=$1
    shift
    case "$(noted "$unit")" in
        "") systemctl "$@" "$unit" >/dev/null 2>&1 ;;
        "enabled "*) systemctl "$1" "$unit" >/dev/null 2>&1 ;;
    esac
}

# service_state prints what is to become of the service: start, stopped, or masked for one
# that runs although it is masked. systemd could not start that one again.
service_state() {
    case "$(noted "$SERVICE.service")" in
        masked*" active" | masked*" activating" | masked*" reloading") echo masked ;;
        "" | *" active" | *" activating" | *" reloading" | *" failed") echo start ;;
        *) echo stopped ;;
    esac
}

# update_running tells whether the product's own updater runs this installation: then the
# product is among the processes above it, started by its update service or by hand.
update_running() {
    pid=$$
    while [ "${pid:-0}" -gt 1 ] && [ -r "/proc/$pid/status" ]; do
        [ "$(sed -n 's/^Name:[[:space:]]*//p' "/proc/$pid/status")" != "$SERVICE" ] || return 0
        pid=$(sed -n 's/^PPid:[[:space:]]*//p' "/proc/$pid/status")
    done
    return 1
}

# say_state STATE says why the service was not started. The updater stops the service
# itself and starts it again, so then there is nothing to say about a stopped one.
say_state() {
    case "$1" in
        masked)
            echo "The $SERVICE service is masked, so it was not restarted and still runs the old version."
            ;;
        stopped)
            ! update_running || return 0
            echo "The $SERVICE service was stopped before, so it was not started. To start it:"
            case "$(noted "$SERVICE.service")" in
                masked*) echo "  sudo systemctl unmask $SERVICE && sudo systemctl enable --now $SERVICE" ;;
                *) echo "  sudo systemctl enable --now $SERVICE" ;;
            esac
            ;;
    esac
}

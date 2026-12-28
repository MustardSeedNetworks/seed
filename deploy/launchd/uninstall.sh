#!/bin/bash
#
# Seed Uninstall Script for macOS
# Removes Seed launchd service and optionally all data
#
set -e

# Configuration
INSTALL_DIR="/usr/local/seed"
SELF=$(printf %q "$0")
# sudo can keep the caller's PATH, where these tools may be other versions.
export PATH=/usr/bin:/bin:/usr/sbin:/sbin
BINARY_NAME="seed"
PLIST_NAME="com.seed.plist"
PLIST_PATH="/Library/LaunchDaemons/$PLIST_NAME"
# Where the root daemon keeps state outside INSTALL_DIR, which holds its data,
# certificates and logs (internal/paths system mode).
DAEMON_DIRS=("/etc/seed" "/var/cache/seed")

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_step() {
    echo -e "${BLUE}[STEP]${NC} $1"
}

# Print usage
usage() {
    echo "Usage: $SELF [OPTIONS]"
    echo ""
    echo "Options:"
    echo "  --purge     Remove all data including configs, logs, surveys and the license;"
    echo "              keep the license key"
    echo "  --help      Show this help message"
    echo ""
    echo "Examples:"
    echo "  sudo $SELF           # Uninstall, keep data"
    echo "  sudo $SELF --purge   # Uninstall and remove all data"
}

# Check if running as root
if [[ $EUID -ne 0 ]]; then
    log_error "This script must be run as root (use sudo)"
    exit 1
fi

# Check if this is macOS
if [[ "$(uname)" != "Darwin" ]]; then
    log_error "This script is for macOS only."
    exit 1
fi

# Parse arguments
PURGE=false

while [[ $# -gt 0 ]]; do
    case $1 in
        --purge)
            PURGE=true
            shift
            ;;
        --help|-h)
            usage
            exit 0
            ;;
        *)
            log_error "Unknown option: $1"
            usage
            exit 1
            ;;
    esac
done

log_info "Uninstalling Seed from macOS..."
echo ""

stopped=""
held=""
service_ran=false
stop_update_jobs() {
    local name
    for name in com.seed.update com.seed.update-boot; do
        if launchctl print "system/$name" >/dev/null 2>&1; then
            [[ " $stopped " == *" $name "* ]] || stopped="$stopped $name"
            launchctl bootout "system/$name" 2>/dev/null || true
        fi
    done
}

# The updaters that end_update holds; empty when it holds none.
signal_held() {
    local pid
    for pid in $held; do kill "-$1" "$pid" 2>/dev/null || true; done
}

# Until the removal goes ahead, every way out starts again what was stopped, and
# nothing else: a service that was not running stays that way.
start_again() {
    local name
    signal_held CONT
    for name in $stopped; do
        launchctl print "system/$name" >/dev/null 2>&1 ||
            launchctl bootstrap system "/Library/LaunchDaemons/$name.plist" ||
            log_warn "could not start $name again; run: sudo launchctl bootstrap system /Library/LaunchDaemons/$name.plist"
    done
    if [[ "$service_ran" == true ]]; then
        launchctl kickstart system/com.seed ||
            log_warn "could not start the service again; run: sudo launchctl kickstart system/com.seed"
    fi
}

# The updates that run: root's processes of the installed program, or of one an
# update has since replaced, with "update" as an argument; options may come before
# it. The updater refuses to run from anywhere else. Other programs can have the same
# words somewhere in their arguments.
updaters() {
    local pid program
    for pid in $(pgrep -U 0 -f '(^|/)seed (.* )?update( |$)'); do
        [[ "$(ps -o ucomm= -p "$pid" | tr -d ' ')" == seed ]] || continue
        program=$(lsof -a -p "$pid" -d txt -Fn 2>/dev/null | sed -n '/^n/{s///p;q;}') || true
        [[ "$program" == "$INSTALL_DIR/seed" || ! -e "$program" ]] && echo "$pid"
    done
    return 0
}

# An installer with one of the updater's packages, or a downloaded one, or that
# package's own scripts, which outlive the installer.
installing() {
    pgrep -U 0 -f '^([^ ]*/)?installer .*(/\.seed-(update-|rollback/)|[/ ]seed-[0-9][^/ ]*\.pkg( |$))|^([^ ]*/)?[a-z]*sh ([^ ]+ )*[^ ]*/com\.seed[^/ ]*/(pre|post)install( |$)' >/dev/null
}

updating() {
    installing || [[ -n "$(updaters)" ]]
}

# --purge deletes everything, so an update that runs is ended, not finished. An
# installer cannot be stopped halfway and would put files back, so this waits for
# it. Its scripts load the jobs again, so it is over only when nothing has run for
# five seconds.
end_update() {
    local calm=0
    for _ in $(seq 300); do
        held=$(updaters)
        # Held while this looks, an updater cannot start an installer.
        signal_held STOP
        if installing; then
            signal_held CONT
            held=""
            calm=0
        elif [[ -n "$held" ]]; then
            signal_held TERM
            signal_held CONT
            sleep 3
            held=$(updaters)
            installing || signal_held KILL
            held=""
            calm=0
        else
            stop_update_jobs
            calm=$((calm + 1))
            [[ "$calm" -le 5 ]] || return 0
        fi
        sleep 1
    done
    log_error "the update of Seed that is running does not end. Nothing was removed; run this again with --purge, or restart the Mac."
    exit 1
}

# An update that was cut off, by a power failure say, can leave the data of two
# versions, and only the installed seed can put that right. So it does that
# first, while the update's files and the service are still here. If it cannot,
# nothing is removed: the data would be no use to a later install.
finish_update() {
    if [[ "$PURGE" != true ]] && updating; then
        log_error "an update of Seed is running. Nothing was removed; try again when it is done. If it does not end, restart the Mac."
        exit 1
    fi
    trap start_again EXIT
    trap 'exit 1' HUP INT TERM
    if [[ "$PURGE" == true ]]; then
        end_update
    elif [[ -x "$INSTALL_DIR/seed" ]]; then
        settle_update
    fi
    trap - EXIT HUP INT TERM
}

settle_update() {
    stop_update_jobs
    if updating; then # started since the first look
        log_error "an update of Seed is running. Nothing was removed; try again when it is done. If it does not end, restart the Mac."
        exit 1
    fi
    if launchctl print system/com.seed 2>/dev/null | grep -E '^[[:space:]]*pid = ' >/dev/null; then
        service_ran=true
    fi
    # A running service can hold the update up. It stays loaded, because
    # finishing the update starts it again.
    launchctl kill SIGTERM system/com.seed 2>/dev/null || true
    for _ in $(seq 30); do
        pgrep -f "^$INSTALL_DIR/seed( |$)" >/dev/null || break
        sleep 1
    done
    local unfinished=0
    HOME="$INSTALL_DIR" "$INSTALL_DIR/seed" update --settle --workdir "$INSTALL_DIR" || true
    # It passes over what it cannot read, so ask all the same.
    HOME="$INSTALL_DIR" "$INSTALL_DIR/seed" update --unfinished --workdir "$INSTALL_DIR" || unfinished=$?
    # 3 is an update or a rollback that is unfinished, and 4 that it cannot tell.
    # With any other status the program does not work, and could not finish an
    # update either.
    case $unfinished in
    0) ;;
    3 | 4)
        log_error "Nothing was removed: an update that was cut off is not finished, or that cannot be told (shown above)."
        log_error "Do what it says, then uninstall again. To delete Seed and all its data instead, run: sudo $SELF --purge"
        exit 1
        ;;
    *)
        log_warn "Seed could not be asked about an unfinished update (status $unfinished); removing it all the same."
        ;;
    esac
}
finish_update

# Step 1: Stop and unload service
log_step "1/3 Stopping service..."
if launchctl list | grep -q "com.seed"; then
    launchctl unload "$PLIST_PATH" 2>/dev/null || true
    sleep 2
    log_info "Service stopped"
else
    log_warn "Service was not loaded"
fi

for label in com.seed.update com.seed.update-boot; do
    launchctl bootout "system/$label" 2>/dev/null || true
    if [[ -f "/Library/LaunchDaemons/$label.plist" ]]; then
        rm -f "/Library/LaunchDaemons/$label.plist"
        log_info "Removed /Library/LaunchDaemons/$label.plist"
    fi
done

# Force kill if still running
if pgrep -f "^/usr/local/seed/seed( |\$)" > /dev/null 2>&1; then
    log_warn "Force stopping process..."
    pkill -f "^/usr/local/seed/seed( |\$)" || true
    sleep 1
fi

# still_trusted PRODUCT NAME RECORD UNTRUSTED: succeeds if a certificate on root's
# record is still in the System keychain, after naming each of them and the command
# that removes them. install-ca keeps on its record what it could not remove.
# UNTRUSTED is false if install-ca failed. The uninstall scripts of Seed, Stem, NIAC
# and Trellis share this function word for word.
still_trusted() {
    local product=$1 name=$2 record=$3 untrusted=$4
    local recorded="" stored hash left=""
    if [[ -f "$record" ]]; then
        recorded=$(awk '/BEGIN CERTIFICATE/ { c = "openssl x509 -noout -fingerprint -sha256" }
            c { print | c }
            /END CERTIFICATE/ { close(c); c = "" }' "$record" | sed 's/.*=//; s/://g')
        [[ -n "$recorded" ]] || untrusted=false
    fi
    stored=$(security find-certificate -a -Z /Library/Keychains/System.keychain) || untrusted=false
    for hash in $recorded; do
        if [[ "$stored" == *"$hash"* ]]; then
            left="$left $hash"
        fi
    done
    if [[ -n "$left" ]]; then
        echo "$product is removed, but these certificates of it, named \"$name\", are still in this Mac's System keychain, and may still be trusted:"
        for hash in $left; do
            echo "  SHA-256 $hash"
        done
        echo "To remove them, run this in Terminal on this Mac, not over ssh, and enter an administrator's password in each window macOS opens:"
        # Trust that is gone already is no reason to stop; any other failure is, and
        # keeps the record.
        cat <<'EOF'
  sudo sh -c '
    keychain=/Library/Keychains/System.keychain
    dir=$(mktemp -d) || exit 1
    trap "rm -rf \"$dir\"" EXIT
    awk -v dir="$dir" "/BEGIN CERTIFICATE/ { n++ } n { print > (dir \"/\" n) }" "$1" || exit 1
    for cert in "$dir"/*; do
      said=$(security remove-trusted-cert -d "$cert" 2>&1) || case $said in
        *"could not be found in the keychain"*) ;;
        *) echo "$said" >&2; exit 1 ;;
      esac
      hash=$(openssl x509 -in "$cert" -noout -fingerprint -sha256 | sed "s/.*=//; s/://g")
      stored=$(security find-certificate -a -Z "$keychain") && [ -n "$hash" ] || exit 1
      case $stored in
        *"$hash"*) security delete-certificate -Z "$hash" "$keychain" || exit 1 ;;
      esac
    done
EOF
        printf "    rm \"\$1\"' sh %q\n" "$record"
    elif [[ "$untrusted" == false ]]; then
        echo "$product is removed, but this Mac may still trust its certificate \"$name\"."
        echo "To remove it, open Keychain Access on this Mac, choose System, and delete every \"$name\" there."
    else
        return 1
    fi
}

# The installer offers to trust Seed's certificate; remove that trust while
# the binary is still here. Nothing to do if it was never trusted.
TRUST_RECORD="/Library/Application Support/seed/trust/trusted-root.crt"
UNTRUSTED=true
if [ -x /usr/local/seed/seed ] && { [ -f /usr/local/seed/certs/server.crt ] || [ -f "$TRUST_RECORD" ]; }; then
    log_info "macOS may now ask for an administrator's password, in a window on this Mac's screen, to remove Seed's certificate. If nobody answers within 5 minutes, the rest of Seed is still removed, and the last lines here say how to remove the certificate."
    /usr/local/seed/seed install-ca --uninstall || UNTRUSTED=false
fi

# Step 2: Remove launchd plist
log_step "2/3 Removing launchd configuration..."
# The Wi-Fi helper runs as a per-user LaunchAgent, so it has to be booted out
# of every GUI session before its plist is removed. The agent starts the app
# through `open`, so booting it out leaves the app running: end that too.
HELPER_LABEL="net.mustardseed.seed.wifihelper"
HELPER_PLIST_PATH="/Library/LaunchAgents/$HELPER_LABEL.plist"
HELPER_APP="/Library/Application Support/Seed/Seed Wi-Fi Helper.app"

for gui_uid in $(ps -axo uid=,comm= | awk '$1 != 0 && $2 ~ /\/loginwindow$/ { print $1 }' | sort -u); do
    launchctl bootout "gui/$gui_uid/$HELPER_LABEL" 2>/dev/null || true
done
pkill -f "^$HELPER_APP/Contents/MacOS/seed-wifi-helper( |$)" 2>/dev/null || true

if [[ -f "$HELPER_PLIST_PATH" ]]; then
    rm -f "$HELPER_PLIST_PATH"
    log_info "Removed $HELPER_PLIST_PATH"
fi

if [[ -d "$HELPER_APP" ]]; then
    rm -rf "$HELPER_APP"
    log_info "Removed $HELPER_APP"
fi

# The Applications entry the .pkg installs, which runs `seed open`.
LAUNCHER_APP="/Applications/Seed.app"
if [[ -d "$LAUNCHER_APP" ]]; then
    rm -rf "$LAUNCHER_APP"
    log_info "Removed $LAUNCHER_APP"
fi

# The Location Services entry survives removing the bundle; macOS keeps it
# until the user clears it themselves, so say so rather than leave it puzzling.
log_info "Note: 'Seed Wi-Fi Helper' may remain listed in System Settings >"
log_info "      Privacy & Security > Location Services. macOS keeps that entry;"
log_info "      it can be removed there."

if [[ -f "$PLIST_PATH" ]]; then
    rm -f "$PLIST_PATH"
    log_info "Removed $PLIST_PATH"
else
    log_warn "Plist not found"
fi

# Step 3: Remove files
log_step "3/3 Removing files..."

# The link the installer made, and not a file someone else put there.
COMMAND_LINK="/usr/local/bin/$BINARY_NAME"
if [[ "$(readlink "$COMMAND_LINK")" == "$INSTALL_DIR/$BINARY_NAME" ]]; then
    rm -f "$COMMAND_LINK"
    log_info "Removed $COMMAND_LINK"
fi

# Where install-ca records what it trusted; empty once that trust is gone.
rmdir "/Library/Application Support/Seed" 2>/dev/null || true

# Forget the package receipts, or macOS still lists Seed as installed.
for id in com.seed.pkg com.seed.trust.pkg com.seed.autoupdate.pkg com.seed.open-setup.pkg; do
    pkgutil --forget "$id" >/dev/null 2>&1 || true
done

if [[ "$PURGE" == true ]]; then
    # An installer that began after the last look has put files back.
    stop_update_jobs
    if updating || [[ -e /Library/LaunchDaemons/com.seed.plist ]]; then
        log_error "an installer of Seed ran meanwhile, and its data is still here. Run this again: sudo $SELF --purge"
        exit 1
    fi
    log_warn "Purge mode: Removing ALL data including configs and surveys"
    for dir in "$INSTALL_DIR" "${DAEMON_DIRS[@]}"; do
        if [[ -d "$dir" ]]; then
            rm -rf "$dir"
            log_info "Removed $dir and all contents"
        fi
    done
    # What the updater keeps beside the data, copies of it included: only its exact
    # names, only root's own and no links, in a folder only root can change, and
    # nothing on another file system.
    for dir in /usr/local /var/db; do
        [[ -e "$dir" ]] || continue
        owner="" mode=""
        read -r owner mode < <(stat -f '%u %Lp' "$dir") || true
        if [[ -z "$mode" ]]; then
            log_warn "could not look in $dir for what the updater keeps there"
            continue
        fi
        LC_ALL=C find -E "$dir" -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.seed-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10}|replaced-data(\.new)?)|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.(seed-taken-[0-9a-f]{16}|\.seed-taken-[0-9a-f]{16}\.tmp-[A-Z2-7]{26})' \) -print |
            while IFS= read -r path; do
                if [[ "$owner" != 0 ]] || ((8#$mode & 8#022)); then
                    log_warn "did not delete $path, because not only root can change $dir; look at it and delete it yourself"
                elif [[ "$(stat -f %d "$path")" != "$(stat -f %d "$dir")" ]] || ! rm -rfx "$path"; then
                    log_warn "could not delete $path"
                fi
            done
    done
else
    # Keep configs, logs, data - just remove binary
    if [[ -f "$INSTALL_DIR/$BINARY_NAME" ]]; then
        rm -f "$INSTALL_DIR/$BINARY_NAME"
        rm -f "$INSTALL_DIR/${BINARY_NAME}.bak" "$INSTALL_DIR/LICENSE" \
            "$INSTALL_DIR/iperf3" "$INSTALL_DIR/iperf3.LICENSE"
        log_info "Removed binary"
    fi

    if [[ -d "$INSTALL_DIR" ]]; then
        log_warn "Data preserved:"
        log_warn "  - Config: /etc/seed/"
        log_warn "  - Data:   $INSTALL_DIR/data/"
        log_warn "  - Logs:   $INSTALL_DIR/logs/"
        echo ""
        log_info "To remove all data, run: sudo $SELF --purge"
    fi
fi

if [[ "$PURGE" != true && -d "$INSTALL_DIR" ]]; then
    echo ""
    echo "Note: Configuration and data were preserved."
    echo "Run 'sudo $SELF --purge' to remove everything."
fi

echo ""
if still_trusted Seed "The Seed Self-Signed" "$TRUST_RECORD" "$UNTRUSTED" >&2; then
    exit 1
fi
log_info "Uninstall complete!"

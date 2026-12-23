#!/bin/bash
#
# Seed Uninstall Script for macOS
# Removes Seed launchd service and optionally all data
#
set -e

# Configuration
INSTALL_DIR="/usr/local/seed"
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
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Options:"
    echo "  --purge     Remove all data including configs, logs, and surveys"
    echo "  --help      Show this help message"
    echo ""
    echo "Examples:"
    echo "  sudo $0           # Uninstall, keep data"
    echo "  sudo $0 --purge   # Uninstall and remove all data"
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
stop_update_jobs() {
    local name
    for name in com.seed.update com.seed.update-boot; do
        if launchctl print "system/$name" >/dev/null 2>&1; then
            [[ " $stopped " == *" $name "* ]] || stopped="$stopped $name"
            launchctl bootout "system/$name" 2>/dev/null || true
        fi
    done
}

# Until the removal goes ahead, every way out starts again what was stopped.
start_again() {
    local name
    for name in $stopped; do
        launchctl print "system/$name" >/dev/null 2>&1 ||
            launchctl bootstrap system "/Library/LaunchDaemons/$name.plist" ||
            log_warn "could not start $name again; run: sudo launchctl bootstrap system /Library/LaunchDaemons/$name.plist"
    done
    if launchctl print system/com.seed >/dev/null 2>&1; then
        launchctl kickstart system/com.seed ||
            log_warn "could not start the service again; run: sudo launchctl kickstart system/com.seed"
    fi
}

# An update is running while its updater is, or the installer it started, or the
# package's own scripts, which outlive both.
updating() {
    pgrep -f '(^|/)seed update( |$)|/\.seed-(update-|rollback/)|/com\.seed[^ ]*/(pre|post)install( |$)' >/dev/null
}

# --purge deletes everything, so an update that runs is ended, not finished. The
# installer cannot be stopped halfway, so this waits for it: it would put files back.
# Its scripts load the jobs again.
end_update() {
    for _ in $(seq 300); do
        stop_update_jobs
        pkill -KILL -f '(^|/)seed update( |$)' || true
        updating || return 0
        sleep 1
    done
    log_error "the update of Seed that is running does not end. Nothing was removed; try again when it is done."
    exit 1
}

# An update that was cut off, by a power failure say, can leave the data of two
# versions, and only the installed seed can put that right. So it does that
# first, while the update's files and the service are still here. If it cannot,
# nothing is removed: the data would be no use to a later install.
finish_update() {
    if [[ "$PURGE" != true ]] && updating; then
        log_error "an update of Seed is running. Nothing was removed; try again when it is done."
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
        log_error "Do what it says, then uninstall again. To delete Seed and all its data instead, run: sudo $0 --purge"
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
if pgrep -f "/usr/local/seed/seed" > /dev/null 2>&1; then
    log_warn "Force stopping process..."
    pkill -f "/usr/local/seed/seed" || true
    sleep 1
fi

# The installer offers to trust Seed's certificate; remove that trust while
# the binary and the certificate are still here. Nothing to do if it was
# never trusted.
if [ -x /usr/local/seed/seed ] && [ -f /usr/local/seed/certs/server.crt ]; then
    log_info "Removing Seed's certificate from the System keychain; if it is the last one this Mac trusts, macOS asks for an administrator's password in a window"
    /usr/local/seed/seed install-ca --uninstall ||
        log_warn "Seed's certificate is still trusted; remove it in Keychain Access (System keychain)."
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
        [[ -n "$(find "$dir" -maxdepth 0 -user 0 ! -perm +022 2>/dev/null)" ]] || continue
        LC_ALL=C find -E "$dir" -mindepth 1 -maxdepth 1 -user 0 \
            \( -type d -regex '.*/\.seed-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10})|taken-[0-9a-f]{16}-old)' \
            -o -type f -regex '.*/\.seed-taken-[0-9a-f]{16}' \) -print |
            while IFS= read -r path; do
                if [[ "$(stat -f %d "$path")" != "$(stat -f %d "$dir")" ]] || ! rm -rfx "$path"; then
                    log_warn "could not delete $path"
                fi
            done
    done
else
    # Keep configs, logs, data - just remove binary
    if [[ -f "$INSTALL_DIR/$BINARY_NAME" ]]; then
        rm -f "$INSTALL_DIR/$BINARY_NAME"
        rm -f "$INSTALL_DIR/${BINARY_NAME}.bak"
        log_info "Removed binary"
    fi

    if [[ -d "$INSTALL_DIR" ]]; then
        log_warn "Data preserved:"
        log_warn "  - Config: /etc/seed/"
        log_warn "  - Data:   $INSTALL_DIR/data/"
        log_warn "  - Logs:   $INSTALL_DIR/logs/"
        echo ""
        log_info "To remove all data, run: sudo $0 --purge"
    fi
fi

echo ""
log_info "Uninstall complete!"

if [[ "$PURGE" != true && -d "$INSTALL_DIR" ]]; then
    echo ""
    echo "Note: Configuration and data were preserved."
    echo "Run 'sudo $0 --purge' to remove everything."
fi

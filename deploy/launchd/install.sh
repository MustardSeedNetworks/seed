#!/bin/bash
#
# Seed Installation Script for macOS
# Installs Seed as a launchd service on macOS
#
set -e

# Configuration
INSTALL_DIR="/usr/local/seed"
BINARY_NAME="seed"
PLIST_NAME="com.seed.plist"
PLIST_DEST="/Library/LaunchDaemons/$PLIST_NAME"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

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
    echo "Usage: $0 [BINARY_PATH]"
    echo ""
    echo "Examples:"
    echo "  sudo $0                    # Use ./seed binary"
    echo "  sudo $0 /path/to/seed      # Use specified binary"
    echo "  sudo $0 --help             # Show this help message"
}

# Check if running as root
if [[ $EUID -ne 0 ]]; then
    log_error "This script must be run as root (use sudo)"
    exit 1
fi

# Check if this is macOS
if [[ "$(uname)" != "Darwin" ]]; then
    log_error "This script is for macOS only. Use systemd scripts for Linux."
    exit 1
fi

# Handle arguments
if [[ "$1" == "--help" || "$1" == "-h" ]]; then
    usage
    exit 0
fi

# Check if binary exists in current directory or is provided
BINARY_PATH=""
if [[ -n "$1" && -f "$1" ]]; then
    BINARY_PATH="$1"
elif [[ -f "./${BINARY_NAME}" ]]; then
    BINARY_PATH="./${BINARY_NAME}"
else
    log_error "Seed binary not found."
    log_error "Please run from the directory containing the binary or provide the path."
    usage
    exit 1
fi

log_info "Installing Seed on macOS..."
echo ""

# Get version of binary being installed
NEW_VERSION=$("$BINARY_PATH" version 2>/dev/null || echo "unknown")

echo "┌────────────────────────────────────────────────────────┐"
echo "│  Seed macOS Installation                               │"
echo "├────────────────────────────────────────────────────────┤"
printf "│  Version:     %-41s │\n" "$NEW_VERSION"
printf "│  Install dir: %-41s │\n" "$INSTALL_DIR"
echo "└────────────────────────────────────────────────────────┘"
echo ""

# Step 1: Create installation directory
log_step "1/6 Creating installation directory..."
mkdir -p "$INSTALL_DIR"
mkdir -p "$INSTALL_DIR/logs"
log_info "Created $INSTALL_DIR"

# Step 2: Stop existing service if running
log_step "2/6 Checking for existing service..."
PRODUCT=seed
log() { log_info "$1"; }
# shellcheck source=deploy/launchd/launchd-jobs.sh
. "$SCRIPT_DIR/launchd-jobs.sh"
note_jobs
if [[ "$(noted_service)" != idle ]]; then
    stop_service
fi

# Step 3: Copy binary
log_step "3/6 Installing binary..."
cp "$BINARY_PATH" "$INSTALL_DIR/$BINARY_NAME"
chmod 755 "$INSTALL_DIR/$BINARY_NAME"
log_info "Binary installed"
IPERF3="$(dirname "$BINARY_PATH")/iperf3"
if [[ -f "$IPERF3" ]]; then
    install -m 0755 "$IPERF3" "$INSTALL_DIR/iperf3"
    install -m 0644 "$IPERF3.LICENSE" "$INSTALL_DIR/iperf3.LICENSE"
fi

# As the .pkg does (deploy/macos/scripts/postinstall): the commands the UI and
# the docs show are `sudo seed ...`. A file someone else put there stays.
COMMAND_LINK="/usr/local/bin/$BINARY_NAME"
mkdir -p "$(dirname "$COMMAND_LINK")"
if [[ ! -e "$COMMAND_LINK" && ! -L "$COMMAND_LINK" ]]; then
    ln -s "$INSTALL_DIR/$BINARY_NAME" "$COMMAND_LINK"
elif [[ "$(readlink "$COMMAND_LINK")" != "$INSTALL_DIR/$BINARY_NAME" ]]; then
    log_warn "$COMMAND_LINK is not this install's; run $INSTALL_DIR/$BINARY_NAME instead"
fi

# Step 4: Install launchd plist
log_step "4/6 Installing launchd service..."
if [[ -f "$SCRIPT_DIR/$PLIST_NAME" ]]; then
    cp "$SCRIPT_DIR/$PLIST_NAME" "$PLIST_DEST"
else
    # Create plist inline if not found
    cat > "$PLIST_DEST" << 'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.seed</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/seed/seed</string>
    </array>
    <key>WorkingDirectory</key>
    <string>/usr/local/seed</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <dict>
        <key>SuccessfulExit</key>
        <false/>
    </dict>
    <key>StandardErrorPath</key>
    <string>/usr/local/seed/logs/seed.error.log</string>
    <key>EnvironmentVariables</key>
    <dict>
        <key>HOME</key>
        <string>/usr/local/seed</string>
    </dict>
    <!-- A start that would fail the same way until someone acts exits 0 under
         launchd, which leaves it stopped. This holds any other failing start to
         one in 30 seconds; a daemon that ran longer is restarted at once. -->
    <key>ThrottleInterval</key>
    <integer>30</integer>
</dict>
</plist>
EOF
fi
chmod 644 "$PLIST_DEST"
chown root:wheel "$PLIST_DEST"
log_info "Launchd plist installed"

# Step 5: Load and start service
log_step "5/6 Starting service..."
start_jobs || exit 1
if [[ "$SERVICE_WANTED" != yes ]]; then
    log_info "Installation successful"
    exit 0
fi

# Wait for startup
sleep 3

# Step 6: Verify
log_step "6/6 Verifying installation..."
echo ""

if launchctl list | grep -q "com.seed"; then
    # Check if process is actually running
    if pgrep -f "/usr/local/seed/seed" > /dev/null; then
        log_info "Installation successful!"
        echo ""
        echo "┌────────────────────────────────────────────────────────┐"
        echo "│  Status: RUNNING                                       │"
        echo "├────────────────────────────────────────────────────────┤"
        printf "│  Version: %-46s │\n" "$("$INSTALL_DIR/$BINARY_NAME" version 2>/dev/null || echo 'unknown')"
        printf "│  PID:     %-46s │\n" "$(pgrep -f '/usr/local/seed/seed')"
        printf "│  Logs:    %-46s │\n" "$INSTALL_DIR/logs/"
        echo "└────────────────────────────────────────────────────────┘"
        echo ""
        echo "Commands:"
        echo "  View logs:      tail -f $INSTALL_DIR/logs/seed.log"
        echo "  View errors:    tail -f $INSTALL_DIR/logs/seed.error.log"
        echo "  Stop:           sudo launchctl unload $PLIST_DEST"
        echo "  Start:          sudo launchctl load $PLIST_DEST"
        echo "  Restart:        sudo launchctl unload $PLIST_DEST && sudo launchctl load $PLIST_DEST"
        echo ""

        # As the .deb and .rpm do (deploy/nfpm/posttrans.sh): the one-time link
        # for a first install, or where to sign in once an admin exists.
        link_status=0
        link=$("$INSTALL_DIR/$BINARY_NAME" setup link --wait 30s 2>/dev/null) || link_status=$?
        case "$link_status" in
            0)
                echo "Finish setup in your browser (the link works once, for 15 minutes):"
                echo "  $link"
                ;;
            3) echo "Sign in at https://localhost:8443" ;;
            *) echo "Open https://localhost:8443; the setup page explains how to finish setup." ;;
        esac
    else
        log_error "Service loaded but process not running!"
        log_error "Check logs: tail -f $INSTALL_DIR/logs/seed.error.log"
        exit 1
    fi
else
    log_error "Failed to load launchd service!"
    log_error "Check: sudo launchctl load $PLIST_DEST"
    exit 1
fi

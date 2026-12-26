#!/bin/bash
#
# Wi-Fi helper agent lifecycle, sourced by the package's preinstall and
# postinstall. Not a package script itself: the installer runs only those two.
#
# The agent runs `/usr/bin/open -W -a <app>`, so LaunchServices, not launchd,
# starts the helper app. Booting the agent out stops `open` and leaves the app
# running, on an executable the package is about to replace. A replaced bundle
# no longer matches the running code, the daemon refuses its signature
# (OSStatus -67034), and Wi-Fi and Bluetooth stay dead until someone kills it.
# So stopping the helper means booting out the agent and ending the app.

WIFI_HELPER_LABEL="net.mustardseed.seed.wifihelper"
WIFI_HELPER_PLIST="/Library/LaunchAgents/$WIFI_HELPER_LABEL.plist"
WIFI_HELPER_APP="/Library/Application Support/Seed/Seed Wi-Fi Helper.app"
WIFI_HELPER_EXEC="$WIFI_HELPER_APP/Contents/MacOS/seed-wifi-helper"

# gui_uids prints the uid of every user with a GUI login session, one per line:
# each such session runs its own loginwindow. Fast user switching can leave
# several, and each may be running a helper. The login window itself runs
# loginwindow as root, which has no session to load an agent into.
gui_uids() {
    /bin/ps -axo uid=,comm= | /usr/bin/awk '$1 != 0 && $2 ~ /\/loginwindow$/ { print $1 }' | /usr/bin/sort -u
}

stop_wifi_helper() {
    local uid
    for uid in $(gui_uids); do
        /bin/launchctl bootout "gui/$uid/$WIFI_HELPER_LABEL" 2>/dev/null || true
    done

    # Whole command line, so nothing else that mentions the path is touched.
    # Wait for SIGTERM before forcing it: the helper exits on it within a scan.
    /usr/bin/pkill -TERM -f "^$WIFI_HELPER_EXEC( |$)" 2>/dev/null || return 0
    local _
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        /usr/bin/pgrep -f "^$WIFI_HELPER_EXEC( |$)" >/dev/null || return 0
        sleep 0.5
    done
    /usr/bin/pkill -KILL -f "^$WIFI_HELPER_EXEC( |$)" 2>/dev/null || true
}

# start_wifi_helper loads the agent into every GUI session. Users who are not
# logged in get it from /Library/LaunchAgents at their next login. A user who has
# disabled it keeps it so.
start_wifi_helper() {
    local uid sessions=0
    for uid in $(gui_uids); do
        sessions=1
        if /bin/launchctl print-disabled "gui/$uid" 2>/dev/null |
            /usr/bin/grep -E "\"$WIFI_HELPER_LABEL\" => (disabled|true)" >/dev/null; then
            log "The Wi-Fi helper is disabled for uid $uid, so it was not started"
        elif /bin/launchctl bootstrap "gui/$uid" "$WIFI_HELPER_PLIST" 2>/dev/null; then
            log "Wi-Fi helper started for uid $uid"
        else
            log "Warning: could not start the Wi-Fi helper for uid $uid; it will start at next login"
        fi
    done
    if [ "$sessions" -eq 0 ]; then
        log "No GUI session - Wi-Fi helper will start at next login"
    fi
}

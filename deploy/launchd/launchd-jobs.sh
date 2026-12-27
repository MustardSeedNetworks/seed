# shellcheck shell=bash
#
# Keeps launchd's jobs over an upgrade as the operator has them. The macOS package's
# preinstall and postinstall source this, and so do the archive's scripts. They set
# PRODUCT and define log first. Seed, Stem and NIAC have the same file: change all three.
#
# A first install enables and starts the service. An upgrade starts only a service
# that ran, and never enables a job that was disabled. What launchd had is gone by
# the time the new files are there, so note_jobs notes it before.

SERVICE="com.$PRODUCT"
JOBS="$SERVICE $SERVICE.update $SERVICE.update-boot"
PLISTS=/Library/LaunchDaemons
NOTE="/usr/local/$PRODUCT/.before-install"

job_loaded() {
    launchctl print "system/$1" >/dev/null 2>&1
}

# launchd remembers this when the product is removed. Older systems say "true".
job_disabled() {
    launchctl print-disabled system 2>/dev/null | grep -E "\"$1\" => (disabled|true)" >/dev/null
}

# Loaded, but ended on request. launchd starts a service that failed again, so one
# that waits for that is not idle.
service_idle() {
    local job
    job=$(launchctl print "system/$SERVICE" 2>/dev/null)
    grep 'state = not running' <<<"$job" >/dev/null && grep 'last exit code = 0' <<<"$job" >/dev/null
}

# Loaded and not ended on request.
service_on() {
    job_loaded "$SERVICE" && ! service_idle
}

# The updater stops the service before it runs the installer.
updating() {
    pgrep -U 0 -f "(^|/)$PRODUCT (.* )?update( |\$)" >/dev/null
}

# note_jobs notes which jobs this computer did not have, and whether the service is
# running, idle or stopped. An installation that was cut off has stopped the service
# itself, so what that one noted still counts. During an update it counts as running:
# the updaters up to now start a stopped one too, and take a refused start for a failed
# update.
note_jobs() {
    local before="" job service=stopped
    [ ! -f "$NOTE" ] || before=$(cat "$NOTE")
    mkdir -p "$(dirname "$NOTE")"
    if job_loaded "$SERVICE"; then
        service=running
        if service_idle && ! updating; then
            service=idle
        fi
    elif updating || grep -x 'service running' <<<"$before" >/dev/null; then
        service=running
    fi
    {
        for job in $JOBS; do
            if [ ! -e "$PLISTS/$job.plist" ] || grep -x "new $job" <<<"$before" >/dev/null; then
                echo "new $job"
            fi
        done
        echo "service $service"
    } >"$NOTE"
}

job_new() {
    grep -sx "new $1" "$NOTE" >/dev/null
}

noted_service() {
    if job_new "$SERVICE"; then
        echo new
    else
        sed -n 's/^service //p' "$NOTE" || true
    fi
}

# The jobs that update the product may be what runs this installation, and unloading one
# ends its updater before it has checked the new version. The daily job is never unloaded,
# the boot job only while launchd says that it is not running.
may_unload() {
    case "$1" in
        "$SERVICE") return 0 ;;
        "$SERVICE.update-boot")
            launchctl print "system/$1" 2>/dev/null | grep 'state = not running' >/dev/null
            ;;
        *) return 1 ;;
    esac
}

# unload_job JOB SECONDS unloads the job. launchd lists it until its process has ended,
# and cannot load it again before that. It fails if the job is still listed by then.
unload_job() {
    may_unload "$1" || return 1
    launchctl bootout "system/$1" 2>/dev/null || true
    local _
    for _ in $(seq "$2"); do
        job_loaded "$1" || return 0
        sleep 1
    done
    return 1
}

# stop_service unloads the service. launchd kills it if it has not ended after 20 seconds.
stop_service() {
    unload_job "$SERVICE" 30 || log "Warning: the service has not ended after 30 seconds"
}

# start_service loads the service, which starts it. One that ran although it was
# disabled runs again, and is still disabled. launchd loads no disabled job.
start_service() {
    local disabled=false failed=0
    if [ "$1" = new ]; then
        launchctl enable "system/$SERVICE"
    elif job_disabled "$SERVICE"; then
        disabled=true
        launchctl enable "system/$SERVICE"
    fi
    launchctl bootstrap system "$PLISTS/$SERVICE.plist" || failed=1
    if [ "$disabled" = true ]; then
        launchctl disable "system/com.$PRODUCT"
    fi
    if [ "$failed" -ne 0 ]; then
        log "Error: launchd could not start the service. Try: sudo launchctl bootstrap system $PLISTS/$SERVICE.plist"
    fi
    return "$failed"
}

# start_boot_job loads the job that finishes an update that was cut off, so that it goes by
# what its file says now and not only from the next restart on. It runs at once.
start_boot_job() {
    local job="$SERVICE.update-boot"
    if [ ! -f "$PLISTS/$job.plist" ] || job_disabled "$job"; then
        return 0
    fi
    if job_loaded "$job"; then
        may_unload "$job" || return 0
        unload_job "$job" 10 || true
    fi
    launchctl bootstrap system "$PLISTS/$job.plist" && return 0
    sleep 2
    launchctl bootstrap system "$PLISTS/$job.plist" ||
        log "Warning: could not load $PLISTS/$job.plist; macOS loads it at the next restart"
}

# start_jobs puts the jobs back as they were noted, and starts the new ones. It sets
# SERVICE_WANTED if the service is to run now, and fails if launchd did not start it.
export SERVICE_WANTED=no
start_jobs() {
    local service failed=0
    service=$(noted_service)
    case "$service" in
        idle) log "The service was stopped before, so it was not started. To start it: sudo launchctl kickstart system/$SERVICE" ;;
        stopped)
            log "The service was stopped before, so it was not started. To start it:"
            log "sudo launchctl enable system/$SERVICE && sudo launchctl bootstrap system $PLISTS/$SERVICE.plist"
            ;;
        *)
            SERVICE_WANTED=yes
            # Covers a service that was loaded since it was stopped for this installation.
            stop_service
            start_service "$service" || failed=1
            ;;
    esac
    # The update trigger exits before any network call until an operator turns
    # updates on, so a new one is always loaded. During an update it is the job
    # that runs the installer: never unload it.
    if job_new "$SERVICE.update" && [ -f "$PLISTS/$SERVICE.update.plist" ]; then
        launchctl enable "system/$SERVICE.update"
        job_loaded "$SERVICE.update" ||
            launchctl bootstrap system "$PLISTS/$SERVICE.update.plist" ||
            log "Warning: could not load the update trigger; check $PLISTS/$SERVICE.update.plist"
    fi
    if job_new "$SERVICE.update-boot"; then
        launchctl enable "system/$SERVICE.update-boot"
    fi
    start_boot_job
    # Another try goes by the note. An updater goes back to the old version instead.
    if [ "$failed" -eq 0 ] || updating; then
        rm -f "$NOTE"
    fi
    return "$failed"
}

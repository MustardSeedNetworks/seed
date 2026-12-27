#!/usr/bin/env bash
#
# The macOS package's scripts must not unload the update job. An update from
# Settings, or an automatic one, runs as the launchd job com.seed.update, and
# that job is running the installer: unloading it kills the updater before it
# can check the new version or put the old one back. The job that finishes an
# update that was cut off, com.seed.update-boot, can be running it as well.
#
# So every launchctl command that ends a job has to name the daemon, as com.seed or
# as "com.$PRODUCT". One variable is allowed, once: unload_job in launchd-jobs.sh ends
# the job it is given, after may_unload has agreed. This check asks may_unload itself,
# with a stand-in for launchctl. Any other variable or a loop is refused, because this
# check could not tell what it stops. The Wi-Fi helper is an agent in a person's own
# session (gui/), where no update job is.
#
# At its end it breaks launchd-jobs.sh in the ways it is there for, and has to notice.

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

jobs=deploy/launchd/launchd-jobs.sh
files=(deploy/macos/*scripts/* deploy/macos/build-pkg.sh)
ends='launchctl[[:space:]]+(bootout|unload|remove|kill|disable|kickstart[[:space:]]+-k)'
daemon='launchctl[[:space:]]+(bootout|disable)[[:space:]]+(system/com\.seed([[:space:]]|$)|"system/com\.\$PRODUCT"|"gui/\$uid/\$WIFI_HELPER_LABEL")'
guard="    may_unload \"\$1\" || return 1"
guarded="    launchctl bootout \"system/\$1\" 2>/dev/null || true"

# may_unload_says JOBS LABEL STATE asks JOBS' may_unload while launchd says STATE of the job.
may_unload_says() (
	state=$3
	launchctl() {
		case "$state" in
		failed) return 113 ;;
		empty) ;;
		*) printf '%s = {\n\tstate = %s\n\tlast exit code = 0\n}\n' "$2" "$state" ;;
		esac
	}
	export PRODUCT=seed
	# shellcheck source=deploy/launchd/launchd-jobs.sh
	. "$1"
	if may_unload "$2"; then echo yes; else echo no; fi
)

# check JOBS says what is wrong in JOBS and the package's scripts, and fails if anything is.
check() {
	local wrong=0 body label want state got
	body=$(sed -n '/^unload_job() {$/,/^}$/p' "$1")
	if [ "$(sed -n 2p <<<"$body")" != "$guard" ] || [ "$(grep -c '^unload_job()' "$1")" != 1 ] ||
		[ "$(grep -cFx "$guarded" <<<"$body")" != 1 ] || [ "$(grep -cFx "$guarded" "$1")" != 1 ]; then
		echo "unload_job no longer asks may_unload first, or its bootout is not there exactly once"
		wrong=1
	fi
	if { grep -nHE "$ends" "${files[@]}" /dev/null || true; grep -vFx "$guarded" "$1" | grep -E "$ends" | sed 's/^/launchd-jobs.sh:0:/'; } |
		grep -vE '^[^:]*:[0-9]+:[[:space:]]*#' | grep -vE "$daemon"; then
		echo "a package script may end the update job that is running it"
		wrong=1
	fi
	while read -r label want state; do
		got=$(may_unload_says "$1" "$label" "$state")
		if [ "$got" != "$want" ]; then
			echo "may_unload says $got for $label while launchd says: $state"
			wrong=1
		fi
	done <<-'EOF'
		com.seed yes running
		com.seed yes not running
		com.seed.update no running
		com.seed.update no not running
		com.seed.other no not running
		com.seed.update-boot yes not running
		com.seed.update-boot no running
		com.seed.update-boot no failed
		com.seed.update-boot no empty
		com.seed.update-boot no spawn scheduled
	EOF
	return "$wrong"
}

if ! check "$jobs"; then
	echo "error: see scripts/check-macos-update-job.sh" >&2
	exit 1
fi
if ! grep -qx "[[:space:]]*stop_service" deploy/macos/scripts/preinstall ||
	! grep -qx "PRODUCT=seed" deploy/macos/scripts/preinstall; then
	echo "error: preinstall no longer stops the daemon as this check knows it, so the check proves nothing" >&2
	exit 1
fi

broken=$(mktemp)
trap 'rm -f "$broken"' EXIT
# notices WHAT SAYS AWK breaks a copy of launchd-jobs.sh, which check has to refuse saying SAYS.
notices() {
	local said
	awk -v guard="$guard" -v guarded="$guarded" "$3" "$jobs" >"$broken"
	if cmp -s "$jobs" "$broken"; then
		echo "error: could not break launchd-jobs.sh: $1" >&2
		exit 1
	fi
	if said=$(check "$broken") || ! grep -F "$2" <<<"$said" >/dev/null; then
		echo "error: this check does not notice: $1" >&2
		exit 1
	fi
}
notices "no guard" "no longer asks" "\$0 != guard"
notices "the guard after the bootout" "no longer asks" "\$0 == guard { next } { print } \$0 == guarded { print guard }"
notices "a second bootout" "exactly once" "{ print } \$0 == guarded { print }"
notices "a bootout of another variable" "may end the update job" "{ print } \$0 == guarded { print \"    launchctl bootout \\\"system/\$job\\\"\" }"
notices "may_unload that always agrees" "says yes for com.seed.update while" "{ print } /^may_unload\(\) [{]\$/ { print \"    return 0\" }"
notices "may_unload that takes a running job" "says yes for com.seed.update-boot while launchd says: running" "{ sub(/state = not running/, \"state = running\"); print }"
echo "macOS package scripts leave the update job alone"

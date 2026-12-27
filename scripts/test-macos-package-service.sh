#!/usr/bin/env bash
#
# An upgrade with the macOS package leaves the service and its update jobs as the
# operator had them; a first install starts them. So do the archive's scripts. Runs
# them all against a stand-in for launchd, on any system.

set -euo pipefail

REPO_ROOT=$(git rev-parse --show-toplevel)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT
export TEST_ROOT

DAEMONS="$TEST_ROOT/Library/LaunchDaemons"
JOBS=(com.seed com.seed.update com.seed.update-boot)

# Copies the scripts with every path of the host moved under TEST_ROOT. One that is
# left would act on this machine, so the test stops before it runs any.
mkdir -p "$TEST_ROOT/bin" "$TEST_ROOT/scripts" "$TEST_ROOT/archive/launchd"
move_paths() {
  local script=$1 copy=$2
  sed -E -e "1!s#(^|[^[:alnum:]_.}*])/(bin|usr|Library|var|etc)/#\\1$TEST_ROOT/\\2/#g" \
    -e 's/[$]EUID/0/' "$script" >"$copy"
  chmod +x "$copy"
  if sed -e 1d -e "s#$TEST_ROOT/##g" "$copy" | grep -v '^ *#' |
    grep -En '(^|[^[:alnum:]_.}*])/(bin|etc|home|Library|private|sbin|tmp|Users|usr|var)/|(^|[^[:alnum:]_])PATH=' >&2; then
    echo "$script would reach this host, so it was not run" >&2
    exit 1
  fi
}
for script in "$REPO_ROOT"/deploy/macos/scripts/* "$REPO_ROOT"/deploy/launchd/launchd-jobs.sh; do
  move_paths "$script" "$TEST_ROOT/scripts/$(basename "$script")"
done
for choice in trust open; do
  move_paths "$REPO_ROOT/deploy/macos/$choice-scripts/postinstall" "$TEST_ROOT/scripts/$choice"
done
for script in "$REPO_ROOT"/deploy/launchd/{install,upgrade,launchd-jobs}.sh; do
  move_paths "$script" "$TEST_ROOT/archive/$(basename "$script")"
done

# launchd as far as the scripts use it: loaded/JOB holds running, idle or failed, and
# disabled/JOB stays when a job goes. A job that takes TEST_ENDING seconds to end is
# listed until then, with those that are left. TEST_REFUSED_ONCE is a job whose first load fails.
cat >"$TEST_ROOT/bin/launchctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="$TEST_ROOT/launchd"
load() {
  if [ -e "$state/disabled/$1" ]; then
    echo "Bootstrap failed: 119: Service is disabled" >&2
    exit 119
  fi
  [ ! -e "$state/loaded/$1" ] || exit 37
  if [ "${TEST_REFUSED_ONCE:-}" = "$1" ] && ! grep -qsx "refused $1" "$state/calls"; then
    echo "refused $1" >>"$state/calls"
    echo "Bootstrap failed: 5: Input/output error" >&2
    exit 5
  fi
  if [ -n "${TEST_NO_START:-}" ]; then
    echo "Bootstrap failed: 5: Input/output error" >&2
    exit 5
  fi
  [ -s "$TEST_ROOT/Library/LaunchDaemons/$1.plist" ] || [ -s "$TEST_ROOT/Library/LaunchAgents/$1.plist" ] || exit 2
  echo running >"$state/loaded/$1"
}
verb=$1
shift
case "$verb" in
  print)
    job=${1#system/}
    if [ ! -e "$state/loaded/$job" ]; then
      echo "Could not find service \"$job\" in domain for system" >&2
      exit 113
    fi
    case "$(cat "$state/loaded/$job")" in
      running) printf '\tstate = running\n\tpid = 42\n\tlast exit code = (never exited)\n' ;;
      idle) printf '\tstate = not running\n\tlast exit code = 0\n' ;;
      unclear) echo 'Could not print the service' >&2 ;;
      failed) printf '\tstate = spawn scheduled\n\tlast exit code = 1\n' ;;
    esac
    ;;
  print-disabled)
    echo 'disabled services = {'
    for job in "$state"/disabled/*; do
      [ ! -e "$job" ] || printf '\t\t"%s" => disabled\n' "$(basename "$job")"
    done
    printf '\t\t"com.example.other" => enabled\n}\n'
    ;;
  bootstrap) load "$(basename "$2" .plist)" ;;
  bootout)
    job=${1##*/}
    echo "bootout $job" >>"$state/calls"
    [ -e "$state/loaded/$job" ] || exit 3
    rm "$state/loaded/$job"
    [ -z "${TEST_ENDING:-}" ] || echo "$TEST_ENDING" >"$state/loaded/$job"
    ;;
  list) ls "$state/loaded" ;;
  enable) rm -f "$state/disabled/${1#system/}" ;;
  disable) touch "$state/disabled/${1#system/}" ;;
  load)
    if [ "$1" = -w ]; then
      shift
      rm -f "$state/disabled/$(basename "$1" .plist)"
    fi
    (load "$(basename "$1" .plist)") || true
    ;;
  unload) rm -f "$state/loaded/$(basename "$1" .plist)" ;;
  *)
    echo "the stand-in for launchctl does not know $verb" >&2
    exit 64
    ;;
esac
EOF
cat >"$TEST_ROOT/bin/pgrep" <<'EOF'
#!/usr/bin/env bash
case "$*" in
  *update*) [ -n "${TEST_UPDATER:-}" ] ;;
  *wifi-helper*) exit 1 ;;
  *) [ "$(cat "$TEST_ROOT/launchd/loaded/com.seed" 2>/dev/null)" = running ] ;;
esac
EOF
printf '#!/usr/bin/env bash\nexit 0\n' >"$TEST_ROOT/bin/true-stub"
cat >"$TEST_ROOT/bin/install" <<'EOF'
#!/usr/bin/env bash
cp "${@: -2:1}" "${@: -1}"
EOF
cat >"$TEST_ROOT/bin/sleep" <<'EOF'
#!/usr/bin/env bash
for job in "$TEST_ROOT"/launchd/loaded/*; do
  left=$(cat "$job" 2>/dev/null) || continue
  case "$left" in
    *[!0-9]*) ;;
    *) if [ "$left" -gt "$1" ]; then echo $((left - $1)) >"$job"; else rm "$job"; fi ;;
  esac
done
EOF
cat >"$TEST_ROOT/bin/ps" <<'EOF'
#!/usr/bin/env bash
echo "  501 /System/Library/CoreServices/loginwindow.app/Contents/MacOS/loginwindow"
EOF
printf '#!/usr/bin/env bash\necho 0\n' >"$TEST_ROOT/bin/id"
printf '#!/usr/bin/env bash\necho Darwin\n' >"$TEST_ROOT/bin/uname"
for command in chown pkill; do cp "$TEST_ROOT/bin/true-stub" "$TEST_ROOT/bin/$command"; done
chmod +x "$TEST_ROOT/bin/"*

# The payload of the package.
unpack() {
  mkdir -p "$DAEMONS" "$TEST_ROOT/usr/local/seed/launchd"
  cp "$TEST_ROOT/bin/true-stub" "$TEST_ROOT/usr/local/seed/seed"
  local job
  for job in "${JOBS[@]}"; do echo plist >"$TEST_ROOT/usr/local/seed/launchd/$job.plist"; done
}
preinstall() {
  PATH="$TEST_ROOT/bin:/usr/bin:/bin" "$TEST_ROOT/scripts/preinstall" >>"$TEST_ROOT/output" 2>&1
}
postinstall() {
  PATH="$TEST_ROOT/bin:/usr/bin:/bin" "$TEST_ROOT/scripts/postinstall" >>"$TEST_ROOT/output" 2>&1
}
install_package() { preinstall && unpack && postinstall; }

empty() {
  rm -rf "${TEST_ROOT:?}"/{launchd,usr,Library,output}
  mkdir -p "$TEST_ROOT/launchd/loaded" "$TEST_ROOT/launchd/disabled" "$TEST_ROOT/usr/bin"
  cp "$TEST_ROOT/bin/true-stub" "$TEST_ROOT/usr/bin/logger"
  cp "$TEST_ROOT/bin/pkill" "$TEST_ROOT/bin/pgrep" "$TEST_ROOT/usr/bin/"
  ln -s /usr/bin/awk /usr/bin/grep /usr/bin/sort "$TEST_ROOT/usr/bin/"
}
# An install that runs, as a computer has it after a restart.
installed() {
  empty
  unpack
  cp "$TEST_ROOT/usr/local/seed/launchd/"* "$DAEMONS/"
  echo running >"$TEST_ROOT/launchd/loaded/com.seed"
  echo idle >"$TEST_ROOT/launchd/loaded/com.seed.update"
  echo idle >"$TEST_ROOT/launchd/loaded/com.seed.update-boot"
}
stop() { rm -f "$TEST_ROOT/launchd/loaded/$1"; }
disable() { touch "$TEST_ROOT/launchd/disabled/$1"; }

failures=0
# expect JOB running|idle|stopped enabled|disabled
expect() {
  local loaded=stopped enabled=enabled
  [ ! -e "$TEST_ROOT/launchd/loaded/$1" ] || loaded=$(cat "$TEST_ROOT/launchd/loaded/$1")
  [ ! -e "$TEST_ROOT/launchd/disabled/$1" ] || enabled=disabled
  if [ "$loaded $enabled" != "$2 $3" ]; then
    echo "FAIL $name: $1 is $loaded and $enabled, want $2 and $3" >&2
    sed 's/^/    /' "$TEST_ROOT/output" >&2
    failures=$((failures + 1))
  fi
}
upgrade() {
  if ! install_package; then
    echo "FAIL $name: a package script failed" >&2
    sed 's/^/    /' "$TEST_ROOT/output" >&2
    failures=$((failures + 1))
  fi
}

name="a first install starts the service and its update job"
empty
upgrade
expect com.seed running enabled
expect com.seed.update running enabled
expect com.seed.update-boot running enabled

name="installing again after a removal is a first install"
empty
for job in "${JOBS[@]}"; do disable "$job"; done
upgrade
expect com.seed running enabled
expect com.seed.update running enabled
expect com.seed.update-boot running enabled

name="a running service runs again"
installed
upgrade
expect com.seed running enabled
expect com.seed.update idle enabled
expect com.seed.update-boot running enabled

name="the job that finishes an update is loaded although it never was"
installed
stop com.seed.update-boot
upgrade
expect com.seed.update-boot running enabled

name="the job that finishes an update is not unloaded while it installs the package"
installed
echo running >"$TEST_ROOT/launchd/loaded/com.seed.update-boot"
TEST_UPDATER=yes upgrade
expect com.seed.update-boot running enabled
! grep -x 'bootout com.seed.update-boot' "$TEST_ROOT/launchd/calls" >/dev/null || {
  echo "FAIL $name" >&2
  failures=$((failures + 1))
}

name="the job that finishes an update is not unloaded if launchd does not say that it is idle"
for state in unclear failed; do
  installed
  echo "$state" >"$TEST_ROOT/launchd/loaded/com.seed.update-boot"
  TEST_UPDATER=yes upgrade
  expect com.seed.update-boot "$state" enabled
done

name="no package script unloads the job that installs an update"
installed
upgrade
! grep -x 'bootout com.seed.update' "$TEST_ROOT/launchd/calls" >/dev/null || {
  echo "FAIL $name" >&2
  failures=$((failures + 1))
}

name="a stopped service stays stopped"
installed
stop com.seed
upgrade
expect com.seed stopped enabled

name="a service that ended on request stays ended"
installed
echo idle >"$TEST_ROOT/launchd/loaded/com.seed"
upgrade
expect com.seed idle enabled

name="a service that keeps failing gets the new version"
installed
echo failed >"$TEST_ROOT/launchd/loaded/com.seed"
upgrade
expect com.seed running enabled

name="a disabled service stays disabled"
installed
stop com.seed
disable com.seed
upgrade
expect com.seed stopped disabled

name="a disabled service that still runs does so again"
installed
disable com.seed
upgrade
expect com.seed running disabled

name="update jobs that were turned off stay off"
installed
for job in com.seed.update com.seed.update-boot; do
  stop "$job"
  disable "$job"
done
upgrade
expect com.seed running enabled
expect com.seed.update stopped disabled
expect com.seed.update-boot stopped disabled

name="an update job that was unloaded stays so"
installed
stop com.seed.update
upgrade
expect com.seed.update stopped enabled

name="an upgrade from a release without update jobs adds them"
installed
stop com.seed.update
stop com.seed.update-boot
rm "$DAEMONS/com.seed.update.plist" "$DAEMONS/com.seed.update-boot.plist"
upgrade
expect com.seed.update running enabled
expect com.seed.update-boot running enabled

# Every updater so far expects the package to start the service. The older ones
# end it, the newer ones unload it.
for left in idle stopped; do
  name="an update from the product starts the service it left $left"
  installed
  echo running >"$TEST_ROOT/launchd/loaded/com.seed.update"
  if [ "$left" = stopped ]; then stop com.seed; else echo "$left" >"$TEST_ROOT/launchd/loaded/com.seed"; fi
  TEST_UPDATER=yes upgrade
  expect com.seed running enabled
  expect com.seed.update running enabled
done

name="an installation that was cut off is finished as the first one began"
installed
preinstall
upgrade
expect com.seed running enabled
installed
stop com.seed
preinstall
upgrade
expect com.seed stopped enabled
empty
preinstall
unpack
upgrade
expect com.seed running enabled
expect com.seed.update running enabled

name="an update from the product keeps a disabled service disabled"
installed
stop com.seed
disable com.seed
TEST_UPDATER=yes upgrade
expect com.seed running disabled

# The choices after the package, with a program that writes down how it is called.
choices() {
  printf '#!/usr/bin/env bash\necho "$*" >>"%s/calls"\n[ -e "%s/certificate" ]\n' \
    "$TEST_ROOT" "$TEST_ROOT" >"$TEST_ROOT/usr/local/seed/seed"
  rm -f "$TEST_ROOT/calls"
  local choice
  for choice in trust open; do
    PATH="$TEST_ROOT/bin:/usr/bin:/bin" "$TEST_ROOT/scripts/$choice" >>"$TEST_ROOT/output" 2>&1 || return 1
  done
}
# expect_choices CALLS HINTS: how the program was called, and how many lines named the
# command for later.
expect_choices() {
  local calls hints
  calls=$(cat "$TEST_ROOT/calls")
  hints=$(grep -c 'run: sudo seed install-ca' "$TEST_ROOT/output" || true)
  if [ "$calls" != "$1" ] || [ "$hints" != "$2" ]; then
    echo "FAIL $name: called '$calls' with $hints hints, want '$1' with $2" >&2
    failures=$((failures + 1))
  fi
}
name="the choices wait for a service that runs"
installed
choices
expect_choices $'install-ca --wait 60s\nsetup link --open --wait 60s' 0
for state in idle stopped; do
  name="the choices do not wait for a service that is $state"
  installed
  if [ "$state" = idle ]; then echo idle >"$TEST_ROOT/launchd/loaded/com.seed"; else stop com.seed; fi
  choices
  expect_choices "install-ca --wait 0s" 1
  touch "$TEST_ROOT/certificate"
  : >"$TEST_ROOT/output"
  choices
  expect_choices "install-ca --wait 0s" 0
  rm "$TEST_ROOT/certificate"
done

name="a service that takes a while to end is started after that"
installed
TEST_ENDING=8 upgrade
expect com.seed running enabled
expect com.seed.update-boot running enabled

name="a boot job that launchd refuses once is loaded by the second try"
installed
TEST_REFUSED_ONCE=com.seed.update-boot upgrade
expect com.seed.update-boot running enabled
if ! grep -qx "refused com.seed.update-boot" "$TEST_ROOT/launchd/calls"; then
  echo "FAIL $name: launchd refused nothing" >&2
  failures=$((failures + 1))
fi
if grep -q "could not load" "$TEST_ROOT/output"; then
  echo "FAIL $name: it warns although the job is loaded" >&2
  failures=$((failures + 1))
fi

name="a service that does not start fails the installation, and the next one starts it"
installed
if TEST_NO_START=yes install_package; then
  echo "FAIL $name: the package scripts did not fail" >&2
  failures=$((failures + 1))
fi
upgrade
expect com.seed running enabled

name="an update that cannot start the service fails, and leaves no note"
installed
stop com.seed
if TEST_UPDATER=yes TEST_NO_START=yes install_package; then
  echo "FAIL $name: the package scripts did not fail" >&2
  failures=$((failures + 1))
fi
[ ! -e "$TEST_ROOT/usr/local/seed/.before-install" ] || {
  echo "FAIL $name" >&2
  failures=$((failures + 1))
}

HELPER=net.mustardseed.seed.wifihelper
for state in enabled disabled; do
  name="the Wi-Fi helper of a user who has it $state"
  installed
  mkdir -p "$TEST_ROOT/Library/Application Support/Seed/Seed Wi-Fi Helper.app"
  echo plist >"$TEST_ROOT/usr/local/seed/launchd/com.seed.wifihelper.plist"
  [ "$state" = enabled ] || disable "$HELPER"
  upgrade
  if [ "$state" = enabled ]; then expect "$HELPER" running enabled; else expect "$HELPER" stopped disabled; fi
done

# The archive's scripts, run by the operator.
archive() {
  mkdir -p "$DAEMONS"
  cp "$TEST_ROOT/bin/true-stub" "$TEST_ROOT/archive/seed"
  echo plist >"$TEST_ROOT/archive/com.seed.plist"
  if ! (cd "$TEST_ROOT/archive" && PATH="$TEST_ROOT/bin:/usr/bin:/bin" "./$1" ./seed) >>"$TEST_ROOT/output" 2>&1; then
    echo "FAIL $name: it failed" >&2
    sed 's/^/    /' "$TEST_ROOT/output" >&2
    failures=$((failures + 1))
  fi
}
name="the archive's install.sh is a first install after a removal"
empty
for job in "${JOBS[@]}"; do disable "$job"; done
archive install.sh
expect com.seed running enabled
UPGRADES=(install.sh upgrade.sh)
for script in "${UPGRADES[@]}"; do
  for state in "running enabled" "stopped enabled" "idle enabled" "stopped disabled" "running disabled"; do
    name="the archive's $script leaves a service that is $state"
    installed
    echo "${state% *}" >"$TEST_ROOT/launchd/loaded/com.seed"
    [ "${state% *}" != stopped ] || stop com.seed
    [ "${state#* }" != disabled ] || disable com.seed
    disable com.seed.update
    stop com.seed.update
    archive "$script"
    expect com.seed "${state% *}" "${state#* }"
    expect com.seed.update stopped disabled
  done
done

name="nothing is left behind"
if compgen -G "$TEST_ROOT/usr/local/seed/.*install*" >/dev/null; then
  echo "FAIL $name" >&2
  failures=$((failures + 1))
fi

[ "$failures" -eq 0 ] || { echo "$failures failed" >&2; exit 1; }
echo "The macOS package leaves the service as it was"

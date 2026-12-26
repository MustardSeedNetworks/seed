#!/usr/bin/env bash
#
# An upgrade with the .deb or the .rpm leaves the service and its update units as the
# operator had them; a first install starts them. Runs the package's own scripts, in the
# order of dpkg and of rpm, against a stand-in for systemd, on any system.

set -euo pipefail

REPO_ROOT=$(git rev-parse --show-toplevel)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "${TEST_ROOT:?}"' EXIT
export TEST_ROOT

SERVICE=seed.service
TIMER=seed-update.timer
TRIGGER=seed-update.path
BOOT=seed-update-boot.timer
ADDRESS=seed-interface-address.socket
CHECK=seed-interface-check.service
UNITS=("$SERVICE" "$TIMER" "$TRIGGER" "$BOOT" seed-interface-approve.socket "$ADDRESS" "$CHECK")
UNIT_DIR="$TEST_ROOT/usr/lib/systemd/system"
PRESET="$REPO_ROOT/deploy/nfpm/80-seed.preset"

# Copies the scripts with every path of the host moved under TEST_ROOT. One that is
# left would act on this machine, so the test stops before it runs any.
mkdir -p "$TEST_ROOT/bin" "$TEST_ROOT/scripts"
for script in "$REPO_ROOT"/deploy/nfpm/*.sh; do
  copy="$TEST_ROOT/scripts/$(basename "$script")"
  sed -E "1!s#(^|[^[:alnum:]_.}*])/(etc|proc|run|usr|var)/#\\1$TEST_ROOT/\\2/#g" "$script" |
    awk '{ print } NR == 1 { print "note-process $$ $PPID" }' >"$copy"
  chmod +x "$copy"
  if sed -e 1d -e "s#$TEST_ROOT/##g" "$copy" | grep -v '^ *#' |
    grep -En '(^|[^[:alnum:]_.}*])/(bin|boot|etc|home|lib|opt|proc|root|run|sbin|srv|sys|tmp|usr|var)/|(^|[^[:alnum:]_])PATH=' >&2; then
    echo "$script would reach this host, so it was not run" >&2
    exit 1
  fi
done

# Each script notes itself in the stand-in for /proc, below the processes of started_by.
cat >"$TEST_ROOT/bin/note-process" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
proc="${TEST_ROOT:?}/proc"
parent=$2
[ -e "$proc/$parent" ] || parent=$(cat "$proc/above")
mkdir -p "$proc/$1"
printf 'Name:\tsh\nPPid:\t%s\n' "$parent" >"$proc/$1/status"
EOF

# systemd as far as the scripts use it. enabled/UNIT holds which unit file its links are
# from, active/UNIT its state, and masked/UNIT says that it is masked. ran/UNIT says that it
# was active since the boot.
cat >"$TEST_ROOT/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="${TEST_ROOT:?}/systemd"
verb=$1
shift
now='' quiet=''
units=()
for word in "$@"; do
  case "$word" in
    --now) now=yes ;;
    --quiet) quiet=yes ;;
    -p) property=yes ;;
    ActiveEnterTimestampMonotonic) [ -n "${property:-}" ] ;;
    --value) ;;
    -*) echo "the stand-in for systemctl does not know $word" >&2; exit 64 ;;
    *) units+=("$word") ;;
  esac
done
say() { [ -n "$quiet" ] || echo "$1"; }
# An image that is being built does not run systemd: it can enable units, not start them.
need_systemd() {
  [ -d "$TEST_ROOT/run/systemd/system" ] || { echo "System has not been booted with systemd" >&2; exit 1; }
}
start() {
  need_systemd
  [ ! -e "$state/masked/$1" ] || { echo "Unit $1 is masked." >&2; exit 1; }
  [ -e "$TEST_ROOT/usr/lib/systemd/system/$1" ] || exit 5
  grep -qsx active "$state/active/$1" || echo "$1" >>"$state/starts"
  # It checks once and ends.
  [ "$1" != seed-interface-check.service ] || return 0
  echo active >"$state/active/$1"
  touch "$state/ran/$1"
}
[ "$verb" != daemon-reload ] || { need_systemd; exit 0; }
for unit in "${units[@]}"; do
  case "$verb" in
    is-enabled)
      if [ -e "$state/masked/$unit" ]; then say masked; exit 1; fi
      if [ -e "$state/enabled/$unit" ]; then say enabled; else say disabled; exit 1; fi
      ;;
    show) if [ -e "$state/ran/$unit" ]; then echo 4692554589; else echo 0; fi ;;
    is-active)
      if [ ! -e "$state/active/$unit" ]; then say inactive; exit 3; fi
      say "$(cat "$state/active/$unit")"
      grep -qx active "$state/active/$unit" || exit 3
      ;;
    enable | reenable)
      [ ! -e "$state/masked/$unit" ] || { echo "Unit $unit is masked." >&2; exit 1; }
      if [ "$verb" = reenable ] || [ ! -e "$state/enabled/$unit" ]; then
        cp "$TEST_ROOT/usr/lib/systemd/system/$unit" "$state/enabled/$unit"
      fi
      [ -z "$now" ] || start "$unit"
      ;;
    disable)
      rm -f "${state:?}/enabled/${unit:?}"
      [ -z "$now" ] || rm -f "${state:?}/active/${unit:?}"
      ;;
    start) start "$unit" ;;
    stop) rm -f "${state:?}/active/${unit:?}" ;;
    restart)
      rm -f "${state:?}/active/${unit:?}"
      start "$unit"
      ;;
    *) echo "the stand-in for systemctl does not know $verb" >&2; exit 64 ;;
  esac
done
# Some versions remove the links and then fail where there is nothing to stop.
[ "$verb$now" != disableyes ] || need_systemd
EOF
printf '#!/usr/bin/env bash\nexit 0\n' >"$TEST_ROOT/bin/true-stub"
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\necho "$*" >>"$TEST_ROOT/systemd/program"\n' >"$TEST_ROOT/bin/seed-stub"
printf '#!/usr/bin/env bash\nexit 1\n' >"$TEST_ROOT/bin/firewall-cmd"
cp "$TEST_ROOT/bin/firewall-cmd" "$TEST_ROOT/bin/ufw"
for command in capsh chown getent groupadd journalctl ldd setcap sleep useradd; do
  cp "$TEST_ROOT/bin/true-stub" "$TEST_ROOT/bin/$command"
done
chmod +x "$TEST_ROOT/bin/"*

# The files of the package; $1 is what its units hold.
unpack() {
  mkdir -p "$UNIT_DIR" "$TEST_ROOT/usr/bin" "$TEST_ROOT/usr/share/seed" "$TEST_ROOT/etc/seed" \
    "$TEST_ROOT/var/lib/seed"
  cp "$TEST_ROOT/bin/seed-stub" "$TEST_ROOT/usr/bin/seed"
  cp "$TEST_ROOT/scripts/"*.sh "$TEST_ROOT/usr/share/seed/"
  local unit
  for unit in "${UNITS[@]}"; do echo "$1" >"$UNIT_DIR/$unit"; done
}
run() {
  local script="$TEST_ROOT/scripts/$1.sh"
  shift
  [ -e "$script" ] || return 0
  PATH="$TEST_ROOT/bin:/usr/bin:/bin" "$script" "$@" >>"$TEST_ROOT/output" 2>&1
}
# started_by NAME...: the processes above the package's scripts, from the first one on.
started_by() {
  local pid=3999 parent=1 name
  rm -rf "${TEST_ROOT:?}/proc"
  for name in "$@"; do
    pid=$((pid + 1))
    mkdir -p "$TEST_ROOT/proc/$pid"
    printf 'Name:\t%s\nPPid:\t%s\n' "$name" "$parent" >"$TEST_ROOT/proc/$pid/status"
    parent=$pid
  done
  echo "$pid" >"$TEST_ROOT/proc/above"
}

# dpkg runs the old package's removal script first, and rpm runs it after the new
# package's postinstall.
deb_first() { run preinstall install && unpack new && run postinstall configure ''; }
deb_again() { run preinstall install 1.0.0 && unpack new && run postinstall configure 1.0.0; }
deb_upgrade() {
  run preremove upgrade 2.0.0 && run preinstall upgrade 1.0.0 && unpack new &&
    run postinstall configure 1.0.0
}
rpm_first() { run preinstall 1 && unpack new && run postinstall 1 && run posttrans; }
rpm_again() { rpm_first; }
rpm_upgrade() {
  run preinstall 2 && unpack new && run postinstall 2 && run preremove 1 && run posttrans
}
deb_remove() { run preremove remove && run postremove remove; }
rpm_remove() { run preremove 0 && run postremove 0; }
# Up to the first releases that leave an upgrade alone, every removal script did this.
rpm_from_an_old_release() {
  run preinstall 2 && unpack new && run postinstall 2 &&
    "$TEST_ROOT/bin/systemctl" disable --now "$SERVICE" && run posttrans
}

empty() {
  rm -rf "${TEST_ROOT:?}"/{etc,output,proc,run,systemd,usr,var}
  mkdir -p "$TEST_ROOT/run/systemd/system" "$TEST_ROOT/systemd/"{active,enabled,masked,ran}
  started_by bash sudo dpkg
}
# An install that runs, from a release with other units.
installed() {
  empty
  unpack old
  local unit
  for unit in "${UNITS[@]}"; do
    echo old >"$TEST_ROOT/systemd/enabled/$unit"
    echo active >"$TEST_ROOT/systemd/active/$unit"
    touch "$TEST_ROOT/systemd/ran/$unit"
  done
  state "$CHECK" inactive
}
state() {
  rm -f "${TEST_ROOT:?}/systemd/active/${1:?}"
  [ "$2" = inactive ] || echo "$2" >"$TEST_ROOT/systemd/active/$1"
}
disable() { rm -f "${TEST_ROOT:?}/systemd/enabled/${1:?}"; }
mask() { touch "$TEST_ROOT/systemd/masked/$1"; }

failures=0
fail() {
  echo "FAIL $name: $1" >&2
  sed 's/^/    /' "$TEST_ROOT/output" >&2
  failures=$((failures + 1))
}
# expect UNIT old|new|disabled active|inactive|failed: whose links the unit has, if any.
expect() {
  local enabled=disabled active=inactive
  [ ! -e "$TEST_ROOT/systemd/enabled/$1" ] || enabled=$(cat "$TEST_ROOT/systemd/enabled/$1")
  [ ! -e "$TEST_ROOT/systemd/active/$1" ] || active=$(cat "$TEST_ROOT/systemd/active/$1")
  [ "$enabled $active" = "$2 $3" ] || fail "$1 is $enabled and $active, want $2 and $3"
}
# expect_starts TIMES [UNIT]
expect_starts() {
  local unit=${2:-$SERVICE} starts
  starts=$(grep -csx "$unit" "$TEST_ROOT/systemd/starts" || true)
  [ "${starts:-0}" = "$1" ] || fail "$unit was started ${starts:-0} times, want $1"
}
do_it() { "$1" || fail "a package script failed"; }

for way in deb rpm; do
  name="$way: a first install starts the service and its update units"
  empty
  do_it "${way}_first"
  expect "$SERVICE" new active
  expect "$TIMER" new active
  expect "$TRIGGER" new inactive
  expect "$BOOT" new active
  expect "$ADDRESS" new active
  expect "$CHECK" new inactive
  expect_starts 1 "$CHECK"

  name="$way: installing again after a removal is a first install"
  empty
  do_it "${way}_again"
  expect "$SERVICE" new active
  expect "$TIMER" new active

  name="$way: a running service runs the new version"
  installed
  do_it "${way}_upgrade"
  expect "$SERVICE" old active
  expect_starts 1
  expect "$TIMER" old active
  expect "$TRIGGER" new active
  expect "$ADDRESS" old active
  expect_starts 0 "$ADDRESS"
  expect "$CHECK" old inactive
  expect_starts 0 "$CHECK"

  name="$way: a stopped address helper stays stopped"
  installed
  state "$ADDRESS" inactive
  do_it "${way}_upgrade"
  expect "$ADDRESS" old inactive

  name="$way: the job that finishes an update goes by its new file"
  installed
  do_it "${way}_upgrade"
  expect "$BOOT" old active
  expect_starts 1 "$BOOT"

  name="$way: so it does while the service is stopped"
  installed
  state "$SERVICE" inactive
  do_it "${way}_upgrade"
  expect_starts 1 "$BOOT"

  name="$way: a timer that was only stopped stays stopped"
  installed
  state "$BOOT" inactive
  do_it "${way}_upgrade"
  expect "$BOOT" old inactive

  name="$way: a timer that was never started since the boot is started"
  installed
  state "$BOOT" inactive
  rm "$TEST_ROOT/systemd/ran/$BOOT"
  do_it "${way}_upgrade"
  expect "$BOOT" old active

  name="$way: the preset names what a first install enables, and nothing else"
  empty
  do_it "${way}_first"
  diff <(ls "$TEST_ROOT/systemd/enabled") <(grep -v '^#' "$PRESET" | sed 's/^enable //' | LC_ALL=C sort) >>"$TEST_ROOT/output" ||
    fail "$PRESET differs"

  name="$way: an image that is being built has the units enabled and nothing started"
  empty
  rm -r "$TEST_ROOT/run/systemd"
  do_it "${way}_first"
  for unit in "${UNITS[@]}"; do expect "$unit" new inactive; done
  grep -q "It starts at the next boot" "$TEST_ROOT/output" || fail "it does not say when Seed starts"
  ! grep -E "not been booted|not running\. The end|NOT RUNNING" "$TEST_ROOT/output" >/dev/null ||
    fail "it reports a failure"

  for off in disable mask; do
    name="$way: an upgrade in an image leaves a service and a timer alone after $off"
    installed
    rm -r "$TEST_ROOT/run/systemd"
    for unit in "${UNITS[@]}"; do state "$unit" inactive; done
    for unit in "$SERVICE" "$TIMER"; do
      disable "$unit"
      "$off" "$unit"
    done
    do_it "${way}_upgrade"
    expect "$SERVICE" disabled inactive
    expect "$TIMER" disabled inactive
    expect "$BOOT" old inactive
    ! grep "It starts at the next boot" "$TEST_ROOT/output" >/dev/null || fail "it promises a start"
  done

  name="$way: removing the package from an image disables the units, without an error"
  : >"$TEST_ROOT/output"
  "${way}_remove" || fail "the removal failed"
  ! grep -iE "booted|error|warning" "$TEST_ROOT/output" >/dev/null || fail "the removal speaks of an error"
  for unit in "${UNITS[@]}"; do expect "$unit" disabled inactive; done

  name="$way: a first install leaves a timer that is masked alone, without a word"
  empty
  touch "$TEST_ROOT/systemd/masked/$BOOT"
  do_it "${way}_first"
  expect "$BOOT" disabled inactive
  expect_starts 0 "$BOOT"
  ! grep -F "$BOOT" "$TEST_ROOT/output" >/dev/null || fail "the install speaks of the timer"

  name="$way: a stopped service stays stopped"
  installed
  state "$SERVICE" inactive
  do_it "${way}_upgrade"
  expect "$SERVICE" old inactive
  expect_starts 0
  grep -q "was stopped before" "$TEST_ROOT/output" || fail "it does not say why the service was not started"

  # The updater stops the service first and starts it again after the package.
  for above in "seed env dpkg" "sudo seed dpkg"; do
    name="$way: an update by the product ($above) says nothing about a stopped service"
    installed
    # shellcheck disable=SC2086
    started_by $above
    state "$SERVICE" inactive
    do_it "${way}_upgrade"
    expect "$SERVICE" old inactive
    ! grep "was stopped before" "$TEST_ROOT/output" || fail "it speaks of the service that the updater stopped"
  done

  name="$way: a service that failed gets the new version"
  installed
  state "$SERVICE" failed
  do_it "${way}_upgrade"
  expect "$SERVICE" old active

  name="$way: a disabled service stays disabled"
  installed
  state "$SERVICE" inactive
  disable "$SERVICE"
  do_it "${way}_upgrade"
  expect "$SERVICE" disabled inactive

  name="$way: a disabled service that still runs does so again"
  installed
  disable "$SERVICE"
  do_it "${way}_upgrade"
  expect "$SERVICE" disabled active
  expect_starts 1

  name="$way: a masked service stays masked"
  installed
  disable "$SERVICE"
  mask "$SERVICE"
  state "$SERVICE" inactive
  do_it "${way}_upgrade"
  expect "$SERVICE" disabled inactive
  [ -e "$TEST_ROOT/systemd/masked/$SERVICE" ] || fail "it is not masked any more"

  name="$way: a masked service that still runs is left alone"
  installed
  disable "$SERVICE"
  mask "$SERVICE"
  do_it "${way}_upgrade"
  expect "$SERVICE" disabled active
  expect_starts 0

  name="$way: update units that were turned off stay off"
  installed
  for unit in "${UNITS[@]:1}"; do
    state "$unit" inactive
    disable "$unit"
  done
  do_it "${way}_upgrade"
  expect "$SERVICE" old active
  for unit in "${UNITS[@]:1}"; do expect "$unit" disabled inactive; done

  name="$way: masked update units stay masked"
  installed
  for unit in "${UNITS[@]:1}"; do
    state "$unit" inactive
    disable "$unit"
    mask "$unit"
  done
  do_it "${way}_upgrade"
  expect "$SERVICE" old active
  for unit in "${UNITS[@]:1}"; do expect "$unit" disabled inactive; done

  name="$way: an upgrade from a release without update units adds them"
  installed
  for unit in "$TIMER" "$TRIGGER" "$BOOT"; do
    state "$unit" inactive
    disable "$unit"
    rm "${UNIT_DIR:?}/${unit:?}"
  done
  do_it "${way}_upgrade"
  expect "$TIMER" new active
  expect "$TRIGGER" new inactive
  expect "$BOOT" new active

  name="$way: an upgrade from a release without the address helper starts it"
  installed
  for unit in "$ADDRESS" "$CHECK"; do
    state "$unit" inactive
    disable "$unit"
    rm "${UNIT_DIR:?}/${unit:?}"
  done
  do_it "${way}_upgrade"
  expect "$ADDRESS" new active
  expect "$CHECK" new inactive
  expect_starts 1 "$CHECK"

  # Going back to such a release leaves systemd's links, and the socket until a restart.
  name="$way: the upgrade after going back to a release without the address helper"
  installed
  rm "${UNIT_DIR:?}/$ADDRESS" "${UNIT_DIR:?}/$CHECK"
  do_it "${way}_upgrade"
  expect "$ADDRESS" old active
  expect_starts 1 "$CHECK"

  name="$way: a removal takes back the addresses and leaves no unit on"
  installed
  mkdir "$TEST_ROOT/run/seed-interface"
  touch "$TEST_ROOT/run/seed-interface/"{lock,eth0.system}
  for unit in seed-interface-check.path seed-interface-check.timer; do state "$unit" active; done
  do_it "${way}_remove"
  grep -qx "interface reset --all" "$TEST_ROOT/systemd/program" || fail "the addresses were not taken back"
  for unit in "${UNITS[@]}" seed-interface-check.path seed-interface-check.timer; do
    expect "$unit" disabled inactive
  done
  [ ! -e "$TEST_ROOT/run/seed-interface" ] || fail "the helper's folder is left"

  name="$way: a removal keeps the notes of an interface that is not as it was before"
  installed
  mkdir "$TEST_ROOT/run/seed-interface"
  touch "$TEST_ROOT/run/seed-interface/"{lock,eth0.back,eth1.system}
  do_it "${way}_remove"
  [ "$(ls "$TEST_ROOT/run/seed-interface")" = $'eth0.back\neth1.system\nlock' ] || fail "a note is gone"

  name="$way: a removal follows no link"
  installed
  mkdir "$TEST_ROOT/elsewhere"
  touch "$TEST_ROOT/elsewhere/lock"
  ln -s "$TEST_ROOT/elsewhere" "$TEST_ROOT/run/seed-interface"
  do_it "${way}_remove"
  [ -e "$TEST_ROOT/elsewhere/lock" ] || fail "a file behind the link is gone"
  rm -rf "${TEST_ROOT:?}/elsewhere"

  name="$way: an upgrade leaves the helper's folder and does not stop its socket"
  installed
  mkdir "$TEST_ROOT/run/seed-interface"
  touch "$TEST_ROOT/run/seed-interface/"{lock,eth0.back}
  do_it "${way}_upgrade"
  [ -e "$TEST_ROOT/run/seed-interface/eth0.back" ] || fail "the note of a trial is gone"
  expect_starts 0 "$ADDRESS"

  name="$way: an upgrade that was cut off is finished as the first one began"
  installed
  if [ "$way" = deb ]; then run preinstall upgrade 1.0.0; else run preinstall 2; fi
  state "$SERVICE" inactive
  disable "$SERVICE"
  do_it "${way}_upgrade"
  expect "$SERVICE" new active

  name="$way: nothing is left behind"
  installed
  do_it "${way}_upgrade"
  [ -z "$(find "$TEST_ROOT/run" -type f)" ] || fail "$(find "$TEST_ROOT/run" -type f)"
done

name="deb: a failed upgrade that dpkg took back leaves no note"
installed
{ run preinstall upgrade 1.0.0 && run postremove abort-upgrade 1.0.0; } || fail "a package script failed"
state "$SERVICE" inactive
do_it deb_upgrade
expect "$SERVICE" old inactive

name="deb: an upgrade that is finished after a restart goes by how the units are"
installed
state "$SERVICE" inactive
disable "$SERVICE"
unpack new
run postinstall configure 1.0.0 || fail "a package script failed"
expect "$SERVICE" disabled inactive

name="rpm: the removal script of an old release does not undo the upgrade"
installed
do_it rpm_from_an_old_release
expect "$SERVICE" new active
installed
state "$SERVICE" inactive
do_it rpm_from_an_old_release
expect "$SERVICE" new inactive

[ "$failures" -eq 0 ] || { echo "$failures failed" >&2; exit 1; }
echo "The Linux packages leave the service as it was"

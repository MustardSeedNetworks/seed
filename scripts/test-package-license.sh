#!/bin/sh
#
# What the installed .deb does to a license: a license stays in force and a removed
# trial stays used through an update and a removal, a license that cannot be removed
# holds up neither the service nor a removal, and only a purge deletes the record.
# Needs sudo, systemd, apt, jq, what build-license-test.sh builds, and a host that
# has no Seed: it purges the package afterwards.
set -eu

repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
built=$repo_dir/dist/license-test
config=/etc/seed

if [ -e /usr/bin/seed ] || [ -e "$config" ] || [ -e /var/lib/seed ]; then
  printf '%s\n' 'Seed is or was installed here; run this on a host without it' >&2
  exit 2
fi

run_dir=$(mktemp -d "${TMPDIR:-/tmp}/seed-license.XXXXXX")

cleanup() {
  exit_status=$?
  trap - EXIT HUP INT TERM
  if [ "$exit_status" -ne 0 ]; then
    sudo journalctl -u seed --no-pager -n 40 >&2 || true
  fi
  apt purge -y -q seed >/dev/null 2>&1 || true
  sudo rm -rf "$run_dir"
  exit "$exit_status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

fail() {
  printf '%s\n' "$*" >&2
  exit 1
}

# The seed account owns the license.
license() {
  sudo -u seed seed license "$@"
}

apt() {
  sudo env DEBIAN_FRONTEND=noninteractive apt-get "$@"
}

package() {
  apt "$@" -y -q >"$run_dir/apt.log" 2>&1 || {
    cat "$run_dir/apt.log" >&2
    fail "apt-get $* failed"
  }
}

wait_ready() {
  attempt=0
  until curl -skf https://127.0.0.1:8443/health/ready >/dev/null 2>&1; do
    [ "$attempt" -lt 120 ] || fail "$1: the service is not ready after a minute"
    attempt=$((attempt + 1))
    sleep 0.5
  done
}

# What the running service says, to the administrator.
service_license() {
  token=$(curl -skf -H 'Content-Type: application/json' -d @"$run_dir/signin.json" \
    https://127.0.0.1:8443/api/v1/auth/login | jq -er .token) || fail "$1: the sign-in failed"
  printf 'header = "Authorization: Bearer %s"\n' "$token" |
    curl -skf -K - https://127.0.0.1:8443/api/v1/license >"$run_dir/license.json" ||
    fail "$1: the service does not answer"
}

license_in_force() {
  service_license "$1"
  jq -e '.activated and .tier == "Pro" and (.isTrialMode | not)' "$run_dir/license.json" >/dev/null ||
    fail "$1: the service does not use the license: $(cat "$run_dir/license.json")"
  printf 'ok: %s: the service uses the license\n' "$1"
}

trial_is_used() {
  if license trial >"$run_dir/trial.log" 2>&1; then
    fail "$1: a new trial started"
  fi
  grep -q 'already had a license or a trial' "$run_dir/trial.log" || {
    cat "$run_dir/trial.log" >&2
    fail "$1: the trial is refused for another reason"
  }
  printf 'ok: %s: no second trial\n' "$1"
}

cd "$repo_dir"
./scripts/build-test-package.sh "$built/seed" 0.0.1 "$run_dir/older.deb"
./scripts/build-test-package.sh "$built/seed" 0.0.2 "$run_dir/newer.deb"
./scripts/build-test-package.sh "$built/seed" 0.0.3 "$run_dir/newest.deb"

package install "$run_dir/older.deb"
wait_ready 'new'
sudo systemctl stop seed
code=/var/lib/seed/setup/setup-code
sudo test -f "$code" || fail 'the service left no setup code; its removal would prove nothing'
(umask 077 && sudo seed setup --generate-password --updates off --json |
  jq '{username, password}' >"$run_dir/signin.json")
sudo test ! -e "$code" || fail 'seed setup left the setup code'
printf '%s\n' 'ok: seed setup removed the setup code'
license activate --key "$(cat "$built/key")" >/dev/null || fail 'the license is refused'
sudo systemctl start seed
wait_ready 'installed'
license_in_force 'installed'
package install "$run_dir/newer.deb"
[ "$(dpkg-query -W -f '${Version}' seed)" = 0.0.2 ] || fail 'the package was not updated'
wait_ready 'updated'
license_in_force 'updated'
package remove seed
package install "$run_dir/newer.deb"
wait_ready 'installed again'
license_in_force 'removed and installed again'
license deactivate >/dev/null
trial_is_used 'license removed'
package purge seed

package install "$run_dir/newer.deb"
wait_ready 'installed'
license trial >/dev/null
license deactivate >/dev/null
trial_is_used 'trial removed'

package install "$run_dir/newest.deb"
[ "$(dpkg-query -W -f '${Version}' seed)" = 0.0.3 ] || fail 'the package was not updated'
wait_ready 'updated'
trial_is_used 'updated'

package remove seed
[ ! -e /usr/bin/seed ] || fail 'the package was not removed'
package install "$run_dir/newest.deb"
wait_ready 'installed again'
trial_is_used 'removed and installed again'

# A directory where the license was: no record can replace it.
sudo systemctl stop seed
sudo rm -f "$config/.license"
sudo install -d -m 0700 -o seed -g seed "$config/.license"
since=$(date '+%Y-%m-%d %H:%M:%S')
sudo systemctl start seed
wait_ready 'damaged license'
if license deactivate >/dev/null 2>&1; then
  fail 'the damaged license was removed; the rest would prove nothing'
fi
sudo journalctl -u seed --no-pager -o cat --since "$since" |
  grep 'the stored license is not in use' | grep -qi warn || fail 'the start does not warn'
sudo seed support-bundle -o "$run_dir/bundle.tar.gz" >/dev/null || fail 'no support bundle'
sudo tar -xzOf "$run_dir/bundle.tar.gz" | grep -q 'the stored license is not in use' ||
  fail 'the support bundle does not have the warning'
printf '%s\n' 'ok: damaged license: the service is ready and warns'

package remove seed
[ ! -e /usr/bin/seed ] || fail 'a license that cannot be removed held up the removal'
sudo test -d "$config/.license" || fail 'the removal touched the settings'
package purge seed
[ ! -e "$config" ] || fail 'the purge left the settings'
printf '%s\n' 'ok: damaged license: removed and purged all the same'

package install "$run_dir/newest.deb"
license trial >/dev/null || fail 'the purge left the record of the trial'
license deactivate >/dev/null
package purge seed
[ ! -e "$config" ] || fail 'the purge left the record'
printf '%s\n' 'ok: a purge deletes the record'

#!/bin/bash
# sudo mac.sh PRODUCT PORT OLD RELEASES : how the packages leave launchd's jobs. For a throwaway Mac only.
set -u
p=$1 port=$2 old=$3 rel=$4 s=com.$1 ran=0 bad=0
trust=$s.trust; [ "$p" != niac ] || trust="trust-cert"
dir=/usr/local/$p; wd=(); [ "$p" != seed ] || wd=(--workdir "$dir")
ok() { # WHAT GOT WANT
    ran=$((ran + 1)); if [ "$2" = "$3" ]; then echo "PASS $1: $2"; else bad=$((bad + 1)); echo "FAIL $1: got '$2', want '$3'"; tail -25 /tmp/last 2>/dev/null; launchctl print "system/$s" 2>&1 | head -30; fi
}
loaded() { launchctl print "system/$1" >/dev/null 2>&1 && echo loaded || echo gone; }
off() { launchctl print-disabled system | grep -E "\"$1\" => (disabled|true)" >/dev/null && echo disabled || echo enabled; }
runs() { # the version that answers within a minute, or none
    local v _; for _ in $(seq "${1:-60}"); do v=$(curl -sk --max-time 3 "https://127.0.0.1:$port/__version" | sed -nE 's/.*"version":[ ]*"v?([^"]*)".*/\1/p'); [ -z "$v" ] || { echo "$v"; return; }; sleep 1; done; echo none
}
now() { echo "$(runs "${1:-60}") $(loaded "$s") $(off "$s")"; }
# Without the choice to trust the certificate: that waits for somebody at the screen.
cat >/tmp/choices.plist <<X
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><array><dict><key>choiceIdentifier</key><string>$trust</string><key>choiceAttribute</key><string>selected</string><key>attributeSetting</key><integer>0</integer></dict></array></plist>
X
put() { installer -pkg "$rel/v$1/$p-$1-darwin-arm64.pkg" -applyChoiceChangesXML /tmp/choices.plist -target / >/tmp/last 2>&1; echo $?; }
fresh() { # a Mac that never had it, then the version before
    echo "== $1"
    [ ! -x "$dir/uninstall.sh" ] || "$dir/uninstall.sh" --purge >/tmp/last 2>&1 || cat /tmp/last
    for j in "$s" "$s.update" "$s.update-boot"; do launchctl enable "system/$j"; done
    ok "$1, $old installs" "$(put "$old")" 0; ok "$1, before" "$(now)" "$old loaded enabled"
}
stop() { launchctl bootout "system/$s"; for _ in $(seq 40); do [ "$(loaded "$s")" = loaded ] || return; sleep 1; done; }

c="running"; fresh "$c"
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now)" "99.0.0 loaded enabled"; ok "$c, update job" "$(loaded "$s.update") $(off "$s.update")" "loaded enabled"

c="stopped"; fresh "$c"; stop
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now 8)" "none gone enabled"
launchctl bootstrap system "/Library/LaunchDaemons/$s.plist"; ok "$c, started by hand" "$(now)" "99.0.0 loaded enabled"

c="disabled and stopped"; fresh "$c"; launchctl disable "system/$s"; stop
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now 8)" "none gone disabled"
said=$(launchctl bootstrap system "/Library/LaunchDaemons/$s.plist" 2>&1); code=$?; echo "$said"; echo "launchctl ended with $code"; ok "$c, started by hand" "$([ "$code" = 0 ] || echo refused) $(now 8)" "refused none gone disabled"
grep -F "launchctl enable system/$s" /var/log/install.log | tail -1

c="disabled but running"; fresh "$c"; launchctl disable "system/$s"
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now)" "99.0.0 loaded disabled"

c="update job disabled"; fresh "$c"; launchctl disable "system/$s.update"; launchctl bootout "system/$s.update"
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now)" "99.0.0 loaded enabled"; ok "$c, update job" "$(loaded "$s.update") $(off "$s.update")" "gone disabled"

c="removed and installed again"; launchctl disable "system/$s"; echo "== $c"
"$dir/uninstall.sh" >/tmp/last 2>&1; ok "$c, removed" "$? $(now 5)" "0 none gone disabled"
ok "$c, installs" "$(put 99.0.0)" 0; ok "$c, after" "$(now)" "99.0.0 loaded enabled"; ok "$c, update job" "$(loaded "$s.update") $(off "$s.update")" "loaded enabled"

# A folder as the source offers the newest version in it, so the last one is put there only when it is due.
later=$(mktemp -d); mv "$rel/v99.0.1" "$later/"
update() { # VERSION: the exit code, and the version it says it installed
    rm -rf "$rel/v99.0.1"; [ "$1" != 99.0.1 ] || cp -R "$later/v99.0.1" "$rel/"
    "$dir/$p" update --source "$rel" ${wd[@]+"${wd[@]}"} >/tmp/last 2>&1; echo "$? $(sed -nE 's/^Updated to ([0-9.]+)\.$/\1/p' /tmp/last)"
}
c="update by the product, running"; fresh "$c"
ok "$c, updates" "$(update 99.0.0)" "0 99.0.0"; ok "$c, after" "$(now)" "99.0.0 loaded enabled"; ok "$c, update job" "$(loaded "$s.update") $(off "$s.update")" "loaded enabled"
ok "$c, again" "$(update 99.0.1)" "0 99.0.1"; ok "$c, after the next" "$(now)" "99.0.1 loaded enabled"

c="update by the product, stopped, from the version before"; fresh "$c"; stop
ok "$c, updates" "$(update 99.0.0)" "0 99.0.0"; ok "$c, starts once" "$(now)" "99.0.0 loaded enabled"
# The new updater: a scheduled run leaves a stopped service alone, a disabled one is
# refused, and an update that somebody asks for starts a stopped one.
has() { "$dir/$p" version 2>/dev/null | grep -o '99\.0\.[01]' | head -1; }
c="scheduled update, stopped, from the new version"; echo "== $c"; stop
(cd "$dir" && HOME=$dir "./$p" setup --generate-password >/dev/null 2>/tmp/last) || { echo "setup failed"; grep -vi password /tmp/last | tail -3; }
"$dir/$p" update --mode automatic --source "$rel" ${wd[@]+"${wd[@]}"} >/tmp/last 2>&1 || tail -3 /tmp/last
cp -R "$later/v99.0.1" "$rel/"
(cd "$dir" && "./$p" update --scheduled ${wd[@]+"${wd[@]}"}) >/tmp/last 2>&1; code=$?
ok "$c, leaves it" "$code $(grep -o 'reason=service_stopped' /tmp/last | head -1)" "0 reason=service_stopped"; ok "$c, after" "$(now 8) $(has)" "none gone enabled 99.0.0"
c="update on request, disabled, from the new version"; echo "== $c"; launchctl disable "system/$s"
"$dir/$p" update --source "$rel" ${wd[@]+"${wd[@]}"} >/tmp/last 2>&1; code=$?; grep -i 'disabled' /tmp/last | tail -1
ok "$c, is refused" "$([ "$code" = 0 ] || echo refused) $(grep -o 'the service is disabled' /tmp/last | head -1)" "refused the service is disabled"; ok "$c, after" "$(now 8) $(has)" "none gone disabled 99.0.0"
launchctl enable "system/$s"
c="update on request, stopped, from the new version"; echo "== $c"
ok "$c, updates" "$(update 99.0.1)" "0 99.0.1"; ok "$c, starts it" "$(now)" "99.0.1 loaded enabled"
c="update by the product, disabled and stopped, from the version before"; fresh "$c"; launchctl disable "system/$s"; stop
echo "exit $(update 99.0.0), then $(now 20)"; tail -5 /tmp/last
echo "DONE: $ran ran, $bad failed"; [ "$bad" = 0 ]

#!/bin/bash
# usage: proof-mac.sh <product> <released pkg> <new pkg>   on a macOS runner, as an administrator with sudo
set -u; P=$1 OLD=$2 NEW=$3; R=/usr/local/$P; L=com.$P; PL=/Library/LaunchDaemons/$L.plist; Y=/Users/Shared/own; PB=/usr/libexec/PlistBuddy; bad=0
case $P in stem) PORT=8444 D=$R;; seed) PORT=8443 D=$R;; niac) PORT=8445 D=$R/.niac;; esac
ver(){ curl -sk --max-time 5 https://127.0.0.1:$PORT/__version | grep -o '"version":"[^"]*"'; }
up(){ for _ in $(seq 60); do ver >/dev/null && break; sleep 1; done; echo "  answers $(ver)"; sudo launchctl print system/$L 2>/dev/null | grep -E '^	(state|runs|last exit code|working directory)' ; }
want(){ if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; bad=1; fi; }
stop(){ sudo launchctl bootout system/$L; for _ in $(seq 30); do sudo launchctl print system/$L >/dev/null 2>&1 || break; sleep 1; done; }
start(){ sudo launchctl bootstrap system $PL; }
move(){ case $P in
 stem) sudo $PB -c "Add :EnvironmentVariables:STEM_DATA_DIR string $Y" $PL;;
 seed) sudo $PB -c "Set :WorkingDirectory $Y" $PL;;
 niac) sudo $PB -c "Add :EnvironmentVariables:NIAC_LIBRARY_ROOT string $Y/library" $PL;; esac; }
sums(){ (cd "$1" && sudo find . -type f ! -name '*.log' ! -name '*.lock' -exec shasum {} + | sort -k2); }
isset(){ sudo $P setup link --wait 20s >/dev/null 2>&1; echo "  setup link exit $? (3 = already set up)"; }

echo "## the released version, with a directory of its own"
sudo installer -pkg "$OLD" -target / | tail -1; up; stop
(cd $R && sudo $P setup --updates off --generate-password >/dev/null 2>s.log) || { sudo cat $R/s.log s.log 2>/dev/null; }
sudo mkdir -p $Y; sudo chown root:wheel $Y; sudo chmod 700 $Y
case $P in
 stem|seed) for x in $(sudo ls $R); do case $x in "$P"|launchd|logs|*.app) ;; *) sudo cp -Rp $R/$x $Y/; esac; done
  [ $P = seed ] && sudo mkdir -p $Y/logs
  for x in auth data certs; do sudo rm -rf $R/$x; done;;
 niac) sudo cp -Rp $D/. $Y/; sudo mkdir -p $Y/library/networks; echo mine | sudo tee $Y/library/networks/mine.yaml >/dev/null; sudo rm -rf $D;; esac
move; start; up; isset; stop; sudo ls -A $Y; sums $Y > before; start; up; stop; sums $Y > before
echo "## this version's package"
sudo installer -pkg "$NEW" -target / | tail -1; up
want "the package wrote its own launchd file" "! sudo grep -q $Y $PL"
sums $Y | diff before - && echo "ok    nothing in the directory changed" || bad=1
isset
echo "## the setting made again"
stop; sudo cp $PL own.plist; move; start; sleep 25
sudo launchctl print system/$L | grep -E '^	(state|runs|last exit code)'
want "it stays down" '! ver >/dev/null'
want "launchd did not start it again" 'sudo launchctl print system/'$L' | grep -q "runs = 1$"'
want "the log says why" "sudo grep -q 'directory of its own' $R/logs/$P.error.log"
sudo grep 'directory of its own' $R/logs/$P.error.log | tail -1
sums $Y | diff before - && echo "ok    nothing in the directory changed" || bad=1
echo "## the steps of the note"
sudo launchctl bootout system/$L
sudo cp own.plist $PL
case $P in
 stem) sudo STEM_DATA_DIR=$Y stem backup -o stem-data.tar.gz && sudo stem restore stem-data.tar.gz || bad=1;;
 seed) sudo seed backup --workdir $Y -o seed-data.tar.gz && yes | sudo seed restore seed-data.tar.gz || bad=1;;
 niac) sudo cp -an $D/. $Y/; sudo mv $D $D.before; sudo cp -Rp $Y $D || bad=1;; esac
sudo launchctl bootstrap system $PL; up
want "it runs" 'ver >/dev/null'
sudo $P setup link --wait 20s >/dev/null 2>&1; rc=$?; want "the account came along (setup link exit $rc)" "[ $rc = 3 ]"
[ $P != niac ] || want "the library came along" "sudo grep -q mine $D/library/networks/mine.yaml"
sudo tail -5 $R/logs/$P.error.log | cut -c1-400
exit $bad

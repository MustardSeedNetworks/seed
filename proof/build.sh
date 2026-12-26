#!/bin/bash
# build.sh PRODUCT OLD : three packages in ~/releases, the released sources and this branch twice.
set -euo pipefail
p=$1 old=$2 here=$PWD out=$HOME/releases
export SEED_SKIP_WIFI_HELPER=1
put() { # FOLDER VERSION: that release, as an updater's source has it
    local d=$out/v$2; mkdir -p "$d"
    cp "$1/dist/$p-$2-darwin-arm64.pkg" "$d/"
    for f in "$p-$2-darwin-arm64.pkg.cosign.bundle" checksums.txt checksums.txt.cosign.bundle "$p-provenance.intoto.jsonl"; do echo test >"$d/$f"; done
}
git worktree add -q ../old "v$old"
( cd ../old; bash "$here/proof/unsigned.sh"; make build VERSION="v$old"; deploy/macos/build-pkg.sh "./$p" "$old" >/dev/null ); put ../old "$old"
bash proof/unsigned.sh
go=build-backend; [ "$p" != stem ] || go=go
make build VERSION=v99.0.0; deploy/macos/build-pkg.sh "./$p" 99.0.0 >/dev/null; put . 99.0.0
make "$go" VERSION=v99.0.1; deploy/macos/build-pkg.sh "./$p" 99.0.1 >/dev/null; put . 99.0.1
find "$out" -name '*.pkg'

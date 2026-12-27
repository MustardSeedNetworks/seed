#!/bin/sh
#
# Build dist/license-test/seed, which test-package-license.sh installs, and
# dist/license-test/key, a Pro license that only this build accepts. The production
# key cannot sign one for a test.
set -eu

cd "$(dirname "$0")/.."
dir=$PWD/dist/license-test
mkdir -p "$dir"
go run ./internal/license/licensetest/testbuild
go build -overlay="$dir/overlay.json" -trimpath -buildvcs=false -o "$dir/seed" ./cmd/seed

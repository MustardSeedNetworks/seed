#!/usr/bin/env bash
#
# Build the iperf3 that Seed ships, for the computer this runs on, and put its license
# beside it as OUTPUT.LICENSE:
#   scripts/build-iperf3.sh OUTPUT
#
# internal/diagnostics/iperf/shipped.env names the version and the checksum of its source.
# The program needs the system's C library alone. Needs a C compiler and make.
set -euo pipefail

if [ $# -ne 1 ]; then
  echo "usage: $0 OUTPUT" >&2
  exit 2
fi
mkdir -p "$(dirname "$1")"
output=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
# shellcheck source=internal/diagnostics/iperf/shipped.env
. "$(dirname "$0")/../internal/diagnostics/iperf/shipped.env"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

curl -fsSL --retry 3 -o iperf3.tar.gz \
  "https://github.com/esnet/iperf/releases/download/${IPERF3_VERSION}/iperf-${IPERF3_VERSION}.tar.gz"
if [ "$(uname)" = Darwin ]; then
  # A function that is newer than the oldest macOS Seed runs on stops the build.
  export MACOSX_DEPLOYMENT_TARGET=12.0 CFLAGS="-O2 -Werror=unguarded-availability-new"
  echo "${IPERF3_SHA256}  iperf3.tar.gz" | shasum -a 256 -c -
else
  echo "${IPERF3_SHA256}  iperf3.tar.gz" | sha256sum -c -
fi
tar -xzf iperf3.tar.gz
cd "iperf-${IPERF3_VERSION}"
./configure --prefix="$work/installed" --disable-shared --without-openssl --without-sctp
make -j"$(getconf _NPROCESSORS_ONLN)"
make install
install -m 0755 "$work/installed/bin/iperf3" "$output"
install -m 0644 LICENSE "$output.LICENSE"

if [ "$(uname)" = Darwin ]; then
  needs=$(otool -L "$output" | sed -n '2,$s/^[[:space:]]*\([^ ]*\) .*/\1/p')
  allowed='/usr/lib/libSystem\.B\.dylib'
  c_library='/usr/lib/libSystem.B.dylib'
  built_for=$(vtool -show-build "$output")
  if ! grep -Eq 'minos 12\.0$' <<<"$built_for"; then
    echo "::error::$output is not built for macOS 12" >&2
    exit 1
  fi
else
  needs=$(readelf --dynamic --wide "$output" | sed -n 's/.*(NEEDED).*\[\(.*\)\]/\1/p')
  allowed='(libc|libm)\.so\.6|ld-linux[a-z0-9-]*\.so\.[0-9]'
  c_library='libc.so.6'
fi
echo "needs: ${needs//$'\n'/ }"
grep -Fqx "$c_library" <<<"$needs" || { echo "::error::$output is linked statically" >&2; exit 1; }
if other=$(grep -vxE "$allowed" <<<"$needs"); then
  echo "::error::$output also needs $other" >&2
  exit 1
fi
"$output" --version

#!/bin/bash
#
# Build macOS .pkg installer for Seed
#
# Usage:
#   ./build-pkg.sh [BINARY_PATH] [VERSION]
#
# Examples:
#   ./build-pkg.sh                                    # Use ./seed and auto-detect version
#   ./build-pkg.sh ./seed-darwin-arm64                # Use specified binary
#   ./build-pkg.sh ./seed-darwin-arm64 0.165.34       # Use specified binary and version
#
# Requirements:
#   - Xcode command line tools (pkgbuild, productbuild, lipo)
#   - Seed binary built for macOS, with iperf3 and iperf3.LICENSE beside it
#     (scripts/build-iperf3.sh); without them the package brings no iperf3
#
# The release workflow (macos-pkg job) runs this with SEED_SIGN_IDENTITY and
# SEED_INSTALLER_IDENTITY set, so the daemon, the Wi-Fi helper and the package
# are Developer ID signed; the workflow then notarizes and staples the result.
# With NOTARY_KEY_BASE64, NOTARY_KEY_ID and NOTARY_ISSUER_ID also set, the
# Wi-Fi helper is notarized and stapled before it is packaged.
# Without SEED_INSTALLER_IDENTITY the package is left unsigned.
#

set -e

# cp and pkgbuild otherwise carry extended attributes into the payload as
# AppleDouble ._ files, which the install then drops into /usr/local/seed.
export COPYFILE_DISABLE=1

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
PKG_ID="com.seed"
PKG_NAME="seed"
INSTALL_LOCATION="/usr/local/seed"
BUILD_DIR="$REPO_ROOT/dist/macos-pkg"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step() { echo -e "${BLUE}[STEP]${NC} $1"; }

# Find binary
BINARY_PATH=""
if [[ -n "$1" && -f "$1" ]]; then
    BINARY_PATH="$1"
elif [[ -f "$REPO_ROOT/seed-darwin-$(uname -m)" ]]; then
    BINARY_PATH="$REPO_ROOT/seed-darwin-$(uname -m)"
elif [[ -f "$REPO_ROOT/seed" ]]; then
    BINARY_PATH="$REPO_ROOT/seed"
else
    log_error "Cannot find seed binary. Please build first with: make build-darwin"
    exit 1
fi

# Get version
VERSION="${2:-}"
if [[ -z "$VERSION" ]]; then
    VERSION=$("$BINARY_PATH" version 2>/dev/null | head -1 || echo "0.0.0")
    # `seed version` prints "Seed v0.301.1"; keep only the number.
    VERSION="${VERSION#Seed }"
    VERSION="${VERSION#v}"
fi

# Architecture of the binary, not of the build host: the release builds the
# arm64 package from the darwin archive on whatever runner it gets.
ARCH=$(lipo -archs "$BINARY_PATH")
[[ "$ARCH" == "x86_64" ]] && ARCH="amd64"

log_info "Building macOS .pkg installer"
echo "┌────────────────────────────────────────────────────────┐"
printf "│  Binary:      %-42s │\n" "$BINARY_PATH"
printf "│  Version:     %-42s │\n" "$VERSION"
printf "│  Architecture:%-42s │\n" "$ARCH"
echo "└────────────────────────────────────────────────────────┘"
echo

# Clean and create build directory
log_step "1/6 Preparing build directory..."
rm -rf "$BUILD_DIR"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION/launchd"
mkdir -p "$BUILD_DIR/payload$INSTALL_LOCATION/logs"
mkdir -p "$BUILD_DIR/scripts"
mkdir -p "$BUILD_DIR/resources"

# Copy binary
log_step "2/6 Copying binary..."
cp "$BINARY_PATH" "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"
chmod 755 "$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME"
PROGRAMS=("$BUILD_DIR/payload$INSTALL_LOCATION/$PKG_NAME")

IPERF3="$(dirname "$BINARY_PATH")/iperf3"
if [[ -f "$IPERF3" ]]; then
    install -m 0755 "$IPERF3" "$BUILD_DIR/payload$INSTALL_LOCATION/iperf3"
    install -m 0644 "$IPERF3.LICENSE" "$BUILD_DIR/payload$INSTALL_LOCATION/iperf3.LICENSE"
    PROGRAMS+=("$BUILD_DIR/payload$INSTALL_LOCATION/iperf3")
else
    log_warn "No $IPERF3: this package brings no iperf3."
fi

# A running product cannot remove itself, so the way out ships with it.
install -m 0755 "$REPO_ROOT/deploy/launchd/uninstall.sh" "$BUILD_DIR/payload$INSTALL_LOCATION/uninstall.sh"
install -m 0644 "$REPO_ROOT/LICENSE" "$BUILD_DIR/payload$INSTALL_LOCATION/LICENSE"

# Sign the daemon and iperf3. Notarization rejects a package containing an unsigned
# executable, and the three things it checks are all set here: a Developer ID
# signature, the hardened runtime, and a secure timestamp. Skipped only when no
# identity is present, so a local dev build still works — such a package cannot
# be notarized, which is stated rather than discovered at submission.
SIGN_IDENTITY="${SEED_SIGN_IDENTITY:-Developer ID Application}"
if security find-identity -v -p codesigning | grep -q "$SIGN_IDENTITY"; then
    log_step "2b/6 Signing binaries..."
    codesign --force --timestamp --options runtime --sign "$SIGN_IDENTITY" "${PROGRAMS[@]}"
    codesign --verify --strict "${PROGRAMS[@]}"
else
    log_warn "No '$SIGN_IDENTITY' identity — shipping an unsigned daemon."
    log_warn "This package cannot be notarized; Gatekeeper will not open it by double-click."
fi

# Copy launchd plists (daemon + Wi-Fi helper agent)
log_step "3/6 Copying launchd configuration..."
cp "$REPO_ROOT/deploy/launchd/com.seed.plist" "$BUILD_DIR/payload$INSTALL_LOCATION/launchd/"
cp "$REPO_ROOT/deploy/launchd/com.seed.wifihelper.plist" "$BUILD_DIR/payload$INSTALL_LOCATION/launchd/"
cp "$REPO_ROOT/deploy/launchd/com.seed.update.plist" "$BUILD_DIR/payload$INSTALL_LOCATION/launchd/"
cp "$REPO_ROOT/deploy/launchd/com.seed.update-boot.plist" "$BUILD_DIR/payload$INSTALL_LOCATION/launchd/"

# Build and stage the Wi-Fi helper application bundle.
#
# macOS redacts Wi-Fi network names and BSSIDs from any process without
# Location Services authorization, which is granted per user, in a login
# session, to a signed bundle. The root daemon cannot hold it, so without this
# helper every macOS scan reports no networks. It must be signed with the
# identity the daemon's code requirement names; an unsigned helper is refused
# at runtime, so shipping one would be worse than shipping none.
if [[ "${SEED_SKIP_WIFI_HELPER:-0}" == "1" ]]; then
    log_warn "SEED_SKIP_WIFI_HELPER=1 — packaging without the Wi-Fi helper."
    log_warn "Wi-Fi scanning will report no networks on the installed system."
else
    log_step "3b/6 Building Wi-Fi helper bundle..."
    HELPER_SUPPORT_DIR="$BUILD_DIR/payload/Library/Application Support/Seed"
    mkdir -p "$HELPER_SUPPORT_DIR"
    if ! "$SCRIPT_DIR/build-helper.sh" "$VERSION" "$HELPER_SUPPORT_DIR"; then
        log_error "Wi-Fi helper build failed."
        log_error "Set SEED_SKIP_WIFI_HELPER=1 to package without it, accepting that"
        log_error "Wi-Fi scanning will report no networks on macOS."
        exit 1
    fi
fi

# Notarize and staple the helper before it goes into the package, so its ticket
# travels with the bundle and Gatekeeper accepts it offline (an air-gapped
# install cannot fetch one). Runs only when notary credentials are in the
# environment, as in the release workflow.
if [[ "${SEED_SKIP_WIFI_HELPER:-0}" != "1" && -n "${NOTARY_KEY_ID:-}" ]]; then
    log_step "3c/6 Notarizing and stapling the Wi-Fi helper..."
    HELPER_APP="$HELPER_SUPPORT_DIR/Seed Wi-Fi Helper.app"
    HELPER_ZIP="$BUILD_DIR/helper.zip"
    ditto -c -k --keepParent "$HELPER_APP" "$HELPER_ZIP"
    "$SCRIPT_DIR/notarize-ci.sh" "$HELPER_ZIP"
    rm -f "$HELPER_ZIP"
    xcrun stapler staple "$HELPER_APP"
    xcrun stapler validate "$HELPER_APP"
fi

# /Applications/Seed.app, the Launchpad and Finder entry, runs `seed open`. The
# icon is the UI's own; the largest source is 512 px, so the iconset stops at
# 512x512 (256@2x).
log_step "3d/6 Building Seed.app..."
LAUNCHER_APP="$BUILD_DIR/payload/Applications/Seed.app"
mkdir -p "$LAUNCHER_APP/Contents/MacOS" "$LAUNCHER_APP/Contents/Resources"
sed -e "s|<string>0\.0\.0</string>|<string>$VERSION</string>|g" \
    "$SCRIPT_DIR/launcher/Info.plist" > "$LAUNCHER_APP/Contents/Info.plist"
plutil -lint "$LAUNCHER_APP/Contents/Info.plist" > /dev/null
cp "$SCRIPT_DIR/launcher/seed-open" "$LAUNCHER_APP/Contents/MacOS/seed-open"
chmod 755 "$LAUNCHER_APP/Contents/MacOS/seed-open"
ICONSET="$BUILD_DIR/Seed.iconset"
mkdir -p "$ICONSET"
for spec in 16x16:16 16x16@2x:32 32x32:32 32x32@2x:64 128x128:128 128x128@2x:256 \
    256x256:256 256x256@2x:512 512x512:512; do
    px="${spec#*:}"
    sips -z "$px" "$px" "$REPO_ROOT/ui/public/android-chrome-512x512.png" \
        --out "$ICONSET/icon_${spec%:*}.png" > /dev/null
done
iconutil -c icns "$ICONSET" -o "$LAUNCHER_APP/Contents/Resources/Seed.icns"
rm -rf "$ICONSET"
if security find-identity -v -p codesigning | grep -q "$SIGN_IDENTITY"; then
    codesign --force --timestamp --options runtime \
        --identifier net.mustardseed.seed.open \
        --sign "$SIGN_IDENTITY" \
        "$LAUNCHER_APP"
    codesign --verify --strict "$LAUNCHER_APP"
fi

# Copy scripts
log_step "4/6 Preparing installation scripts..."
cp "$SCRIPT_DIR/scripts/preinstall" "$BUILD_DIR/scripts/"
cp "$SCRIPT_DIR/scripts/postinstall" "$BUILD_DIR/scripts/"
cp "$SCRIPT_DIR/scripts/wifi-helper-agent.sh" "$REPO_ROOT/deploy/launchd/launchd-jobs.sh" "$BUILD_DIR/scripts/"
chmod 755 "$BUILD_DIR/scripts/preinstall"
chmod 755 "$BUILD_DIR/scripts/postinstall"

# Copy resources (welcome, conclusion)
cp "$SCRIPT_DIR/resources/welcome.html" "$BUILD_DIR/resources/"
cp "$SCRIPT_DIR/resources/conclusion.html" "$BUILD_DIR/resources/"

# Build component package. Every bundle installs where the payload puts it:
# the LaunchAgent names the Wi-Fi helper by path, and Seed.app belongs in
# /Applications, so the installer must not update a copy it finds elsewhere.
# Without a version check the apps also go back when Installer puts an older
# Seed on: by itself it keeps the newer apps beside the older program.
log_step "5/6 Building component package..."
pkgbuild --analyze --root "$BUILD_DIR/payload" "$BUILD_DIR/component.plist"
i=0
while plutil -extract "$i" xml1 -o /dev/null "$BUILD_DIR/component.plist" 2> /dev/null; do
    plutil -replace "$i.BundleIsRelocatable" -bool NO "$BUILD_DIR/component.plist"
    plutil -replace "$i.BundleIsVersionChecked" -bool NO "$BUILD_DIR/component.plist"
    i=$((i + 1))
done
pkgbuild \
    --root "$BUILD_DIR/payload" \
    --component-plist "$BUILD_DIR/component.plist" \
    --identifier "$PKG_ID.pkg" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/scripts" \
    --install-location "/" \
    "$BUILD_DIR/seed-component.pkg"

# The optional trust choice is a payload-free package whose postinstall runs
# install-ca once the service has written its certificate.
mkdir -p "$BUILD_DIR/trust-scripts"
cp "$SCRIPT_DIR/trust-scripts/postinstall" "$REPO_ROOT/deploy/launchd/launchd-jobs.sh" "$BUILD_DIR/trust-scripts/"
chmod 755 "$BUILD_DIR/trust-scripts/postinstall"
pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.trust.pkg" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/trust-scripts" \
    "$BUILD_DIR/seed-trust.pkg"

# The optional automatic-updates choice is payload-free too; its postinstall
# turns updates on only when no choice is saved yet (ADR-0037).
mkdir -p "$BUILD_DIR/autoupdate-scripts"
cp "$SCRIPT_DIR/autoupdate-scripts/postinstall" "$BUILD_DIR/autoupdate-scripts/"
chmod 755 "$BUILD_DIR/autoupdate-scripts/postinstall"
pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.autoupdate.pkg" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/autoupdate-scripts" \
    "$BUILD_DIR/seed-autoupdate.pkg"

# The last choice, hidden and always installed, opens the first-run page in
# the console user's browser once the service and the trust choice are done.
mkdir -p "$BUILD_DIR/open-scripts"
cp "$SCRIPT_DIR/open-scripts/postinstall" "$REPO_ROOT/deploy/launchd/launchd-jobs.sh" "$BUILD_DIR/open-scripts/"
chmod 755 "$BUILD_DIR/open-scripts/postinstall"
pkgbuild \
    --nopayload \
    --identifier "$PKG_ID.open-setup.pkg" \
    --version "$VERSION" \
    --scripts "$BUILD_DIR/open-scripts" \
    "$BUILD_DIR/seed-open-setup.pkg"

# Create distribution.xml with version substituted
sed "s/__VERSION__/$VERSION/g" "$SCRIPT_DIR/distribution.xml" > "$BUILD_DIR/distribution.xml"

# Checked before productbuild so a rejected payload never becomes an
# installable package.
if pkgutil --payload-files "$BUILD_DIR/seed-component.pkg" | grep '/\._'; then
    log_error "Payload contains AppleDouble ._ files (listed above)"
    exit 1
fi

# Build final product package
log_step "6/6 Building final package..."
PKG_OUTPUT="$REPO_ROOT/dist/seed-${VERSION}-darwin-${ARCH}.pkg"
mkdir -p "$(dirname "$PKG_OUTPUT")"

# A Developer ID *Installer* certificate is a different certificate from the
# Application one used on the binaries. Signing here, rather than with a later
# productsign, keeps the package signed from the moment it exists.
PRODUCTBUILD_SIGN=()
if [[ -n "${SEED_INSTALLER_IDENTITY:-}" ]]; then
    PRODUCTBUILD_SIGN=(--sign "$SEED_INSTALLER_IDENTITY" --timestamp)
fi

productbuild \
    --distribution "$BUILD_DIR/distribution.xml" \
    --resources "$BUILD_DIR/resources" \
    --package-path "$BUILD_DIR" \
    "${PRODUCTBUILD_SIGN[@]}" \
    "$PKG_OUTPUT"

# Clean up intermediate files
rm -rf "$BUILD_DIR"

echo
log_info "Package built successfully!"
echo "┌────────────────────────────────────────────────────────┐"
echo "│  Package ready:                                        │"
printf "│  %-54s │\n" "$PKG_OUTPUT"
echo "├────────────────────────────────────────────────────────┤"
echo "│  To install:                                           │"
printf "│  %-54s │\n" "sudo installer -pkg $PKG_OUTPUT -target /"
echo "│                                                        │"
echo "│  Or double-click the .pkg file in Finder               │"
echo "└────────────────────────────────────────────────────────┘"
echo

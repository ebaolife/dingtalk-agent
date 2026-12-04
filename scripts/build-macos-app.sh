#!/usr/bin/env bash
# Builds dingtalk-agent.app (native window + menu bar icon) for macOS.
#
#   scripts/build-macos-app.sh [version] [arch] [outdir]
#
# arch is arm64 (default on Apple silicon), amd64 or universal. Must run on
# macOS: the window uses Cocoa/WebKit through cgo.
set -euo pipefail

version="${1:-dev}"
arch="${2:-$(go env GOARCH)}"
out="${3:-build}"
root="$(cd "$(dirname "$0")/.." && pwd)"
app="${out}/dingtalk-agent.app"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

build() { # build <goarch> <output>
  CGO_ENABLED=1 GOOS=darwin GOARCH="$1" MACOSX_DEPLOYMENT_TARGET=11.0 \
    go build -C "$root" -trimpath -ldflags "-s -w -X main.version=${version}" -o "$2" .
}

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
if [[ "$arch" == "universal" ]]; then
  build arm64 "$work/arm64"
  build amd64 "$work/amd64"
  lipo -create -output "$app/Contents/MacOS/dingtalk-agent" "$work/arm64" "$work/amd64"
else
  build "$arch" "$app/Contents/MacOS/dingtalk-agent"
fi

# App icon from the Windows .ico (256px; the larger sizes are scaled up).
iconset="$work/AppIcon.iconset"
mkdir -p "$iconset"
sips -s format png "$root/internal/desktop/icon.ico" --out "$work/icon.png" >/dev/null
for s in 16 32 128 256 512; do
  sips -z $s $s "$work/icon.png" --out "$iconset/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2))
  sips -z $d $d "$work/icon.png" --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/AppIcon.icns"

short="${version#dev-}"
[[ "$short" =~ ^[0-9]+\.[0-9]+\.[0-9]+ ]] || short="0.0.0"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>io.github.qqshow.dingtalk-agent</string>
  <key>CFBundleName</key><string>钉钉助手</string>
  <key>CFBundleDisplayName</key><string>钉钉助手</string>
  <key>CFBundleExecutable</key><string>dingtalk-agent</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${short}</string>
  <key>CFBundleVersion</key><string>${version}</string>
  <key>CFBundleDevelopmentRegion</key><string>zh_CN</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSHumanReadableCopyright</key><string>MIT License</string>
</dict>
</plist>
PLIST

# Signing. Without SIGN_IDENTITY the app is signed ad hoc, and macOS then
# ties privacy permissions (Full Disk Access) to this exact build, so they
# must be granted again after every rebuild or update. Signing every build
# with the same certificate (a self-signed one works) keeps them: the app is
# then identified by its bundle ID and that certificate.
#   SIGN_IDENTITY  certificate name or SHA-1 hash
#   SIGN_KEYCHAIN  keychain holding it (default: the search list)
if [[ -n "${SIGN_IDENTITY:-}" ]]; then
  codesign --force --sign "$SIGN_IDENTITY" ${SIGN_KEYCHAIN:+--keychain "$SIGN_KEYCHAIN"} "$app"
else
  codesign --force --sign - "$app"
fi
codesign --verify "$app"
# Make Finder pick up the icon of a bundle rebuilt at the same path.
touch "$app"
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$app" 2>/dev/null || true
codesign -d -r- "$app" 2>&1 | grep designated || true
echo "built $app"

#!/usr/bin/env bash
set -euo pipefail

VERSION="${VERSION:-$(date -u +%Y.%-m.0)}"
BUILD_NUMBER="${BUILD_NUMBER:-$(git rev-list --count HEAD 2>/dev/null || echo 1)}"
OUT_DIR="${OUT_DIR:-dist}"
APP_BUNDLE="${OUT_DIR}/Kerf.app"
MIN_MACOS="${MACOSX_DEPLOYMENT_TARGET:-13.0}"

mkdir -p "${APP_BUNDLE}/Contents/MacOS" "${APP_BUNDLE}/Contents/Resources"

echo "Building optimized macOS binary (kerf ${VERSION}, build ${BUILD_NUMBER}, macOS >= ${MIN_MACOS})..."
MACOSX_DEPLOYMENT_TARGET="${MIN_MACOS}" \
CGO_ENABLED=1 \
CGO_CFLAGS="${CGO_CFLAGS:+${CGO_CFLAGS} }-mmacosx-version-min=${MIN_MACOS}" \
CGO_LDFLAGS="${CGO_LDFLAGS:+${CGO_LDFLAGS} }-mmacosx-version-min=${MIN_MACOS}" \
go build \
  -trimpath \
  -ldflags="-s -w -X github.com/justintout/kerf/internal/cli.Version=${VERSION}" \
  -o "${APP_BUNDLE}/Contents/MacOS/kerf" \
  ./cmd/kerf

sed -e "s/__VERSION__/${VERSION}/g" -e "s/__BUILD__/${BUILD_NUMBER}/g" \
  packaging/macos/Info.plist > "${APP_BUNDLE}/Contents/Info.plist"
chmod +x "${APP_BUNDLE}/Contents/MacOS/kerf"

if [ -f packaging/icon.png ] && command -v iconutil >/dev/null 2>&1; then
  ICONSET="${OUT_DIR}/AppIcon.iconset"
  rm -rf "${ICONSET}"
  mkdir -p "${ICONSET}"
  for sz in 16 32 128 256 512; do
    sips -z "${sz}" "${sz}" packaging/icon.png --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
    sz2=$((sz * 2))
    sips -z "${sz2}" "${sz2}" packaging/icon.png --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
  done
  iconutil -c icns "${ICONSET}" -o "${APP_BUNDLE}/Contents/Resources/AppIcon.icns"
  rm -rf "${ICONSET}"
fi

echo "Built ${APP_BUNDLE}"
echo "Tip: Symlink CLI with:"
echo "  ln -sf \"$(pwd)/${APP_BUNDLE}/Contents/MacOS/kerf\" /usr/local/bin/kerf"

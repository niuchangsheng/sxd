#!/usr/bin/env bash
set -euo pipefail

# 在 macOS 环境打包 神仙道助手.app 与压缩 .dmg（默认 arm64，可通过 ARCH=amd64 或 ARCH=universal 覆盖）
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
OUT_DIR="${DESKTOP_DIR}/build/bin"
VERSION="${VERSION:-0.1.0}"
ARCH="${ARCH:-arm64}"

APP_NAME="神仙道助手.app"
APP_BUNDLE="${OUT_DIR}/${APP_NAME}"
DMG_STAGING="${OUT_DIR}/dmg-staging"
DMG_OUT="${OUT_DIR}/sxd-helper-macos-${ARCH}.dmg"

rm -rf "${APP_BUNDLE}" "${DMG_STAGING}" "${DMG_OUT}"
mkdir -p "${APP_BUNDLE}/Contents/MacOS" "${APP_BUNDLE}/Contents/Resources"

echo "==> 构建 macOS 二进制 (ARCH=${ARCH}, VERSION=${VERSION})"
cd "${DESKTOP_DIR}"
if [[ "${ARCH}" == "universal" ]]; then
  CGO_ENABLED=1 GOARCH=arm64 go build -tags production \
    -ldflags "-s -w -X main.Version=${VERSION}" \
    -o "${OUT_DIR}/sxd-helper-arm64" .
  CGO_ENABLED=1 GOARCH=amd64 go build -tags production \
    -ldflags "-s -w -X main.Version=${VERSION}" \
    -o "${OUT_DIR}/sxd-helper-amd64" .
  lipo -create -output "${APP_BUNDLE}/Contents/MacOS/sxd-helper" \
    "${OUT_DIR}/sxd-helper-arm64" "${OUT_DIR}/sxd-helper-amd64"
  rm -f "${OUT_DIR}/sxd-helper-arm64" "${OUT_DIR}/sxd-helper-amd64"
else
  CGO_ENABLED=1 GOARCH="${ARCH}" go build -tags production \
    -ldflags "-s -w -X main.Version=${VERSION}" \
    -o "${APP_BUNDLE}/Contents/MacOS/sxd-helper" .
fi

echo "==> 生成 AppIcon.icns"
ICONSET_DIR="${OUT_DIR}/AppIcon.iconset"
rm -rf "${ICONSET_DIR}"
mkdir -p "${ICONSET_DIR}"
SRC_PNG="${DESKTOP_DIR}/assets/appicon.png"
for sz in 16 32 128 256 512; do
  sips -z "${sz}" "${sz}" "${SRC_PNG}" --out "${ICONSET_DIR}/icon_${sz}x${sz}.png" >/dev/null
  dbl=$((sz * 2))
  if [[ "${dbl}" -le 512 ]]; then
    sips -z "${dbl}" "${dbl}" "${SRC_PNG}" --out "${ICONSET_DIR}/icon_${sz}x${sz}@2x.png" >/dev/null
  else
    cp "${SRC_PNG}" "${ICONSET_DIR}/icon_${sz}x${sz}@2x.png"
  fi
done
iconutil -c icns "${ICONSET_DIR}" -o "${APP_BUNDLE}/Contents/Resources/AppIcon.icns"
rm -rf "${ICONSET_DIR}"

echo "==> 写入 Info.plist 并执行本地 Ad-Hoc 签名"
sed "s/__VERSION__/${VERSION}/g" "${DESKTOP_DIR}/packaging/darwin/Info.plist" \
  > "${APP_BUNDLE}/Contents/Info.plist"
codesign --force --deep --sign - "${APP_BUNDLE}"

echo "==> 封装 DMG 镜像: ${DMG_OUT}"
mkdir -p "${DMG_STAGING}"
cp -R "${APP_BUNDLE}" "${DMG_STAGING}/"
ln -s /Applications "${DMG_STAGING}/Applications"
hdiutil create -volname "神仙道助手" -srcfolder "${DMG_STAGING}" -ov -format UDZO "${DMG_OUT}"
rm -rf "${DMG_STAGING}"

echo "==> 打包完成: ${DMG_OUT}"

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
VERSION="${1:-$(node -p "require('${ROOT_DIR}/web/package.json').version")}"
RELEASE_DIR="${ROOT_DIR}/dist/releases/v${VERSION}"
WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/my-company-release.XXXXXX")"
FFMPEG_VERSION="8.1.2"
ZLIB_VERSION="1.3.2"
FFMPEG_ROOT="${ROOT_DIR}/third_party/ffmpeg"
FFMPEG_WINDOWS="${FFMPEG_ROOT}/windows-amd64/ffmpeg.exe"
FFMPEG_MACOS="${FFMPEG_ROOT}/darwin-arm64/ffmpeg"
FFMPEG_LICENSE="${FFMPEG_ROOT}/COPYING.LGPLv2.1"
FFMPEG_NOTICES="${FFMPEG_ROOT}/THIRD_PARTY_NOTICES.txt"
FFMPEG_SOURCE="${FFMPEG_ROOT}/source/ffmpeg-${FFMPEG_VERSION}.tar.xz"
ZLIB_SOURCE="${FFMPEG_ROOT}/source/zlib-${ZLIB_VERSION}.tar.xz"

cleanup() {
  rm -rf "${WORK_DIR}"
}
trap cleanup EXIT

if [[ ! "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "版本号必须是 x.y.z：${VERSION}" >&2
  exit 1
fi

if ! command -v makensis >/dev/null 2>&1; then
  echo "缺少 makensis，请先运行 brew install makensis" >&2
  exit 1
fi

for required in "${FFMPEG_WINDOWS}" "${FFMPEG_MACOS}" "${FFMPEG_LICENSE}" "${FFMPEG_NOTICES}" "${FFMPEG_SOURCE}" "${ZLIB_SOURCE}"; do
  if [[ ! -f "${required}" ]]; then
    echo "缺少内置 FFmpeg 发布文件：${required}" >&2
    exit 1
  fi
done

"${FFMPEG_MACOS}" -hide_banner -version 2>&1 | grep -q "ffmpeg version ${FFMPEG_VERSION}"
"${FFMPEG_MACOS}" -hide_banner -devices 2>&1 | grep -q "avfoundation"
"${FFMPEG_MACOS}" -hide_banner -devices 2>&1 | grep -q "audiotoolbox"
(cd "${FFMPEG_ROOT}" && shasum -a 256 -c SHA256SUMS.txt)

mkdir -p "${RELEASE_DIR}" "${WORK_DIR}/bin" "${WORK_DIR}/dmg"

echo "[1/9] 安装并构建前端"
npm --prefix "${ROOT_DIR}/web" ci
npm --prefix "${ROOT_DIR}/web" run build

echo "[2/9] 运行 Go 测试"
(cd "${ROOT_DIR}" && go test ./...)

LDFLAGS="-s -w -X main.distributionMode=desktop -X main.releaseVersion=${VERSION}"

echo "[3/9] 编译 Windows x64 主程序和桌宠"
(cd "${ROOT_DIR}" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="${LDFLAGS}" -o "${WORK_DIR}/bin/MyCompany.exe" ./cmd/nocode)
(cd "${ROOT_DIR}" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "${WORK_DIR}/bin/nocode-pet.exe" ./cmd/nocode-pet)

echo "[4/9] 生成 Windows 安装程序"
makensis \
  -DVERSION="${VERSION}" \
  -DMAIN_EXE="${WORK_DIR}/bin/MyCompany.exe" \
  -DPET_EXE="${WORK_DIR}/bin/nocode-pet.exe" \
  -DFFMPEG_EXE="${FFMPEG_WINDOWS}" \
  -DFFMPEG_LICENSE="${FFMPEG_LICENSE}" \
  -DFFMPEG_NOTICES="${FFMPEG_NOTICES}" \
  -DOUTPUT_FILE="${RELEASE_DIR}/MyCompany-Setup-v${VERSION}-windows-amd64.exe" \
  "${ROOT_DIR}/scripts/release/windows-installer.nsi"

echo "[5/9] 编译 macOS Apple Silicon 主程序和桌宠"
APP_DIR="${WORK_DIR}/My Company.app"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
(cd "${ROOT_DIR}" && MACOSX_DEPLOYMENT_TARGET=12.0 CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0" GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -ldflags="${LDFLAGS}" -o "${APP_DIR}/Contents/MacOS/My Company" ./cmd/nocode)
(cd "${ROOT_DIR}" && MACOSX_DEPLOYMENT_TARGET=12.0 CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0" GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "${APP_DIR}/Contents/MacOS/nocode-pet" ./cmd/nocode-pet)
cp "${FFMPEG_MACOS}" "${APP_DIR}/Contents/MacOS/ffmpeg"
chmod 0755 "${APP_DIR}/Contents/MacOS/ffmpeg"
cp "${FFMPEG_LICENSE}" "${APP_DIR}/Contents/Resources/FFmpeg-LICENSE.txt"
cp "${FFMPEG_NOTICES}" "${APP_DIR}/Contents/Resources/THIRD_PARTY_NOTICES.txt"

sed "s/__VERSION__/${VERSION}/g" "${ROOT_DIR}/scripts/release/macos-info.plist" > "${APP_DIR}/Contents/Info.plist"

ICONSET_DIR="${WORK_DIR}/MyCompany.iconset"
mkdir -p "${ICONSET_DIR}"
for size in 16 32 128 256; do
  sips -z "${size}" "${size}" "${ROOT_DIR}/web/public/assets/brand/my-company-logo.png" --out "${ICONSET_DIR}/icon_${size}x${size}.png" >/dev/null
  retina_size=$((size * 2))
  sips -z "${retina_size}" "${retina_size}" "${ROOT_DIR}/web/public/assets/brand/my-company-logo.png" --out "${ICONSET_DIR}/icon_${size}x${size}@2x.png" >/dev/null
done
sips -z 512 512 "${ROOT_DIR}/web/public/assets/brand/my-company-logo.png" --out "${ICONSET_DIR}/icon_512x512.png" >/dev/null
sips -z 1024 1024 "${ROOT_DIR}/web/public/assets/brand/my-company-logo.png" --out "${ICONSET_DIR}/icon_512x512@2x.png" >/dev/null
iconutil -c icns "${ICONSET_DIR}" -o "${APP_DIR}/Contents/Resources/MyCompany.icns"

codesign --force --sign - "${APP_DIR}/Contents/MacOS/ffmpeg"
codesign --force --sign - "${APP_DIR}/Contents/MacOS/nocode-pet"
codesign --force --sign - "${APP_DIR}/Contents/MacOS/My Company"
codesign --force --deep --sign - "${APP_DIR}"
codesign --verify --deep --strict "${APP_DIR}"

echo "[6/9] 生成 macOS DMG"
ditto "${APP_DIR}" "${WORK_DIR}/dmg/My Company.app"
ln -s /Applications "${WORK_DIR}/dmg/Applications"
hdiutil create \
  -volname "My Company ${VERSION}" \
  -srcfolder "${WORK_DIR}/dmg" \
  -ov \
  -format UDZO \
  "${RELEASE_DIR}/MyCompany-v${VERSION}-macos-arm64.dmg" >/dev/null

echo "[7/9] 生成校验和与版本清单"
cp "${FFMPEG_SOURCE}" "${RELEASE_DIR}/ffmpeg-${FFMPEG_VERSION}.tar.xz"
cp "${ZLIB_SOURCE}" "${RELEASE_DIR}/zlib-${ZLIB_VERSION}.tar.xz"
(
  cd "${RELEASE_DIR}"
  shasum -a 256 \
    "MyCompany-Setup-v${VERSION}-windows-amd64.exe" \
    "MyCompany-v${VERSION}-macos-arm64.dmg" \
    "ffmpeg-${FFMPEG_VERSION}.tar.xz" \
    "zlib-${ZLIB_VERSION}.tar.xz" \
    > SHA256SUMS.txt
)

WINDOWS_SIZE="$(stat -f '%z' "${RELEASE_DIR}/MyCompany-Setup-v${VERSION}-windows-amd64.exe")"
MACOS_SIZE="$(stat -f '%z' "${RELEASE_DIR}/MyCompany-v${VERSION}-macos-arm64.dmg")"
cat > "${RELEASE_DIR}/release.json" <<EOF
{
  "version": "${VERSION}",
  "windows": {
    "file": "MyCompany-Setup-v${VERSION}-windows-amd64.exe",
    "size": ${WINDOWS_SIZE}
  },
  "macos": {
    "file": "MyCompany-v${VERSION}-macos-arm64.dmg",
    "size": ${MACOS_SIZE}
  }
}
EOF

echo "[8/9] 生成官网部署产物"
npm --prefix "${ROOT_DIR}/web" run build:official-site

echo "[9/9] 发布产物已生成"
ls -lh "${RELEASE_DIR}"

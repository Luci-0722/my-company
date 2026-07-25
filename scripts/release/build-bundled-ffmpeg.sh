#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FFMPEG_VERSION="8.1.2"
ZLIB_VERSION="1.3.2"
SOURCE_ARCHIVE="${ROOT_DIR}/third_party/ffmpeg/source/ffmpeg-${FFMPEG_VERSION}.tar.xz"
ZLIB_SOURCE_ARCHIVE="${ROOT_DIR}/third_party/ffmpeg/source/zlib-${ZLIB_VERSION}.tar.xz"
SOURCE_SHA_FILE="${ROOT_DIR}/third_party/ffmpeg/source/SHA256SUMS.txt"
OUTPUT_ROOT="${ROOT_DIR}/third_party/ffmpeg"
TARGET="${1:-all}"

if [[ ! -f "${SOURCE_ARCHIVE}" || ! -f "${ZLIB_SOURCE_ARCHIVE}" || ! -f "${SOURCE_SHA_FILE}" ]]; then
  echo "缺少 FFmpeg ${FFMPEG_VERSION}、zlib ${ZLIB_VERSION} 官方源码或校验文件" >&2
  exit 1
fi

(cd "$(dirname "${SOURCE_ARCHIVE}")" && shasum -a 256 -c "$(basename "${SOURCE_SHA_FILE}")")

COMMON_CONFIGURE_FLAGS=(
  "--disable-everything"
  "--disable-debug"
  "--disable-doc"
  "--disable-ffplay"
  "--disable-ffprobe"
  "--disable-gpl"
  "--disable-network"
  "--disable-nonfree"
  "--disable-stripping"
  "--enable-decoder=h264,mjpeg,pcm_f32le,pcm_s16le,pcm_s24le,pcm_s32le,pcm_u8,rawvideo,wrapped_avframe"
  "--enable-demuxer=pcm_s16le"
  "--enable-encoder=pcm_s16le,png"
  "--enable-ffmpeg"
  "--enable-filter=aformat,anull,anullsrc,aresample,format,null,scale"
  "--enable-muxer=image2,segment,wav"
  "--enable-protocol=file,pipe"
  "--enable-small"
)

build_macos() {
  if [[ "$(uname -s)" != "Darwin" || "$(uname -m)" != "arm64" ]]; then
    echo "darwin-arm64 FFmpeg 必须在 Apple Silicon macOS 上构建" >&2
    exit 1
  fi
  local work_dir
  work_dir="$(mktemp -d "${TMPDIR:-/tmp}/my-company-ffmpeg-macos.XXXXXX")"
  trap 'rm -rf "${work_dir}"' RETURN
  tar -xf "${SOURCE_ARCHIVE}" -C "${work_dir}"
  (
    cd "${work_dir}/ffmpeg-${FFMPEG_VERSION}"
    export MACOSX_DEPLOYMENT_TARGET=12.0
    ./configure \
      --prefix=/ffmpeg \
      --arch=arm64 \
      --cc=clang \
      --extra-cflags="-mmacosx-version-min=12.0" \
      --extra-ldflags="-mmacosx-version-min=12.0" \
      "${COMMON_CONFIGURE_FLAGS[@]}" \
      --enable-audiotoolbox \
      --enable-avfoundation \
      --enable-indev=avfoundation,lavfi \
      --enable-outdev=audiotoolbox
    make -j"$(sysctl -n hw.logicalcpu)"
    make DESTDIR="${work_dir}/install-root" install
  )
  mkdir -p "${OUTPUT_ROOT}/darwin-arm64"
  cp "${work_dir}/install-root/ffmpeg/bin/ffmpeg" "${OUTPUT_ROOT}/darwin-arm64/ffmpeg"
  chmod 0755 "${OUTPUT_ROOT}/darwin-arm64/ffmpeg"
  "${OUTPUT_ROOT}/darwin-arm64/ffmpeg" -hide_banner -devices 2>&1 | grep -q "avfoundation"
  "${OUTPUT_ROOT}/darwin-arm64/ffmpeg" -hide_banner -devices 2>&1 | grep -q "audiotoolbox"
  trap - RETURN
  rm -rf "${work_dir}"
}

build_windows() {
  if ! command -v docker >/dev/null 2>&1; then
    echo "构建 windows-amd64 FFmpeg 需要 Docker" >&2
    exit 1
  fi
  local work_dir
  work_dir="$(mktemp -d "${TMPDIR:-/tmp}/my-company-ffmpeg-windows.XXXXXX")"
  trap 'rm -rf "${work_dir}"' RETURN
  tar -xf "${SOURCE_ARCHIVE}" -C "${work_dir}"
  tar -xf "${ZLIB_SOURCE_ARCHIVE}" -C "${work_dir}"
  docker run --rm \
    --platform linux/amd64 \
    --entrypoint /bin/bash \
    -v "${work_dir}:/work" \
    -w "/work/ffmpeg-${FFMPEG_VERSION}" \
    dockcross/windows-static-x64@sha256:e5fde458b54dda21d0265516f0310bc017532dd6f4fdad0b7239dc6ccd0f8ca9 \
    -lc 'export PATH=/usr/src/mxe/usr/bin:$PATH && cd /work/zlib-1.3.2 && CC=x86_64-w64-mingw32.static-gcc AR=x86_64-w64-mingw32.static-ar RANLIB=x86_64-w64-mingw32.static-ranlib ./configure --static --prefix=/work/zlib-prefix && make -j2 && make install && cd /work/ffmpeg-8.1.2 && PKG_CONFIG_PATH=/work/zlib-prefix/lib/pkgconfig ./configure --prefix=/ffmpeg --arch=x86_64 --target-os=mingw32 --cross-prefix=x86_64-w64-mingw32.static- --extra-cflags=-I/work/zlib-prefix/include --extra-ldflags=-L/work/zlib-prefix/lib --disable-everything --disable-debug --disable-doc --disable-ffplay --disable-ffprobe --disable-gpl --disable-network --disable-nonfree --disable-stripping --enable-zlib --enable-decoder=h264,mjpeg,pcm_f32le,pcm_s16le,pcm_s24le,pcm_s32le,pcm_u8,rawvideo,wrapped_avframe --enable-demuxer=pcm_s16le --enable-encoder=pcm_s16le,png --enable-ffmpeg --enable-filter=aformat,anull,anullsrc,aresample,format,null,scale --enable-indev=dshow,gdigrab --enable-muxer=image2,segment,wav --enable-protocol=file,pipe --enable-small && make -j2 && make DESTDIR=/work/install-root install'
  mkdir -p "${OUTPUT_ROOT}/windows-amd64"
  cp "${work_dir}/install-root/ffmpeg/bin/ffmpeg.exe" "${OUTPUT_ROOT}/windows-amd64/ffmpeg.exe"
  trap - RETURN
  rm -rf "${work_dir}"
}

case "${TARGET}" in
  darwin-arm64)
    build_macos
    ;;
  windows-amd64)
    build_windows
    ;;
  all)
    build_macos
    build_windows
    ;;
  *)
    echo "用法：$0 [all|darwin-arm64|windows-amd64]" >&2
    exit 1
    ;;
esac

cp "${work_dir:-$(dirname "${SOURCE_ARCHIVE}")}/ffmpeg-${FFMPEG_VERSION}/COPYING.LGPLv2.1" "${OUTPUT_ROOT}/COPYING.LGPLv2.1" 2>/dev/null || \
  tar -xOf "${SOURCE_ARCHIVE}" "ffmpeg-${FFMPEG_VERSION}/COPYING.LGPLv2.1" > "${OUTPUT_ROOT}/COPYING.LGPLv2.1"

(
  cd "${OUTPUT_ROOT}"
  files=()
  [[ -f "darwin-arm64/ffmpeg" ]] && files+=("darwin-arm64/ffmpeg")
  [[ -f "windows-amd64/ffmpeg.exe" ]] && files+=("windows-amd64/ffmpeg.exe")
  shasum -a 256 "${files[@]}" > SHA256SUMS.txt
)

echo "FFmpeg ${FFMPEG_VERSION} 内置制品已生成"

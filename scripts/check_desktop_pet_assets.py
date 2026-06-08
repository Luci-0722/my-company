#!/usr/bin/env python3
"""校验桌宠 PNG 资产是否满足透明画布和安全边距要求。"""

from __future__ import annotations

import struct
import sys
import zlib
from pathlib import Path


ASSET_DIR = Path("web/public/assets/desktop-pet")
MIN_MARGIN = 30
STANDARD_SIZES = {512, 640}
PNG_SIGNATURE = b"\x89PNG\r\n\x1a\n"


class AssetError(Exception):
    """桌宠资产校验错误。"""


def read_chunks(path: Path) -> tuple[dict[str, bytes], list[bytes]]:
    data = path.read_bytes()
    if not data.startswith(PNG_SIGNATURE):
        raise AssetError("不是有效 PNG 文件")

    chunks: dict[str, bytes] = {}
    idat_chunks: list[bytes] = []
    offset = len(PNG_SIGNATURE)
    while offset < len(data):
        if offset + 8 > len(data):
            raise AssetError("PNG chunk 不完整")
        length = struct.unpack(">I", data[offset : offset + 4])[0]
        kind = data[offset + 4 : offset + 8].decode("ascii")
        start = offset + 8
        end = start + length
        if end + 4 > len(data):
            raise AssetError(f"PNG chunk {kind} 长度异常")
        payload = data[start:end]
        if kind == "IDAT":
            idat_chunks.append(payload)
        else:
            chunks[kind] = payload
        offset = end + 4
        if kind == "IEND":
            break
    return chunks, idat_chunks


def paeth(left: int, up: int, upper_left: int) -> int:
    p = left + up - upper_left
    pa = abs(p - left)
    pb = abs(p - up)
    pc = abs(p - upper_left)
    if pa <= pb and pa <= pc:
        return left
    if pb <= pc:
        return up
    return upper_left


def decode_rgba_alpha(path: Path) -> tuple[int, int, list[bytes]]:
    chunks, idat_chunks = read_chunks(path)
    if "IHDR" not in chunks:
        raise AssetError("缺少 IHDR")
    width, height, bit_depth, color_type, compression, filter_method, interlace = struct.unpack(
        ">IIBBBBB", chunks["IHDR"]
    )
    if width != height or width not in STANDARD_SIZES:
        raise AssetError(f"画布尺寸必须是 512x512 或 640x640，当前为 {width}x{height}")
    if bit_depth != 8 or color_type != 6:
        raise AssetError("必须是 8-bit RGBA PNG，不能缺少透明通道")
    if compression != 0 or filter_method != 0 or interlace != 0:
        raise AssetError("PNG 编码参数不受支持，请导出为标准非交错 RGBA PNG")
    if not idat_chunks:
        raise AssetError("缺少 IDAT")

    raw = zlib.decompress(b"".join(idat_chunks))
    stride = width * 4
    expected = (stride + 1) * height
    if len(raw) != expected:
        raise AssetError("PNG 像素数据长度异常")

    rows: list[bytes] = []
    previous = bytearray(stride)
    cursor = 0
    for _ in range(height):
        filter_type = raw[cursor]
        cursor += 1
        row = bytearray(raw[cursor : cursor + stride])
        cursor += stride
        for index in range(stride):
            left = row[index - 4] if index >= 4 else 0
            up = previous[index]
            upper_left = previous[index - 4] if index >= 4 else 0
            if filter_type == 1:
                row[index] = (row[index] + left) & 0xFF
            elif filter_type == 2:
                row[index] = (row[index] + up) & 0xFF
            elif filter_type == 3:
                row[index] = (row[index] + ((left + up) // 2)) & 0xFF
            elif filter_type == 4:
                row[index] = (row[index] + paeth(left, up, upper_left)) & 0xFF
            elif filter_type != 0:
                raise AssetError(f"未知 PNG filter: {filter_type}")
        rows.append(bytes(row))
        previous = row
    return width, height, rows


def validate_asset(path: Path) -> None:
    width, height, rows = decode_rgba_alpha(path)
    left = width
    top = height
    right = -1
    bottom = -1
    has_transparent = False

    for y, row in enumerate(rows):
        for x in range(width):
            alpha = row[x * 4 + 3]
            if alpha == 0:
                has_transparent = True
                continue
            left = min(left, x)
            top = min(top, y)
            right = max(right, x)
            bottom = max(bottom, y)

    if right < 0:
        raise AssetError("没有非透明像素")
    if not has_transparent:
        raise AssetError("没有透明背景")

    margins = (left, top, width - right - 1, height - bottom - 1)
    if min(margins) < MIN_MARGIN:
        raise AssetError(f"非透明像素距离画布边缘不足 {MIN_MARGIN}px，当前边距为 {margins}")


def main() -> int:
    assets = sorted(ASSET_DIR.glob("*.png"))
    if not assets:
        print(f"未找到桌宠 PNG 资产：{ASSET_DIR}", file=sys.stderr)
        return 1

    failed = False
    for asset in assets:
        try:
            validate_asset(asset)
        except AssetError as exc:
            failed = True
            print(f"失败 {asset}: {exc}", file=sys.stderr)
        else:
            print(f"通过 {asset}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
